package k8s

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8slabels "k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	defaultRetryInitialBackoff = 500 * time.Millisecond
	defaultRetryMaxBackoff     = 30 * time.Second
	labelKindPrefix            = LabelKind + "-"
)

// ErrProviderShuttingDown is returned when an operation is attempted after Shutdown has started.
var ErrProviderShuttingDown = fmt.Errorf("kubernetes cluster provider is being shut down")

// ProviderShuttingDownError is retained for backward compatibility.
//
//lint:ignore ST1012 deprecated: use ErrProviderShuttingDown instead
var ProviderShuttingDownError = ErrProviderShuttingDown

// Labels is a convenience type used to store Kubernetes pod labels.
type Labels map[string]string

// Provider implements cluster.ClusterProvider backed by the Kubernetes Pods API.
type Provider struct {
	mu                  sync.Mutex
	id                  string
	cluster             *cluster.Cluster
	clusterName         string
	podName             string
	host                string
	address             string
	namespace           string
	namespaceFile       string
	knownKinds          []string
	port                int
	client              kubernetes.Interface
	clusterMonitor      *actor.PID
	isMember            bool
	shutdown            bool
	cancelWatch         context.CancelFunc
	watchWorkers        sync.WaitGroup
	retryInitialBackoff time.Duration
	retryMaxBackoff     time.Duration
}

// make sure our Provider complies with the ClusterProvider interface
var _ cluster.ClusterProvider = (*Provider)(nil)

// New creates a new Kubernetes Provider using the in-cluster configuration.
func New(opts ...Option) (*Provider, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}

	return NewWithConfig(config, opts...)
}

// NewWithConfig creates a new Kubernetes Provider using the given REST configuration and options.
func NewWithConfig(config *rest.Config, opts ...Option) (*Provider, error) {
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}

	return NewWithClient(clientset, opts...)
}

// NewWithClient creates a new Kubernetes Provider using the given kubernetes.Interface client and options.
func NewWithClient(client kubernetes.Interface, opts ...Option) (*Provider, error) {
	if client == nil {
		return nil, errors.New("kubernetes client must not be nil")
	}

	p := &Provider{
		client:              client,
		namespaceFile:       filepath.Join(string(filepath.Separator), "var", "run", "secrets", "kubernetes.io", "serviceaccount", "namespace"),
		retryInitialBackoff: defaultRetryInitialBackoff,
		retryMaxBackoff:     defaultRetryMaxBackoff,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}

	return p, nil
}

// init validates configuration and initializes the cluster provider.
func (p *Provider) init(c *cluster.Cluster, isMember bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.shutdown {
		return ErrProviderShuttingDown
	}

	if c == nil || c.ActorSystem == nil || c.Config == nil {
		return errors.New("cluster, actor system, and config must not be nil")
	}

	clusterName := c.Config.Name
	if clusterName == "" {
		return errors.New("cluster name must not be empty")
	}
	if errs := validation.IsValidLabelValue(clusterName); len(errs) > 0 {
		return fmt.Errorf("invalid cluster name %q for kubernetes label value: %s", clusterName, strings.Join(errs, "; "))
	}

	memberID := c.ActorSystem.ID
	var knownKinds []string
	if isMember {
		if memberID == "" {
			return errors.New("actor system ID must not be empty")
		}
		if errs := validation.IsValidLabelValue(memberID); len(errs) > 0 {
			return fmt.Errorf("invalid actor system ID %q for kubernetes label value: %s", memberID, strings.Join(errs, "; "))
		}

		knownKinds = c.GetClusterKinds()
		if len(knownKinds) == 0 && len(c.Config.Kinds) > 0 {
			knownKinds = make([]string, 0, len(c.Config.Kinds))
			for k := range c.Config.Kinds {
				knownKinds = append(knownKinds, k)
			}
		}
		for _, kind := range knownKinds {
			labelKey := labelKindPrefix + kind
			if errs := validation.IsQualifiedName(labelKey); len(errs) > 0 {
				return fmt.Errorf("invalid cluster kind %q for kubernetes label key %q: %s", kind, labelKey, strings.Join(errs, "; "))
			}
		}
	}

	host, port, err := c.ActorSystem.GetHostPort()
	if err != nil {
		return err
	}
	if isMember && (port < 1 || port > 65535) {
		return fmt.Errorf("invalid member port %d: must be between 1 and 65535", port)
	}

	ns, err := p.resolveNamespaceLocked()
	if err != nil {
		return err
	}

	podName := p.podName
	if isMember && podName == "" {
		podName = strings.TrimSpace(os.Getenv("POD_NAME"))
		if podName == "" {
			hostname, hostErr := os.Hostname()
			if hostErr != nil {
				return fmt.Errorf("unable to determine pod name from hostname: %w", hostErr)
			}
			podName = strings.TrimSpace(hostname)
		}
		if podName == "" {
			return errors.New("unable to determine pod name")
		}
	}

	p.cluster = c
	p.id = memberID
	p.knownKinds = knownKinds
	p.clusterName = clusterName
	p.namespace = ns
	p.podName = podName
	p.isMember = isMember
	p.host = host
	p.port = port
	p.address = fmt.Sprintf("%s:%d", host, port)
	return nil
}

