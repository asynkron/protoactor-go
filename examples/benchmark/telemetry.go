package benchmark

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	actorotel "github.com/asynkron/protoactor-go/actor/middleware/opentelemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const samplingPolicy = "first-N-measured-receives-per-run/v1"

// TelemetryOptions bounds collection independently of workload size. Endpoint
// accepts a single sanitized JSON POST, not OTLP. Empty means local capture only.
type TelemetryOptions struct {
	SampleLimit int
	Endpoint    string
}

func (o TelemetryOptions) validate() error {
	if o.SampleLimit < 1 || o.SampleLimit > 256 {
		return errors.New("telemetry sample limit must be in 1..256")
	}
	if o.Endpoint != "" {
		u, err := url.Parse(o.Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(o.Endpoint) > 2048 {
			return errors.New("telemetry endpoint must be HTTP(S), without credentials, query or fragment")
		}
	}
	return nil
}

// SignalIdentity is repeated in both signals. Run/configuration identities are
// resource attributes, never metric labels. No host paths or actor PIDs escape.
type SignalIdentity struct {
	Service  string `json:"service_name"`
	RunID    string `json:"run_id"`
	Workload string `json:"workload"`
	Revision string `json:"revision"`
	ConfigID string `json:"configuration_id"`
}

// SpanRecord is an allowlisted projection of a completed SDK span.
type SpanRecord struct {
	Identity  SignalIdentity `json:"identity"`
	TraceID   string         `json:"trace_id"`
	SpanID    string         `json:"span_id"`
	ParentID  string         `json:"parent_span_id"`
	Operation string         `json:"operation"`
	StartedAt time.Time      `json:"started_at"`
	EndedAt   time.Time      `json:"ended_at"`
}

// LogRecord describes a completed actor receive, correlated inside the active
// middleware span. Its fixed event and operation contain no message contents.
type LogRecord struct {
	Identity  SignalIdentity `json:"identity"`
	TraceID   string         `json:"trace_id"`
	SpanID    string         `json:"span_id"`
	Operation string         `json:"operation"`
	Event     string         `json:"event"`
	Timestamp time.Time      `json:"timestamp"`
}

// Signals is the sanitized collector input. Selection is exact on all identity
// fields, including the explicit benchmark service and manifest run ID.
type Signals struct {
	Spans []SpanRecord `json:"spans"`
	Logs  []LogRecord  `json:"logs"`
}

// TelemetrySummary applies one UTC window, sampling policy and accounting to
// both signals. Exported counts mean HTTP acknowledgement, not durable storage.
type TelemetrySummary struct {
	SchemaVersion  string         `json:"schema_version"`
	WorkloadStatus string         `json:"workload_status"`
	Identity       SignalIdentity `json:"identity"`
	StartedAt      time.Time      `json:"started_at"`
	EndedAt        time.Time      `json:"ended_at"`
	Policy         string         `json:"sampling_policy"`
	Limit          int            `json:"sample_limit"`
	Eligible       int64          `json:"eligible_receives"`
	Sampled        int64          `json:"sampled_receives"`
	Dropped        int64          `json:"sampling_drops"`
	ExportStatus   string         `json:"export_status"`
	ExportedSpans  int            `json:"exported_spans"`
	ExportedLogs   int            `json:"exported_logs"`
	ExportDrops    int            `json:"export_drops"`
	Signals        Signals        `json:"signals"`
}

// SelectSignals is the downstream attribution boundary for mixed sink input.
// Foreign services/runs/configurations are discarded before correlation checks.
// Selected input must be bounded and every log must resolve to a real actor
// span with an exported ancestor in the same trace; arbitrary strings never
// substitute for valid trace/span identities or parentage.
func SelectSignals(identity SignalIdentity, input Signals) (Signals, error) {
	selected := Signals{Spans: []SpanRecord{}, Logs: []LogRecord{}}
	if identity.Service != "protoactor.benchmark."+identity.Workload || (identity.Workload != "ping" && identity.Workload != "spawn") ||
		!validHex(identity.RunID, 16) || !validHex(identity.ConfigID, 32) || !validHex(identity.Revision, 20) && !validHex(identity.Revision, 32) {
		return selected, errors.New("invalid benchmark identity")
	}
	spans := make(map[string]SpanRecord)
	for _, span := range input.Spans {
		if span.Identity != identity {
			continue
		}
		if len(selected.Spans) >= 356 || !validOperation(identity.Workload, span.Operation) || span.StartedAt.IsZero() || span.EndedAt.Before(span.StartedAt) {
			return selected, errors.New("invalid or unbounded selected span")
		}
		if _, err := trace.TraceIDFromHex(span.TraceID); err != nil {
			return selected, errors.New("invalid trace ID")
		}
		if _, err := trace.SpanIDFromHex(span.SpanID); err != nil {
			return selected, errors.New("invalid span ID")
		}
		key := span.TraceID + "/" + span.SpanID
		if _, exists := spans[key]; exists {
			return selected, errors.New("duplicate selected span")
		}
		spans[key] = span
		selected.Spans = append(selected.Spans, span)
	}
	for _, span := range selected.Spans {
		if span.Operation == "iteration" {
			if span.ParentID != "0000000000000000" {
				return selected, errors.New("iteration is not a trace root")
			}
			continue
		}
		// Follow to the iteration root; bounded traversal also rejects cycles.
		parent := span
		for depth := 0; ; depth++ {
			var exists bool
			parent, exists = spans[parent.TraceID+"/"+parent.ParentID]
			if !exists || depth >= len(spans) {
				return selected, errors.New("actor span has no exported iteration ancestor")
			}
			if parent.StartedAt.After(span.StartedAt) {
				return selected, errors.New("actor span predates its ancestor")
			}
			if parent.Operation == "iteration" {
				break
			}
		}
	}
	logged := make(map[string]bool)
	for _, log := range input.Logs {
		if log.Identity != identity {
			continue
		}
		key := log.TraceID + "/" + log.SpanID
		span, exists := spans[key]
		if len(selected.Logs) >= 256 || !exists || span.Operation == "iteration" || log.Operation != span.Operation || log.Event != "actor.receive.completed" ||
			log.Timestamp.Before(span.StartedAt) || log.Timestamp.After(span.EndedAt) || logged[key] {
			return selected, errors.New("invalid or unbounded correlated log")
		}
		logged[key] = true
		selected.Logs = append(selected.Logs, log)
	}
	if len(selected.Spans)-len(selected.Logs) > 100 {
		return selected, errors.New("too many iteration roots")
	}
	for _, span := range selected.Spans {
		if span.Operation != "iteration" && !logged[span.TraceID+"/"+span.SpanID] {
			return selected, errors.New("actor span is missing its log")
		}
	}
	return selected, nil
}

func validOperation(workload, operation string) bool {
	return operation == "iteration" || workload == "ping" && (operation == "ping.start" || operation == "ping.message") ||
		workload == "spawn" && (operation == "spawn.request" || operation == "spawn.result")
}

func validHex(value string, size int) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == size && hex.EncodeToString(decoded) == value
}

