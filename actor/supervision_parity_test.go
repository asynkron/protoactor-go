package actor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type parityStrategy struct {
	name string
	all  bool
	make func(int, time.Duration, ChildDeciderFunc) SupervisorStrategy
}

func parityStrategies() []parityStrategy {
	return []parityStrategy{
		{name: "one-for-one", make: NewOneForOneStrategyWithChildDecider},
		{name: "all-for-one", all: true, make: NewAllForOneStrategyWithChildDecider},
	}
}

type supervisionAction struct {
	directive Directive
	targets   []*PID
	reason    interface{}
	message   interface{}
}

type paritySupervisor struct {
	children []*PID
	actions  []supervisionAction
}

func (s *paritySupervisor) Children() []*PID { return s.children }
func (s *paritySupervisor) EscalateFailure(reason, message interface{}) {
	s.actions = append(s.actions, supervisionAction{directive: EscalateDirective, reason: reason, message: message})
}
func (s *paritySupervisor) RestartChildren(reason interface{}, children ...*PID) {
	s.actions = append(s.actions, supervisionAction{directive: RestartDirective, targets: children, reason: reason})
}
func (s *paritySupervisor) StopChildren(children ...*PID) {
	s.actions = append(s.actions, supervisionAction{directive: StopDirective, targets: children})
}
func (s *paritySupervisor) ResumeChildren(children ...*PID) {
	s.actions = append(s.actions, supervisionAction{directive: ResumeDirective, targets: children})
}

// TestSupervisionChildDeciders proves both PID-sensitive decisions and original
// failure identity at the strategy boundary, including the legacy constructors.
func TestSupervisionChildDeciders(t *testing.T) {
	for _, strategyCase := range parityStrategies() {
		t.Run(strategyCase.name, func(t *testing.T) {
			system := NewActorSystem()
			t.Cleanup(system.Shutdown)
			first, second := NewPID("test", "first"), NewPID("test", "second")
			reason := errors.New("original")
			supervisor := &paritySupervisor{children: []*PID{first, second}}
			var seen []*PID
			strategy := strategyCase.make(10, time.Second, func(child *PID, failure interface{}) Directive {
				require.Same(t, reason, failure)
				seen = append(seen, child)
				if child == first {
					return ResumeDirective
				}
				return RestartDirective
			})
			strategy.HandleFailure(system, supervisor, first, NewRestartStatistics(), reason, "first message")
			strategy.HandleFailure(system, supervisor, second, NewRestartStatistics(), reason, "second message")
			require.Equal(t, []*PID{first, second}, seen)
			require.Len(t, supervisor.actions, 2)
			assert.Equal(t, ResumeDirective, supervisor.actions[0].directive)
			assert.Equal(t, []*PID{first}, supervisor.actions[0].targets)
			assert.Equal(t, RestartDirective, supervisor.actions[1].directive)
			wantTargets := []*PID{second}
			if strategyCase.all {
				wantTargets = supervisor.children
			}
			assert.Equal(t, wantTargets, supervisor.actions[1].targets)
			assert.Same(t, reason, supervisor.actions[1].reason)
		})
	}
	for name, constructor := range map[string]func(int, time.Duration, DeciderFunc) SupervisorStrategy{
		"one-for-one": NewOneForOneStrategy, "all-for-one": NewAllForOneStrategy,
	} {
		t.Run("legacy/"+name, func(t *testing.T) {
			system := NewActorSystem()
			t.Cleanup(system.Shutdown)
			reason := errors.New("legacy reason")
			strategy := constructor(10, time.Second, func(failure interface{}) Directive {
				require.Same(t, reason, failure)
				return ResumeDirective
			})
			supervisor := &paritySupervisor{}
			strategy.HandleFailure(system, supervisor, NewPID("test", "child"), NewRestartStatistics(), reason, nil)
			require.Len(t, supervisor.actions, 1)
			assert.Equal(t, ResumeDirective, supervisor.actions[0].directive)
		})
	}
}

