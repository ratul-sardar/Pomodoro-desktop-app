package timer

import (
	"testing"
	"time"
)

type fakeClock struct{ current time.Time }

func newFakeClock() *fakeClock {
	return &fakeClock{current: time.Date(2026, 1, 1, 9, 0, 0, 0, time.Local)}
}

func (c *fakeClock) Now() time.Time          { return c.current }
func (c *fakeClock) Advance(d time.Duration) { c.current = c.current.Add(d) }

func newTestEngine(t *testing.T, settings Settings) (*Engine, *fakeClock) {
	t.Helper()
	clock := newFakeClock()
	engine := NewWithClock(settings, clock.Now)
	return engine, clock
}

func completeCurrentPhase(t *testing.T, engine *Engine, clock *fakeClock) Completion {
	t.Helper()
	engine.Start()
	clock.Advance(time.Duration(engine.Snapshot().TotalSeconds) * time.Second)
	changed, completion := engine.Tick()
	if !changed || completion == nil {
		t.Fatal("expected the phase to complete")
	}
	return *completion
}

func TestInitialSnapshot(t *testing.T) {
	engine, _ := newTestEngine(t, DefaultSettings())
	snapshot := engine.Snapshot()

	if snapshot.Mode != ModeFocus {
		t.Fatalf("mode = %q, want %q", snapshot.Mode, ModeFocus)
	}
	if snapshot.State != StateIdle {
		t.Fatalf("state = %q, want %q", snapshot.State, StateIdle)
	}
	if snapshot.RemainingSeconds != 25*60 || snapshot.TotalSeconds != 25*60 {
		t.Fatalf("remaining/total = %d/%d, want 1500/1500", snapshot.RemainingSeconds, snapshot.TotalSeconds)
	}
	if snapshot.LongBreakInterval != 4 || snapshot.CycleCount != 0 {
		t.Fatalf("unexpected cycle state: %+v", snapshot)
	}
}

func TestStartPauseResumeAndTick(t *testing.T) {
	engine, clock := newTestEngine(t, DefaultSettings())
	engine.Start()

	if snapshot := engine.Snapshot(); snapshot.State != StateRunning {
		t.Fatalf("state = %q, want running", snapshot.State)
	}

	clock.Advance(100 * time.Millisecond)
	if changed, completion := engine.Tick(); changed || completion != nil {
		t.Fatal("the displayed second should not change after 100ms")
	}

	clock.Advance(900 * time.Millisecond)
	if changed, _ := engine.Tick(); !changed {
		t.Fatal("the displayed second should change after one second")
	}
	if got := engine.Snapshot().RemainingSeconds; got != 1499 {
		t.Fatalf("remaining = %d, want 1499", got)
	}

	engine.Pause()
	clock.Advance(10 * time.Second)
	if got := engine.Snapshot().RemainingSeconds; got != 1499 {
		t.Fatalf("paused remaining = %d, want 1499", got)
	}
	if changed, _ := engine.Tick(); changed {
		t.Fatal("a paused timer must not tick")
	}

	engine.Start()
	clock.Advance(time.Second)
	if changed, _ := engine.Tick(); !changed {
		t.Fatal("resumed timer should tick")
	}
	if got := engine.Snapshot().RemainingSeconds; got != 1498 {
		t.Fatalf("resumed remaining = %d, want 1498", got)
	}
}

func TestFocusCompletionMovesToShortBreak(t *testing.T) {
	engine, clock := newTestEngine(t, DefaultSettings())
	completion := completeCurrentPhase(t, engine, clock)

	if completion.FinishedMode != ModeFocus || completion.NextMode != ModeShortBreak {
		t.Fatalf("completion = %+v, want focus -> short-break", completion)
	}
	if !completion.CompletedFocus || completion.FocusSeconds != 25*60 {
		t.Fatalf("completion = %+v, want a credited focus session", completion)
	}
	if completion.AutoStarted {
		t.Fatal("auto-start is disabled by default")
	}

	snapshot := engine.Snapshot()
	if snapshot.Mode != ModeShortBreak || snapshot.State != StateIdle {
		t.Fatalf("snapshot = %+v, want idle short break", snapshot)
	}
	if snapshot.RemainingSeconds != 5*60 {
		t.Fatalf("remaining = %d, want 300", snapshot.RemainingSeconds)
	}
	if snapshot.CycleCount != 1 {
		t.Fatalf("cycle = %d, want 1", snapshot.CycleCount)
	}
}