// StartMember registers the member in the Kubernetes cluster and starts watching cluster pods.
func (p *Provider) StartMember(c *cluster.Cluster) error {
	if err := p.init(c, true); err != nil {
		return err
	}

	if err := p.startClusterMonitor(c); err != nil {
		return err
	}

	p.registerMemberAsync(c)
	p.startWatchingClusterAsync(c)

	return nil
}

// StartClient starts watching cluster pods in read-only client mode.
func (p *Provider) StartClient(c *cluster.Cluster) error {
	if err := p.init(c, false); err != nil {
		return err
	}

	if err := p.startClusterMonitor(c); err != nil {
		return err
	}

	p.startWatchingClusterAsync(c)
	return nil
}

// Shutdown stops the provider. The argument is kept for API compatibility.
func (p *Provider) Shutdown(_ bool) error {
	p.mu.Lock()
	if p.shutdown {
		p.mu.Unlock()
		return nil
	}
	p.shutdown = true
	c := p.cluster
	monitor := p.clusterMonitor
	isMember := p.isMember
	cancelWatch := p.cancelWatch
	p.mu.Unlock()

	if c == nil {
		if cancelWatch != nil {
			cancelWatch()
		}
		return nil
	}

	c.Logger().Info("Shutting down k8s cluster provider")
	if monitor != nil {
		if isMember {
			if err := c.ActorSystem.Root.RequestFuture(monitor, &DeregisterMember{}, 5*time.Second).Wait(); err != nil {
				c.Logger().Error("Failed to deregister member - cluster monitor did not respond, proceeding with shutdown", slog.Any("error", err))
			}
		}

		if err := c.ActorSystem.Root.RequestFuture(monitor, &StopWatchingCluster{}, 5*time.Second).Wait(); err != nil {
			c.Logger().Error("Failed to stop watching cluster - cluster monitor did not respond, proceeding with shutdown", slog.Any("error", err))
		}

		_ = c.ActorSystem.Root.StopFuture(monitor).Wait()
	}

	// Ensure watch goroutine is cancelled even if StopWatchingCluster timed out.
	p.mu.Lock()
	if p.cancelWatch != nil {
		p.cancelWatch()
		p.cancelWatch = nil
	}
	p.clusterMonitor = nil
	p.mu.Unlock()
	p.watchWorkers.Wait()

	return nil
}

func (p *Provider) isShutdown() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shutdown
}

func (p *Provider) startClusterMonitor(c *cluster.Cluster) error {
	monitor, err := c.ActorSystem.Root.SpawnNamed(actor.PropsFromProducer(func() actor.Actor {
		return newClusterMonitor(p)
	}), "k8s-cluster-monitor")
	if err != nil {
		c.Logger().Error("Failed to start k8s-cluster-monitor actor", slog.Any("error", err))
		return err
	}

	p.mu.Lock()
	if p.shutdown {
		p.mu.Unlock()
		c.ActorSystem.Root.Stop(monitor)
		return ErrProviderShuttingDown
	}
	p.clusterMonitor = monitor
	p.mu.Unlock()
	return nil
}

func (p *Provider) registerMemberAsync(c *cluster.Cluster) {
	p.mu.Lock()
	monitor := p.clusterMonitor
	p.mu.Unlock()
	if monitor != nil {
		c.ActorSystem.Root.Send(monitor, &RegisterMember{})
	}
}

