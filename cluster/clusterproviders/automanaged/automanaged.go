// Package automanaged provides a simple cluster provider for development and tests.
package automanaged

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/cluster"
	"github.com/labstack/echo/v4"
	"golang.org/x/sync/errgroup"
)

// AutoManagedProvider is a simple provider storing cluster state in memory and HTTP endpoints.
type AutoManagedProvider struct {
	deregistered               bool
	shutdown                   bool
	activeProvider             *echo.Echo
	activeProviderRunning      bool
	activeProviderTesting      bool
	httpClient                 *http.Client
	monitoringStatus           bool
	clusterName                string
	address                    string
	autoManagePort             int
	memberPort                 int
	knownKinds                 []string
	knownNodes                 []*NodeModel
	hosts                      []string
	refreshTTL                 time.Duration
	clusterTTLError            error
	clusterMonitorError        error
	cluster                    *cluster.Cluster
	clusterTTLErrorMutex       sync.Mutex
	clusterMonitorErrorMutex   sync.Mutex
	shutdownMutex              sync.Mutex
	deregisteredMutex          sync.Mutex
	activeProviderRunningMutex sync.Mutex
	ctx                        context.Context
	cancel                     context.CancelFunc
	monitorDone                chan struct{}
	serverDone                 chan struct{}
}

// New creates a AutoManagedProvider that connects locally
func New() *AutoManagedProvider {
	return NewWithConfig(
		2*time.Second,
		6330,
		"localhost:6330",
	)
}

// NewWithConfig creates an Automanaged Provider that connects to an all the hosts
func NewWithConfig(refreshTTL time.Duration, autoManPort int, hosts ...string) *AutoManagedProvider {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 5 * time.Second,
		}).DialContext,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxConnsPerHost:       10,
	}

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   2 * time.Second,
	}

	p := &AutoManagedProvider{
		hosts:                 hosts,
		httpClient:            httpClient,
		refreshTTL:            refreshTTL,
		autoManagePort:        autoManPort,
		activeProviderRunning: false,
		monitoringStatus:      false,
	}

	return p
}

// NewWithTesting creates a testable provider
func NewWithTesting(refreshTTL time.Duration, autoManPort int, activeProvider *echo.Echo, hosts ...string) *AutoManagedProvider {
	p := NewWithConfig(refreshTTL, autoManPort, hosts...)
	p.activeProviderTesting = true
	p.activeProvider = activeProvider
	return p
}

func (p *AutoManagedProvider) init(cluster *cluster.Cluster) error {
	if p.isShutdown() {
		return fmt.Errorf("automanaged cluster provider is shut down")
	}
	host, port, err := cluster.ActorSystem.GetHostPort()
	if err != nil {
		return err
	}

	p.clusterName = cluster.Config.Name
	p.address = host
	p.memberPort = port
	p.knownKinds = cluster.GetClusterKinds()
	p.deregistered = false
	p.shutdown = false
	p.cluster = cluster
	p.ctx, p.cancel = context.WithCancel(context.Background())
	return nil
}

// StartMember joins the cluster as a member and begins monitoring status changes.
func (p *AutoManagedProvider) StartMember(cluster *cluster.Cluster) error {
	if err := p.init(cluster); err != nil {
		return err
	}
	if err := p.updateTTL(); err != nil {
		p.cancel()
		return err
	}
	p.monitorMemberStatusChanges()
	return nil
}

// StartClient connects to the cluster in client mode without registering this node.
func (p *AutoManagedProvider) StartClient(cluster *cluster.Cluster) error {
	if err := p.init(cluster); err != nil {
		return err
	}
	// p.UpdateTTL()
	p.monitorMemberStatusChanges()
	return nil
}

// DeregisterMember set the shutdown to true preventing anymore TTL updates
func (p *AutoManagedProvider) DeregisterMember() error {
	p.deregisteredMutex.Lock()
	defer p.deregisteredMutex.Unlock()

	p.deregistered = true
	return nil
}

