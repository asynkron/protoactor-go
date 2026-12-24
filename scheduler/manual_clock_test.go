package scheduler

import (
	"slices"
	"testing"
	"time"
)

func TestManualClockTimerLifecycle(t *testing.T) {
	var clock ManualClock
	var calls []time.Time
	timer := clock.AfterFunc(0, func() { calls = append(calls, clock.Now()) })
	if len(calls) != 0 {
		t.Fatal("immediate timer ran without Advance")
	}
	if !timer.Stop() || timer.Stop() {
		t.Fatal("Stop must report active only on the first call")
	}
	if timer.Reset(-time.Second) {
		t.Fatal("Reset reported a stopped timer as active")
	}
	clock.Advance(0)
	if len(calls) != 1 || !calls[0].IsZero() {
		t.Fatalf("immediate callbacks = %v, want [zero time]", calls)
	}
	if timer.Reset(2*time.Second) || !timer.Reset(time.Second) {
		t.Fatal("Reset did not distinguish expired and active timers")
	}
	clock.Advance(time.Second - time.Nanosecond)
	if len(calls) != 1 {
		t.Fatal("reset timer fired early")
	}
	clock.Advance(time.Nanosecond)
	if len(calls) != 2 || !calls[1].Equal(time.Time{}.Add(time.Second)) {
		t.Fatalf("reset callbacks = %v, want a second callback at one second", calls)
	}
	if timer.Stop() {
		t.Fatal("expired timer remained active")
	}
	clock.Advance(time.Hour)
	if len(calls) != 2 {
		t.Fatal("one-shot timer ran again")
	}
}

func TestManualClockDeadlineOrder(t *testing.T) {
	start := time.Unix(100, 0)
	clock := NewManualClock(start)
	var calls []string
	clock.AfterFunc(3*time.Second, func() { calls = append(calls, "late") })
	clock.AfterFunc(time.Second, func() {
		calls = append(calls, "first")
		clock.AfterFunc(0, func() { calls = append(calls, "nested") })
	})
	clock.AfterFunc(time.Second, func() { calls = append(calls, "second") })
	clock.Advance(3 * time.Second)
	if want := []string{"first", "second", "nested", "late"}; !slices.Equal(calls, want) {
		t.Fatalf("callback order = %v, want %v", calls, want)
	}
	if !clock.Now().Equal(start.Add(3 * time.Second)) {
		t.Fatal("Advance did not finish at the requested time")
	}
}

func TestManualClockResetOrder(t *testing.T) {
	var clock ManualClock
	var calls []string
	timer := clock.AfterFunc(time.Second, func() { calls = append(calls, "reset") })
	clock.AfterFunc(time.Second, func() { calls = append(calls, "original") })
	timer.Reset(time.Second)
	clock.Advance(time.Second)
	if want := []string{"original", "reset"}; !slices.Equal(calls, want) {
		t.Fatalf("callback order = %v, want %v", calls, want)
	}
}

func TestManualClockIsolation(t *testing.T) {
	first := NewManualClock(time.Time{})
	second := NewManualClock(time.Time{})
	firstCalls, secondCalls := 0, 0
	first.AfterFunc(time.Second, func() { firstCalls++ })
	second.AfterFunc(time.Second, func() { secondCalls++ })
	first.Advance(time.Hour)
	if firstCalls != 1 || secondCalls != 0 || !second.Now().IsZero() {
		t.Fatal("advancing one clock affected another")
	}
	second.Advance(time.Second)
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatal("independent clock did not deliver")
	}
}

func TestManualClockRejectsBackwardAdvance(t *testing.T) {
	var clock ManualClock
	defer func() {
		if recover() == nil {
			t.Error("negative advance did not panic")
		}
		if !clock.Now().IsZero() {
			t.Error("negative advance changed clock time")
		}
	}()
	clock.Advance(-time.Nanosecond)
}