type telemetryKey struct{}
type iterationTelemetry struct {
	run *telemetryRun
	ctx context.Context
}

// InstrumentRoot supplies the iteration parent to external actor sends. With
// telemetry disabled (including warm-up) it returns the original root unchanged.
func InstrumentRoot(ctx context.Context, root *actor.RootContext) *actor.RootContext {
	if active, ok := ctx.Value(telemetryKey{}).(iterationTelemetry); ok {
		headers := propagation.MapCarrier{}
		otel.GetTextMapPropagator().Inject(active.ctx, headers)
		return root.Copy().WithHeaders(headers).WithSenderMiddleware(actorotel.SenderMiddleware())
	}
	return root
}

// InstrumentProps instruments only classified workload receives. Callers must
// use a finite operation vocabulary and apply the option to descendant props.
// Lifecycle/control traffic is excluded before budget allocation. Unselected
// receives still propagate their inbound parent through ordinary actor sends.
func InstrumentProps(ctx context.Context, classify func(any) string) actor.PropsOption {
	return func(props *actor.Props) {
		active, enabled := ctx.Value(telemetryKey{}).(iterationTelemetry)
		if !enabled {
			return
		}
		run := active.run
		receiver := actorotel.ReceiverMiddleware()
		actor.WithSenderMiddleware(actorotel.SenderMiddleware())(props)
		actor.WithReceiverMiddleware(func(next actor.ReceiverFunc) actor.ReceiverFunc {
			return func(ctx actor.ReceiverContext, envelope *actor.MessageEnvelope) {
				operation := classify(envelope.Message)
				if operation == "iteration" || !validOperation(run.identity.Workload, operation) || !run.takeSample() {
					next(ctx, envelope)
					return
				}
				receiver(func(ctx actor.ReceiverContext, incoming *actor.MessageEnvelope) {
					// The middleware always installed its active span before here.
					span := actorotel.GetActiveSpan(ctx.(actor.Context))
					span.SetName("actor.receive")
					span.SetAttributes(attribute.String("benchmark.operation", operation))
					next(ctx, incoming)
					run.completeReceive(span, operation, time.Now().UTC())
				})(ctx, envelope)
			}
		})(props)
	}
}