func (p *Provider) registerMember(timeout time.Duration) error {
	if p.isShutdown() {
		return ErrProviderShuttingDown
	}

	p.cluster.Logger().Info("Registering service in Kubernetes", slog.String("podName", p.podName), slog.String("address", p.address))

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	pod, err := p.client.CoreV1().Pods(p.namespace).Get(ctx, p.podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("unable to get own pod information for %s: %w", p.podName, err)
	}

	p.cluster.Logger().Info("Using Kubernetes namespace", slog.String("namespace", pod.Namespace), slog.Int("port", p.port))

	labelPatch := make(map[string]interface{})

	// Clear any stale cluster.proto.actor/* labels from previous runs on the same pod.
	for key := range pod.Labels {
		if strings.HasPrefix(key, LabelPrefix) {
			labelPatch[key] = nil
		}
	}

	// Set freshly computed cluster labels so they always take precedence over stale labels.
	labelPatch[LabelCluster] = p.clusterName
	labelPatch[LabelPort] = strconv.Itoa(p.port)
	labelPatch[LabelMemberID] = p.id

	for _, kind := range p.knownKinds {
		labelPatch[labelKindPrefix+kind] = "true"
	}

	return p.patchPodLabels(ctx, pod.GetNamespace(), pod.GetName(), labelPatch)
}

func (p *Provider) startWatchingClusterAsync(c *cluster.Cluster) {
	p.mu.Lock()
	monitor := p.clusterMonitor
	p.mu.Unlock()
	if monitor != nil {
		c.ActorSystem.Root.Send(monitor, &StartWatchingCluster{ClusterName: p.clusterName})
	}
}

func (p *Provider) startWatchingCluster() error {
	p.mu.Lock()
	if p.shutdown {
		p.mu.Unlock()
		return ErrProviderShuttingDown
	}
	if p.cancelWatch != nil {
		p.cancelWatch()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelWatch = cancel
	p.watchWorkers.Add(1)
	p.mu.Unlock()

	selector := k8slabels.SelectorFromSet(k8slabels.Set{LabelCluster: p.clusterName}).String()
	p.cluster.Logger().Debug("Starting to watch pods", slog.String("selector", selector), slog.String("namespace", p.namespace))

	go func() {
		defer p.watchWorkers.Done()
		backoff := p.retryInitialBackoff
		for {
			select {
			case <-ctx.Done():
				p.cluster.Logger().Debug("Stopping watch on pods")
				return
			default:
			}

			healthy, err := p.watchPods(ctx, selector)
			if err == nil {
				return
			}

			if ctx.Err() != nil {
				p.cluster.Logger().Debug("Stopping watch on pods")
				return
			}

			if healthy {
				backoff = p.retryInitialBackoff
			}

			p.cluster.Logger().Error("Error watching pods, will retry", slog.Any("error", err), slog.Duration("backoff", backoff))
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				p.cluster.Logger().Debug("Stopping watch on pods")
				return
			case <-timer.C:
			}

			if backoff > p.retryMaxBackoff/2 {
				backoff = p.retryMaxBackoff
			} else {
				backoff *= 2
			}
		}
	}()

	return nil
}

func (p *Provider) stopWatchingCluster() {
	p.mu.Lock()
	if p.cancelWatch != nil {
		p.cancelWatch()
		p.cancelWatch = nil
	}
	p.mu.Unlock()
	p.watchWorkers.Wait()
}

func (p *Provider) watchPods(ctx context.Context, selector string) (bool, error) {
	// Perform a full List before starting Watch to reconcile local state and
	// purge any pods deleted while disconnected.
	podList, err := p.client.CoreV1().Pods(p.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: selector,
	})
	if err != nil {
		err = fmt.Errorf("unable to list pods: %w", err)
		p.cluster.Logger().Error(err.Error(), slog.Any("error", err))
		return false, err
	}

	clusterPods := make(map[types.UID]*v1.Pod, len(podList.Items))
	for i := range podList.Items {
		if podList.Items[i].Labels[LabelCluster] == p.clusterName {
			pod := podList.Items[i].DeepCopy()
			clusterPods[pod.UID] = pod
		}
	}
	if ctx.Err() != nil {
		return false, nil
	}
	p.publishTopology(clusterPods)

	watcher, err := p.client.CoreV1().Pods(p.namespace).Watch(ctx, metav1.ListOptions{
		LabelSelector:   selector,
		ResourceVersion: podList.ResourceVersion,
		Watch:           true,
	})
	if err != nil {
		err = fmt.Errorf("unable to watch pods: %w", err)
		p.cluster.Logger().Error(err.Error(), slog.Any("error", err))
		return false, err
	}
	defer watcher.Stop()

	watchStarted := time.Now()
	p.cluster.Logger().Info("Pod watcher started")

	for {
		select {
		case <-ctx.Done():
			return true, nil
		case event, ok := <-watcher.ResultChan():
			if !ok {
				p.cluster.Logger().Info("Pod watcher channel closed, will reconnect")
				return time.Since(watchStarted) >= p.retryInitialBackoff, fmt.Errorf("pod watcher channel closed")
			}

			if event.Type == watch.Error {
				watchErr := apierrors.FromObject(event.Object)
				p.cluster.Logger().Error("Pod watcher received error event", slog.Any("error", watchErr))
				return time.Since(watchStarted) >= p.retryInitialBackoff, watchErr
			}

			if event.Type == watch.Bookmark {
				continue
			}

			pod, ok := event.Object.(*v1.Pod)
			if !ok {
				p.cluster.Logger().Error("Unexpected watch event object type", slog.String("type", fmt.Sprintf("%T", event.Object)))
				continue
			}

			p.processPodEvent(clusterPods, event, pod)
		}
	}
}