func TestRestartStatisticsWindows(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stats := NewRestartStatistics()
	stats.now = func() time.Time { return now }
	for _, age := range []time.Duration{time.Hour, 10 * time.Second, 10*time.Second - time.Nanosecond, 0} {
		stats.failAt(now.Add(-age))
	}
	assert.Equal(t, 0, stats.NumberOfFailures(0))
	assert.Equal(t, 4, stats.NumberOfFailures(UnlimitedRetryWindow))
	assert.Equal(t, 2, stats.NumberOfFailures(10*time.Second))
	now = now.Add(time.Nanosecond)
	assert.Equal(t, 1, stats.NumberOfFailures(10*time.Second))
	now = now.Add(10 * time.Second)
	assert.Zero(t, stats.NumberOfFailures(10*time.Second))
	assert.Equal(t, 4, stats.NumberOfFailures(UnlimitedRetryWindow))
	stats.Reset()
	assert.Zero(t, stats.FailureCount())
}

func TestSupervisionRetryWindows(t *testing.T) {
	for _, strategyCase := range parityStrategies() {
		for _, test := range []struct {
			name   string
			window time.Duration
			limit  int
			ages   []time.Duration
			want   Directive
		}{
			{name: "zero window", limit: 1, ages: []time.Duration{time.Hour, 0}, want: RestartDirective},
			{name: "unlimited threshold", window: UnlimitedRetryWindow, limit: 1, ages: []time.Duration{time.Hour}, want: StopDirective},
			{name: "positive below threshold", window: 10 * time.Second, limit: 2, ages: []time.Duration{time.Second}, want: RestartDirective},
			{name: "positive threshold", window: 10 * time.Second, limit: 1, ages: []time.Duration{time.Second}, want: StopDirective},
			{name: "exact expiry", window: 10 * time.Second, limit: 1, ages: []time.Duration{10 * time.Second}, want: RestartDirective},
			{name: "past expiry", window: 10 * time.Second, limit: 1, ages: []time.Duration{11 * time.Second}, want: RestartDirective},
			{name: "no retries even in zero window", limit: 0, want: StopDirective},
		} {
			t.Run(strategyCase.name+"/"+test.name, func(t *testing.T) {
				system := NewActorSystem()
				t.Cleanup(system.Shutdown)
				now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				stats := NewRestartStatistics()
				stats.now = func() time.Time { return now }
				for _, age := range test.ages {
					stats.failAt(now.Add(-age))
				}
				child := NewPID("test", "child")
				supervisor := &paritySupervisor{children: []*PID{child}}
				strategy := strategyCase.make(test.limit, test.window, func(*PID, interface{}) Directive { return RestartDirective })
				strategy.HandleFailure(system, supervisor, child, stats, "failure", nil)
				require.Len(t, supervisor.actions, 1)
				assert.Equal(t, test.want, supervisor.actions[0].directive)
				if test.want == StopDirective {
					assert.Zero(t, stats.FailureCount(), "retry exhaustion clears history")
				}
			})
		}
	}
}

func TestDefaultSupervisionRetryThresholdAndExpiry(t *testing.T) {
	system := NewActorSystem()
	t.Cleanup(system.Shutdown)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stats := NewRestartStatistics()
	stats.now = func() time.Time { return now }
	child := NewPID("test", "child")
	supervisor := &paritySupervisor{children: []*PID{child}}
	strategy := DefaultSupervisorStrategy()
	for index := 0; index < 11; index++ {
		strategy.HandleFailure(system, supervisor, child, stats, "failure", nil)
		want := RestartDirective
		if index == 10 {
			want = StopDirective
		}
		assert.Equal(t, want, supervisor.actions[index].directive)
	}
	assert.Zero(t, stats.FailureCount())
	// Reusing statistics after exhaustion starts a fresh budget.
	for index := 0; index < 10; index++ {
		strategy.HandleFailure(system, supervisor, child, stats, "failure", nil)
	}
	now = now.Add(10 * time.Second)
	strategy.HandleFailure(system, supervisor, child, stats, "failure", nil)
	assert.Equal(t, RestartDirective, supervisor.actions[len(supervisor.actions)-1].directive)
	assert.Equal(t, 1, stats.NumberOfFailures(10*time.Second))
}

type supervisionLog struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *supervisionLog) WithAttrs(attributes []slog.Attr) slog.Handler {
	return &supervisionLogAttrs{Handler: h, attributes: attributes}
}
func (h *supervisionLog) WithGroup(name string) slog.Handler {
	return &supervisionLogGroup{Handler: h, name: name}
}

