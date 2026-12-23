package opentelemetry

import (
	"sync"

	"go.opentelemetry.io/otel/trace"
)

type shutdownSpan struct {
	mu   sync.Mutex
	span trace.Span
}

func (s *shutdownSpan) get() trace.Span {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.span
}

func (s *shutdownSpan) set(span trace.Span) {
	s.end()
	s.mu.Lock()
	s.span = span
	s.mu.Unlock()
}

func (s *shutdownSpan) end() {
	s.mu.Lock()
	span := s.span
	s.span = nil
	s.mu.Unlock()
	if span != nil {
		span.End()
	}
}