func TestLongBreakAfterIntervalAndCycleReset(t *testing.T) {
	settings := DefaultSettings()
	settings.LongBreakInterval = 3
	engine, clock := newTestEngine(t, settings)

	for i := 1; i <= 2; i++ {
		completion := completeCurrentPhase(t, engine, clock)
		if completion.NextMode != ModeShortBreak {
			t.Fatalf("session %d next mode = %q, want short break", i, completion.NextMode)
		}

		breakCompletion := completeCurrentPhase(t, engine, clock)
		if breakCompletion.NextMode != ModeFocus {
			t.Fatalf("break after session %d next mode = %q, want focus", i, breakCompletion.NextMode)
		}
	}

	completion := completeCurrentPhase(t, engine, clock)
	if completion.NextMode != ModeLongBreak {
		t.Fatalf("third session next mode = %q, want long break", completion.NextMode)
	}
	if got := engine.Snapshot().CycleCount; got != 3 {
		t.Fatalf("cycle = %d, want 3 during the long break", got)
	}

	breakCompletion := completeCurrentPhase(t, engine, clock)
	if breakCompletion.FinishedMode != ModeLongBreak || breakCompletion.NextMode != ModeFocus {
		t.Fatalf("break completion = %+v, want long-break -> focus", breakCompletion)
	}
	if breakCompletion.CompletedFocus {
		t.Fatal("a break must not count as a focus session")
	}
	if got := engine.Snapshot().CycleCount; got != 0 {
		t.Fatalf("cycle = %d, want 0 after the long break", got)
	}
}

func TestAutoStartOptions(t *testing.T) {
	settings := DefaultSettings()
	settings.AutoStartBreaks = true
	settings.AutoStartFocus = true
	engine, clock := newTestEngine(t, settings)

	focusDone := completeCurrentPhase(t, engine, clock)
	if !focusDone.AutoStarted {
		t.Fatal("break should auto-start")
	}
	if snapshot := engine.Snapshot(); snapshot.State != StateRunning || snapshot.Mode != ModeShortBreak {
		t.Fatalf("snapshot = %+v, want running short break", snapshot)
	}

	breakDone := completeCurrentPhase(t, engine, clock)
	if !breakDone.AutoStarted {
		t.Fatal("focus should auto-start")
	}
	if snapshot := engine.Snapshot(); snapshot.State != StateRunning || snapshot.Mode != ModeFocus {
		t.Fatalf("snapshot = %+v, want running focus", snapshot)
	}
}

func TestSkipDoesNotCreditFocus(t *testing.T) {
	engine, _ := newTestEngine(t, DefaultSettings())
	engine.Start()
	engine.Skip()

	snapshot := engine.Snapshot()
	if snapshot.Mode != ModeShortBreak || snapshot.State != StateIdle {
		t.Fatalf("snapshot = %+v, want idle short break", snapshot)
	}
	if snapshot.CycleCount != 0 {
		t.Fatalf("cycle = %d, want 0 after skipping focus", snapshot.CycleCount)
	}

	engine.Skip()
	if snapshot := engine.Snapshot(); snapshot.Mode != ModeFocus || snapshot.State != StateIdle {
		t.Fatalf("snapshot = %+v, want idle focus", snapshot)
	}
}

func TestSkipLongBreakClearsCycle(t *testing.T) {
	settings := DefaultSettings()
	settings.LongBreakInterval = 1
	engine, clock := newTestEngine(t, settings)

	completeCurrentPhase(t, engine, clock)
	if snapshot := engine.Snapshot(); snapshot.Mode != ModeLongBreak || snapshot.CycleCount != 1 {
		t.Fatalf("snapshot = %+v, want long break with cycle 1", snapshot)
	}

	engine.Skip()
	if snapshot := engine.Snapshot(); snapshot.Mode != ModeFocus || snapshot.CycleCount != 0 {
		t.Fatalf("snapshot = %+v, want focus with cycle 0", snapshot)
	}
}

func TestResetSessionClearsRound(t *testing.T) {
	settings := DefaultSettings()
	engine, clock := newTestEngine(t, settings)

	completeCurrentPhase(t, engine, clock)
	snapshot := engine.Snapshot()
	if snapshot.Mode != ModeShortBreak || snapshot.CycleCount != 1 {
		t.Fatalf("snapshot = %+v, want short break with cycle 1", snapshot)
	}

	engine.ResetSession()
	snapshot = engine.Snapshot()
	if snapshot.Mode != ModeFocus || snapshot.State != StateIdle {
		t.Fatalf("snapshot = %+v, want idle focus", snapshot)
	}
	if snapshot.CycleCount != 0 {
		t.Fatalf("cycle = %d, want 0", snapshot.CycleCount)
	}
	if snapshot.RemainingSeconds != 25*60 || snapshot.TotalSeconds != 25*60 {
		t.Fatalf("remaining/total = %d/%d, want 1500/1500", snapshot.RemainingSeconds, snapshot.TotalSeconds)
	}
}