func (p *Provider) processPodEvent(clusterPods map[types.UID]*v1.Pod, event watch.Event, pod *v1.Pod) {
	p.cluster.Logger().Debug("Watcher reported event for pod", slog.Any("eventType", event.Type), slog.String("podName", pod.Name))

	podClusterName, hasClusterName := pod.Labels[LabelCluster]
	if !hasClusterName || podClusterName != p.clusterName {
		if _, existed := clusterPods[pod.UID]; !existed {
			return
		}
		p.cluster.Logger().Info("Pod is no longer a member of this cluster", slog.String("podName", pod.Name), slog.String("otherCluster", podClusterName))
		delete(clusterPods, pod.UID)
	} else {
		switch event.Type {
		case watch.Deleted:
			delete(clusterPods, pod.UID)
		case watch.Added, watch.Modified:
			clusterPods[pod.UID] = pod
		default:
			p.cluster.Logger().Debug("Ignoring unsupported watch event type", slog.Any("eventType", event.Type), slog.String("podName", pod.Name))
			return
		}
	}

	p.publishTopology(clusterPods)
}

func (p *Provider) publishTopology(clusterPods map[types.UID]*v1.Pod) {
	if p.cluster.Logger().Enabled(context.Background(), slog.LevelDebug) {
		logCurrentPods(clusterPods, p.cluster.Logger())
	}

	members := mapPodsToMembers(clusterPods, p.cluster.Logger())

	p.cluster.Logger().Info("Topology received from Kubernetes", slog.Any("members", members))
	p.cluster.MemberList.UpdateClusterTopology(members)
}

func logCurrentPods(clusterPods map[types.UID]*v1.Pod, logger *slog.Logger) {
	podNames := make([]string, 0, len(clusterPods))
	for _, pod := range clusterPods {
		podNames = append(podNames, pod.Name)
	}
	logger.Debug("Detected cluster pods are now", slog.Int("numberOfPods", len(clusterPods)), slog.Any("podNames", podNames))
}