type supervisionLogAttrs struct {
	slog.Handler
	attributes []slog.Attr
}

func (h *supervisionLogAttrs) Handle(ctx context.Context, record slog.Record) error {
	record.AddAttrs(h.attributes...)
	return h.Handler.Handle(ctx, record)
}

type supervisionLogGroup struct {
	slog.Handler
	name string
}

func (h *supervisionLogGroup) Handle(ctx context.Context, record slog.Record) error {
	grouped := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	var attributes []slog.Attr
	record.Attrs(func(attribute slog.Attr) bool { attributes = append(attributes, attribute); return true })
	grouped.AddAttrs(slog.Attr{Key: h.name, Value: slog.GroupValue(attributes...)})
	return h.Handler.Handle(ctx, grouped)
}

func (h *supervisionLog) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}
func (h *supervisionLog) Handle(_ context.Context, record slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, record.Clone())
	return nil
}
func (h *supervisionLog) matching(message string) []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	var records []slog.Record
	for _, record := range h.records {
		if record.Message == message {
			records = append(records, record)
		}
	}
	return records
}

func TestSupervisionDecisionLogsAndEvents(t *testing.T) {
	for _, strategyCase := range parityStrategies() {
		for _, test := range []struct {
			name      string
			directive Directive
			limit     int
			effective Directive
		}{
			{name: "resume", directive: ResumeDirective, limit: 10, effective: ResumeDirective},
			{name: "restart", directive: RestartDirective, limit: 10, effective: RestartDirective},
			{name: "stop", directive: StopDirective, limit: 10, effective: StopDirective},
			{name: "exhausted", directive: RestartDirective, limit: 0, effective: StopDirective},
			{name: "escalate", directive: EscalateDirective, limit: 10, effective: EscalateDirective},
		} {
			t.Run(strategyCase.name+"/"+test.name, func(t *testing.T) {
				logs := &supervisionLog{}
				system := NewActorSystem(WithLoggerFactory(func(*ActorSystem) *slog.Logger { return slog.New(logs) }))
				t.Cleanup(system.Shutdown)
				var events []*SupervisorEvent
				subscription := system.EventStream.Subscribe(func(event interface{}) {
					if failure, ok := event.(*SupervisorEvent); ok {
						events = append(events, failure)
					}
				})
				t.Cleanup(func() { system.EventStream.Unsubscribe(subscription) })
				child, sibling := NewPID("test", "child"), NewPID("test", "sibling")
				supervisor := &paritySupervisor{children: []*PID{child, sibling}}
				reason, message := errors.New("original reason"), &struct{ text string }{"original message"}
				strategy := strategyCase.make(test.limit, time.Second, func(*PID, interface{}) Directive { return test.directive })
				strategy.HandleFailure(system, supervisor, child, NewRestartStatistics(), reason, message)
				require.Len(t, supervisor.actions, 1)
				action := supervisor.actions[0]
				assert.Equal(t, test.effective, action.directive)
				if test.directive == EscalateDirective {
					assert.Same(t, reason, action.reason)
					assert.Same(t, message, action.message)
					assert.Empty(t, events)
					assert.Empty(t, logs.matching("Supervision decision"))
					return
				}
				wantTargets := []*PID{child}
				if strategyCase.all && test.effective != ResumeDirective {
					wantTargets = supervisor.children
				}
				assert.Equal(t, wantTargets, action.targets)
				require.Len(t, events, 1)
				assert.Same(t, child, events[0].Child)
				assert.Same(t, reason, events[0].Reason)
				assert.Equal(t, test.effective, events[0].Directive)
				records := logs.matching("Supervision decision")
				require.Len(t, records, 1)
				assert.Equal(t, slog.LevelInfo, records[0].Level)
				attributes := map[string]interface{}{}
				records[0].Attrs(func(attribute slog.Attr) bool { attributes[attribute.Key] = attribute.Value.Any(); return true })
				assert.Equal(t, test.effective.String(), attributes["action"])
				assert.Same(t, child, attributes["child"])
				assert.Same(t, reason, attributes["reason"])
			})
		}
	}
}