func (r *telemetryRun) completeReceive(span trace.Span, operation string, completedAt time.Time) {
	// Use one completion boundary for the span and its correlated log. SDK
	// default end times can combine a wall-clock start with monotonic elapsed
	// time, which need not enclose a separately sampled wall-clock log on Windows.
	// The middleware's deferred End is idempotent after this explicit end.
	completedAt = completedAt.UTC()
	span.End(trace.WithTimestamp(completedAt))
	sc := span.SpanContext()
	r.mu.Lock()
	r.signals.Logs = append(r.signals.Logs, LogRecord{Identity: r.identity, TraceID: sc.TraceID().String(), SpanID: sc.SpanID().String(), Operation: operation, Event: "actor.receive.completed", Timestamp: completedAt})
	r.mu.Unlock()
}

// Only instrumented benchmark runs own these global SDK hooks. All actor work
// joins before restoration. Library/default/baseline entry points never set them.
var telemetryOwner sync.Mutex

type telemetryRun struct {
	mu                sync.Mutex
	identity          SignalIdentity
	options           TelemetryOptions
	provider          *sdktrace.TracerProvider
	previous          trace.TracerProvider
	propagator        propagation.TextMapPropagator
	signals           Signals
	eligible, sampled int64
	captureErr        error
}

func telemetryConfigurationID(c Config, limit int, export bool) string {
	config, _ := json.Marshal(struct {
		Config Config `json:"parameters"`
		Policy string `json:"sampling_policy"`
		Limit  int    `json:"sample_limit"`
		Export bool   `json:"export_enabled"`
	}{c, samplingPolicy, limit, export})
	hash := sha256.Sum256(config)
	return hex.EncodeToString(hash[:])
}

func startTelemetry(m Manifest, options TelemetryOptions) *telemetryRun {
	run := &telemetryRun{identity: SignalIdentity{Service: "protoactor.benchmark." + m.Config.Workload, RunID: m.RunID, Workload: m.Config.Workload, Revision: m.Environment.GitSHA, ConfigID: telemetryConfigurationID(m.Config, options.SampleLimit, options.Endpoint != "")}, options: options,
		previous: otel.GetTracerProvider(), propagator: otel.GetTextMapPropagator(), signals: Signals{Spans: []SpanRecord{}, Logs: []LogRecord{}}}
	run.provider = sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithSyncer(run), sdktrace.WithResource(resource.NewSchemaless(
		attribute.String("service.name", run.identity.Service), attribute.String("benchmark.run_id", m.RunID), attribute.String("benchmark.workload", m.Config.Workload),
		attribute.String("benchmark.revision", m.Environment.GitSHA), attribute.String("benchmark.configuration_id", run.identity.ConfigID))))
	otel.SetTracerProvider(run.provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return run
}

func (r *telemetryRun) restore() {
	otel.SetTracerProvider(r.previous)
	otel.SetTextMapPropagator(r.propagator)
}