func mapPodsToMembers(clusterPods map[types.UID]*v1.Pod, logger *slog.Logger) []*cluster.Member {
	// Sort pods deterministically by (CreationTimestamp, UID) so duplicate member IDs
	// are always resolved consistently in favor of the earlier-created pod.
	pods := make([]*v1.Pod, 0, len(clusterPods))
	for _, pod := range clusterPods {
		if pod != nil {
			pods = append(pods, pod)
		}
	}
	sort.Slice(pods, func(i, j int) bool {
		if !pods[i].CreationTimestamp.Equal(&pods[j].CreationTimestamp) {
			return pods[i].CreationTimestamp.Before(&pods[j].CreationTimestamp)
		}
		return pods[i].UID < pods[j].UID
	})

	members := make([]*cluster.Member, 0, len(pods))
	seenMemberIDs := make(map[string]types.UID, len(pods))

	for _, clusterPod := range pods {
		if !clusterPod.DeletionTimestamp.IsZero() {
			logger.Debug("Skipping terminating pod", slog.String("podName", clusterPod.Name))
			continue
		}

		if clusterPod.Status.Phase != v1.PodRunning || clusterPod.Status.PodIP == "" {
			logger.Debug("Pod is not in Running state with a valid PodIP", slog.String("podName", clusterPod.Name), slog.String("podIP", clusterPod.Status.PodIP), slog.String("podPhase", string(clusterPod.Status.Phase)))
			continue
		}

		if len(clusterPod.Status.ContainerStatuses) == 0 {
			logger.Debug("Pod has no container statuses yet", slog.String("podName", clusterPod.Name))
			continue
		}

		alive := true
		for _, status := range clusterPod.Status.ContainerStatuses {
			if !status.Ready {
				logger.Debug("Pod container is not ready", slog.String("podName", clusterPod.Name), slog.String("containerName", status.Name))
				alive = false
				break
			}
		}
		if !alive {
			continue
		}

		mid := strings.TrimSpace(clusterPod.Labels[LabelMemberID])
		if mid == "" {
			logger.Warn("Skipping pod with empty cluster member ID", slog.String("podName", clusterPod.Name))
			continue
		}
		if existingUID, exists := seenMemberIDs[mid]; exists && existingUID != clusterPod.UID {
			logger.Warn("Duplicate cluster member ID detected; ignoring colliding pod",
				slog.String("memberID", mid),
				slog.String("podName", clusterPod.Name),
				slog.String("podUID", string(clusterPod.UID)),
				slog.String("existingUID", string(existingUID)))
			continue
		}

		portVal, err := strconv.ParseInt(clusterPod.Labels[LabelPort], 10, 32)
		if err != nil || portVal < 1 || portVal > 65535 {
			logger.Error("Invalid pod port label", slog.String("podName", clusterPod.Name), slog.String("portLabel", clusterPod.Labels[LabelPort]), slog.Any("error", err))
			continue
		}

		var kinds []string
		for key, value := range clusterPod.Labels {
			if strings.HasPrefix(key, labelKindPrefix) && value == "true" {
				kind := strings.TrimPrefix(key, labelKindPrefix)
				if kind != "" {
					kinds = append(kinds, kind)
				}
			}
		}
		sort.Strings(kinds)

		seenMemberIDs[mid] = clusterPod.UID

		logger.Debug("Pod is running and all containers are ready", slog.String("podName", clusterPod.Name), slog.String("podIP", clusterPod.Status.PodIP), slog.String("podPhase", string(clusterPod.Status.Phase)))

		members = append(members, &cluster.Member{
			Id:    mid,
			Host:  clusterPod.Status.PodIP,
			Port:  int32(portVal),
			Kinds: kinds,
		})
	}

	return members
}

func (p *Provider) deregisterMember(timeout time.Duration) error {
	p.cluster.Logger().Info("Deregistering service from Kubernetes", slog.String("podName", p.podName), slog.String("address", p.address))

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	pod, err := p.client.CoreV1().Pods(p.namespace).Get(ctx, p.podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("unable to get own pod information for %s: %w", p.podName, err)
	}

	labelPatch := make(map[string]interface{})
	for labelKey := range pod.Labels {
		if strings.HasPrefix(labelKey, LabelPrefix) {
			labelPatch[labelKey] = nil
		}
	}

	if len(labelPatch) == 0 {
		return nil
	}

	return p.patchPodLabels(ctx, pod.GetNamespace(), pod.GetName(), labelPatch)
}

// patchPodLabels applies a JSON Merge Patch targeting only metadata.labels keys in labelPatch,
// avoiding replacement of unrelated pod labels and working even when metadata.labels is absent.
func (p *Provider) patchPodLabels(ctx context.Context, namespace, podName string, labelPatch map[string]interface{}) error {
	p.cluster.Logger().Debug("Patching pod labels", slog.String("podName", podName), slog.Any("labelPatch", labelPatch))

	payload := map[string]interface{}{
		"metadata": map[string]interface{}{
			"labels": labelPatch,
		},
	}

	payloadData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("unable to marshal pod label patch: %w", err)
	}

	_, err = p.client.CoreV1().Pods(namespace).Patch(ctx, podName, types.MergePatchType, payloadData, metav1.PatchOptions{})
	return err
}

func (p *Provider) resolveNamespaceLocked() (string, error) {
	if p.namespace != "" {
		return p.namespace, nil
	}

	if envNS := strings.TrimSpace(os.Getenv("POD_NAMESPACE")); envNS != "" {
		return envNS, nil
	}

	content, err := os.ReadFile(p.namespaceFile)
	if err != nil {
		return "", fmt.Errorf("unable to determine kubernetes namespace from %s (set WithNamespace or POD_NAMESPACE): %w", p.namespaceFile, err)
	}

	ns := strings.TrimSpace(string(content))
	if ns == "" {
		return "", fmt.Errorf("kubernetes namespace file %s is empty", p.namespaceFile)
	}

	return ns, nil
}