// Shutdown cancels monitoring, closes the health server and joins background work.
func (p *AutoManagedProvider) Shutdown(_ bool) error {
	p.shutdownMutex.Lock()
	p.shutdown = true
	p.shutdownMutex.Unlock()
	if p.cancel != nil {
		p.cancel()
	}
	p.activeProviderRunningMutex.Lock()
	var err error
	if p.activeProvider != nil {
		// Let the server close its tracked listener first. Closing the raw
		// listener first can make Server.Close report our own net.ErrClosed.
		err = p.activeProvider.Close()
		if p.activeProvider.Listener != nil {
			// Close also covers shutdown before Serve registers the listener.
			// Only this fallback may ignore an already-closed listener; retain
			// operational errors from both the server and listener cleanup.
			if closeErr := p.activeProvider.Listener.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
				err = errors.Join(err, closeErr)
			}
		}
	}
	p.activeProviderRunningMutex.Unlock()
	if p.monitorDone != nil {
		<-p.monitorDone
	}
	if p.serverDone != nil {
		<-p.serverDone
	}
	p.httpClient.CloseIdleConnections()
	return err
}

// UpdateTTL sets up an endpoint to respond to other members.
// Listener errors are available through GetHealthStatus.
func (p *AutoManagedProvider) UpdateTTL() {
	_ = p.updateTTL()
}

func (p *AutoManagedProvider) updateTTL() error {
	p.activeProviderRunningMutex.Lock()
	defer p.activeProviderRunningMutex.Unlock()
	running := p.activeProviderRunning

	if p.isShutdown() || p.isDeregistered() {
		if running {
			if err := p.activeProvider.Close(); err != nil {
				p.cluster.Logger().Error("failed to close active provider", slog.Any("error", err))
			}
		}
		return nil
	}

	if running {
		return nil
	}

	// it's not running, and it's not shutdown or de-registered
	// it's also not a test (this should be refactored)

	if !p.activeProviderTesting {
		p.activeProvider = echo.New()
		p.activeProvider.HideBanner = true
		p.activeProvider.GET("/_health", func(ctx echo.Context) error {
			return ctx.JSON(http.StatusOK, p.getCurrentNode())
		})
	}
	appURI := fmt.Sprintf("0.0.0.0:%d", p.autoManagePort)
	listener, err := net.Listen("tcp", appURI)
	if err != nil {
		p.clusterTTLErrorMutex.Lock()
		p.clusterTTLError = err
		p.clusterTTLErrorMutex.Unlock()
		p.cluster.Logger().Error("Failed to listen for automanaged health queries", slog.Any("error", err))
		return err
	}
	// Publish the listener before starting Serve so Shutdown can close it even
	// when the server goroutine has not been scheduled yet.
	p.activeProvider.Listener = listener
	p.activeProviderRunning = true
	done := make(chan struct{})
	p.serverDone = done
	go func() {
		defer close(done)
		if err := p.activeProvider.Start(appURI); err != nil && err != http.ErrServerClosed && !p.isShutdown() {
			p.cluster.Logger().Error("Automanaged health server stopped", slog.Any("error", err))
		}

		p.activeProviderRunningMutex.Lock()
		p.activeProviderRunning = false
		p.activeProviderRunningMutex.Unlock()
	}()
	return nil
}