func (r *telemetryRun) iteration(ctx context.Context, index int) (context.Context, func()) {
	// An iteration is a trace root even when the caller carries tooling context.
	ctx, span := r.provider.Tracer("protoactor/benchmark").Start(ctx, "benchmark.iteration", trace.WithNewRoot(), trace.WithAttributes(attribute.String("benchmark.operation", "iteration"), attribute.Int("benchmark.iteration", index)))
	return context.WithValue(ctx, telemetryKey{}, iterationTelemetry{run: r, ctx: ctx}), func() { span.End() }
}

func (r *telemetryRun) takeSample() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.eligible++
	if r.sampled >= int64(r.options.SampleLimit) {
		return false
	}
	r.sampled++
	return true
}

// ExportSpans implements the SDK's synchronous local sink. Projection, rather
// than serialization of SDK spans, removes middleware PID/type attributes.
func (r *telemetryRun) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, span := range spans {
		operation := ""
		for _, attr := range span.Attributes() {
			if attr.Key == "benchmark.operation" {
				operation = attr.Value.AsString()
			}
		}
		if !validOperation(r.identity.Workload, operation) || len(r.signals.Spans) >= r.options.SampleLimit+100 {
			r.captureErr = errors.New("unexpected or excess benchmark span")
			return r.captureErr
		}
		r.signals.Spans = append(r.signals.Spans, SpanRecord{Identity: r.identity, TraceID: span.SpanContext().TraceID().String(), SpanID: span.SpanContext().SpanID().String(), ParentID: span.Parent().SpanID().String(), Operation: operation, StartedAt: span.StartTime().UTC(), EndedAt: span.EndTime().UTC()})
	}
	return nil
}

// Shutdown implements sdktrace.SpanExporter. There are no background queues:
// all local exports complete synchronously before provider shutdown returns.
func (*telemetryRun) Shutdown(context.Context) error { return nil }

func (r *telemetryRun) finish(m Manifest, runErr error) (*TelemetrySummary, error) {
	// Cleanup/export is independent of workload cancellation, with one shared
	// five-second bound. Flush precedes shutdown; both failures remain visible.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := errors.Join(r.provider.ForceFlush(ctx), r.provider.Shutdown(ctx), r.captureErr)
	selected, selectionErr := SelectSignals(r.identity, r.signals)
	err = errors.Join(err, selectionErr)
	if int64(len(selected.Logs)) != r.sampled || runErr == nil && r.sampled == 0 {
		err = errors.Join(err, errors.New("incomplete actor telemetry"))
	}
	summary := &TelemetrySummary{SchemaVersion: "protoactor.benchmark-telemetry.v1", Identity: r.identity, StartedAt: m.StartedAt, EndedAt: m.EndedAt,
		Policy: samplingPolicy, Limit: r.options.SampleLimit, Eligible: r.eligible, Sampled: r.sampled, Dropped: r.eligible - r.sampled, ExportStatus: "disabled", Signals: selected}
	summary.WorkloadStatus = "success"
	if runErr != nil {
		summary.WorkloadStatus = "failed"
	}
	if err != nil {
		summary.ExportStatus = "failed"
	} else if r.options.Endpoint != "" {
		summary.ExportStatus = "pending"
		err = postTelemetry(ctx, r.options.Endpoint, summary)
		if err == nil {
			summary.ExportStatus = "success"
			summary.ExportedSpans, summary.ExportedLogs = len(selected.Spans), len(selected.Logs)
		} else {
			summary.ExportStatus = "failed"
		}
	}
	if summary.ExportStatus == "failed" {
		summary.ExportDrops = len(selected.Spans) + len(selected.Logs)
	}
	return summary, errors.Join(runErr, err)
}

func postTelemetry(ctx context.Context, endpoint string, summary *TelemetrySummary) error {
	body, err := json.Marshal(summary)
	if err != nil || len(body) > 1024*1024 {
		return errors.New("telemetry serialization failed or exceeded 1 MiB")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("telemetry request creation failed")
	}
	req.Header.Set("Content-Type", "application/json")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		// Do not retain URL, network error details, response bodies or secrets.
		return errors.New("telemetry export failed")
	}
	closeErr := response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 || closeErr != nil {
		return errors.New("telemetry sink did not acknowledge export")
	}
	return nil
}