func TestSetModeValidationAndReset(t *testing.T) {
	engine, clock := newTestEngine(t, DefaultSettings())
	engine.Start()
	clock.Advance(time.Minute)

	if err := engine.SetMode("nap"); err == nil {
		t.Fatal("expected an error for an unknown mode")
	}
	if err := engine.SetMode(ModeLongBreak); err != nil {
		t.Fatalf("SetMode(long-break): %v", err)
	}

	snapshot := engine.Snapshot()
	if snapshot.Mode != ModeLongBreak || snapshot.State != StateIdle {
		t.Fatalf("snapshot = %+v, want idle long break", snapshot)
	}
	if snapshot.RemainingSeconds != 15*60 {
		t.Fatalf("remaining = %d, want 900", snapshot.RemainingSeconds)
	}
}

func TestUpdateSettingsIdleAndRunning(t *testing.T) {
	engine, clock := newTestEngine(t, DefaultSettings())

	updated := DefaultSettings()
	updated.FocusMinutes = 30
	if err := engine.UpdateSettings(updated); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if snapshot := engine.Snapshot(); snapshot.TotalSeconds != 30*60 || snapshot.RemainingSeconds != 30*60 {
		t.Fatalf("snapshot = %+v, want a 30 minute idle timer", snapshot)
	}

	engine.Start()
	clock.Advance(2 * time.Minute)

	updated.FocusMinutes = 45
	if err := engine.UpdateSettings(updated); err != nil {
		t.Fatalf("UpdateSettings while running: %v", err)
	}
	snapshot := engine.Snapshot()
	if snapshot.TotalSeconds != 30*60 {
		t.Fatalf("total = %d, want the active 30 minute session to be unchanged", snapshot.TotalSeconds)
	}
	if snapshot.RemainingSeconds != 28*60 {
		t.Fatalf("remaining = %d, want 1680", snapshot.RemainingSeconds)
	}

	engine.Reset()
	if snapshot := engine.Snapshot(); snapshot.TotalSeconds != 45*60 {
		t.Fatalf("total after reset = %d, want 2700", snapshot.TotalSeconds)
	}
}

func TestUpdateSettingsClampsCycle(t *testing.T) {
	settings := DefaultSettings()
	settings.LongBreakInterval = 4
	engine, clock := newTestEngine(t, settings)

	for i := 0; i < 3; i++ {
		completeCurrentPhase(t, engine, clock)
		completeCurrentPhase(t, engine, clock)
	}
	if got := engine.Snapshot().CycleCount; got != 3 {
		t.Fatalf("cycle = %d, want 3", got)
	}

	settings.LongBreakInterval = 2
	if err := engine.UpdateSettings(settings); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if got := engine.Snapshot().CycleCount; got != 2 {
		t.Fatalf("cycle = %d, want it clamped to 2", got)
	}
}

func TestSettingsValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Settings)
	}{
		{"focus too low", func(s *Settings) { s.FocusMinutes = 0 }},
		{"focus too high", func(s *Settings) { s.FocusMinutes = 181 }},
		{"short break too low", func(s *Settings) { s.ShortBreakMinutes = 0 }},
		{"short break too high", func(s *Settings) { s.ShortBreakMinutes = 61 }},
		{"long break too low", func(s *Settings) { s.LongBreakMinutes = 0 }},
		{"long break too high", func(s *Settings) { s.LongBreakMinutes = 181 }},
		{"interval too low", func(s *Settings) { s.LongBreakInterval = 0 }},
		{"interval too high", func(s *Settings) { s.LongBreakInterval = 13 }},
		{"unknown theme", func(s *Settings) { s.Theme = "sepia" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := DefaultSettings()
			test.change(&settings)
			if err := settings.Validate(); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}

	if err := DefaultSettings().Validate(); err != nil {
		t.Fatalf("default settings should be valid: %v", err)
	}

	legacy := DefaultSettings()
	legacy.Theme = ""
	if err := legacy.Validate(); err != nil {
		t.Fatalf("a settings file without a theme should still be valid: %v", err)
	}
}

func TestEngineFallsBackToDefaultsForInvalidSettings(t *testing.T) {
	engine := NewWithClock(Settings{}, newFakeClock().Now)
	snapshot := engine.Snapshot()
	if snapshot.TotalSeconds != 25*60 {
		t.Fatalf("total = %d, want the default 1500", snapshot.TotalSeconds)
	}
}

func TestRemainingNeverNegative(t *testing.T) {
	engine, clock := newTestEngine(t, DefaultSettings())
	engine.Start()
	clock.Advance(26 * time.Minute)

	changed, completion := engine.Tick()
	if !changed || completion == nil {
		t.Fatal("expected completion after overshooting the deadline")
	}
	if got := engine.Snapshot().RemainingSeconds; got != 5*60 {
		t.Fatalf("remaining = %d, want the new short break duration", got)
	}
}