// MonitorMemberStatusChanges creates a go routine that continuously checks other members
func (p *AutoManagedProvider) monitorMemberStatusChanges() {
	if !p.monitoringStatus {
		p.monitorDone = make(chan struct{})
		go func() {
			defer close(p.monitorDone)
			for !p.isShutdown() && !p.isDeregistered() {
				p.monitorStatuses()
				timer := time.NewTimer(p.refreshTTL)
				select {
				case <-p.ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	p.monitoringStatus = true
}

// GetHealthStatus returns an error if the cluster health status has problems
func (p *AutoManagedProvider) GetHealthStatus() error {
	var err error
	p.clusterTTLErrorMutex.Lock()
	p.clusterMonitorErrorMutex.Lock()
	defer p.clusterMonitorErrorMutex.Unlock()
	defer p.clusterTTLErrorMutex.Unlock()

	if p.clusterTTLError != nil {
		err = fmt.Errorf("TTL: %s", p.clusterTTLError.Error())
	}

	if p.clusterMonitorError != nil {
		if err != nil {
			err = fmt.Errorf("%s - Monitor: %s", err.Error(), p.clusterMonitorError.Error())
		} else {
			err = fmt.Errorf("monitor: %s", p.clusterMonitorError.Error())
		}
	}

	return err
}

//
// Private methods
//

// monitorStatuses checks for node changes in the cluster
func (p *AutoManagedProvider) monitorStatuses() {
	p.clusterMonitorErrorMutex.Lock()
	defer p.clusterMonitorErrorMutex.Unlock()

	autoManagedNodes, err := p.checkNodes()
	if err != nil && len(autoManagedNodes) == 0 {
		p.cluster.Logger().Error("Failure reaching nodes", slog.Any("error", err))
		p.clusterMonitorError = err
		return
	}
	if p.ctx.Err() != nil {
		return
	}
	// we should probably check if the cluster needs to be updated.
	var members []*cluster.Member
	var newNodes []*NodeModel
	for _, node := range autoManagedNodes {
		if node == nil || node.ClusterName != p.clusterName {
			continue
		}
		ms := &cluster.Member{
			Id:    node.ID,
			Host:  node.Address,
			Port:  int32(node.Port),
			Kinds: node.Kinds,
		}
		members = append(members, ms)
		newNodes = append(newNodes, node)
	}

	p.knownNodes = newNodes
	p.clusterMonitorError = nil
	// publish the current cluster topology onto the event stream
	p.cluster.MemberList.UpdateClusterTopology(members)
}

// checkNodes pings all the nodes and returns the new cluster topology
func (p *AutoManagedProvider) checkNodes() ([]*NodeModel, error) {
	allNodes := make([]*NodeModel, len(p.hosts))
	var g errgroup.Group

	for idx, host := range p.hosts {
		idx, host := idx, host // https://golang.org/doc/faq#closures_and_goroutines

		// Calling go funcs to execute the node check
		g.Go(func() error {
			url := fmt.Sprintf("http://%s/_health", host)
			req, err := http.NewRequestWithContext(p.ctx, http.MethodGet, url, nil)
			if err != nil {
				p.cluster.Logger().Error("Couldn't request node health status", slog.Any("error", err), slog.String("autoManMemberUrl", url))
				return err
			}

			resp, err := p.httpClient.Do(req)
			if err != nil {
				p.cluster.Logger().Error("Bad connection to the node health status", slog.Any("error", err), slog.String("autoManMemberUrl", url))
				return err
			}

			defer resp.Body.Close() // nolint: errcheck

			if resp.StatusCode != http.StatusOK {
				err = fmt.Errorf("non 200 status returned: %d - from node: %s", resp.StatusCode, host)
				p.cluster.Logger().Error("Bad response from the node health status", slog.Any("error", err), slog.String("autoManMemberUrl", url))
				return err
			}

			var node *NodeModel
			err = json.NewDecoder(resp.Body).Decode(&node)
			if err != nil {
				err = fmt.Errorf("could not deserialize response: %v - from node: %s", resp, host)
				p.cluster.Logger().Error("Bad data from the node health status", slog.Any("error", err), slog.String("autoManMemberUrl", url))
				return err
			}

			allNodes[idx] = node
			return nil
		})
	}

	// waits until all functions have returned
	err := g.Wait()
	var retNodes []*NodeModel

	// clear out the nil ones
	for _, node := range allNodes {
		if node != nil {
			retNodes = append(retNodes, node)
		}
	}

	return retNodes, err
}

func (p *AutoManagedProvider) isShutdown() bool {
	p.shutdownMutex.Lock()
	defer p.shutdownMutex.Unlock()
	return p.shutdown
}

func (p *AutoManagedProvider) isDeregistered() bool {
	p.deregisteredMutex.Lock()
	defer p.deregisteredMutex.Unlock()
	return p.deregistered
}

func (p *AutoManagedProvider) getCurrentNode() *NodeModel {
	return NewNode(p.clusterName, p.cluster.ActorSystem.ID, p.address, p.memberPort, p.autoManagePort, p.knownKinds)
}
