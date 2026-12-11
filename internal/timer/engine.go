// Package timer contains the authoritative Pomodoro state machine.
//
// The engine deliberately has no dependency on Wails or the UI. It uses an
// injected clock so its behaviour can be tested deterministically.
package timer

import (
	"fmt"
	"math"
	"time"
)

// Mode identifies the current phase of a Pomodoro cycle.
type Mode string

const (
	ModeFocus      Mode = "focus"
	ModeShortBreak Mode = "short-break"
	ModeLongBreak  Mode = "long-break"
)

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool {
	switch m {
	case ModeFocus, ModeShortBreak, ModeLongBreak:
		return true
	default:
		return false
	}
}

// State describes the running state of the timer.
type State string

const (
	StateIdle    State = "idle"
	StateRunning State = "running"
	StatePaused  State = "paused"
)

// Settings holds user-configurable timer behaviour.
type Settings struct {
	FocusMinutes         int    `json:"focusMinutes"`
	ShortBreakMinutes    int    `json:"shortBreakMinutes"`
	LongBreakMinutes     int    `json:"longBreakMinutes"`
	LongBreakInterval    int    `json:"longBreakInterval"`
	AutoStartBreaks      bool   `json:"autoStartBreaks"`
	AutoStartFocus       bool   `json:"autoStartFocus"`
	SoundEnabled         bool   `json:"soundEnabled"`
	NotificationsEnabled bool   `json:"notificationsEnabled"`
	Theme                string `json:"theme"`
}

// Theme values persisted with the settings. An empty theme is accepted for
// backwards compatibility with settings files written before themes existed.
const (
	ThemeDark  = "dark"
	ThemeLight = "light"
)

// DefaultSettings returns the classic Pomodoro defaults.
func DefaultSettings() Settings {
	return Settings{
		FocusMinutes:         25,
		ShortBreakMinutes:    5,
		LongBreakMinutes:     15,
		LongBreakInterval:    4,
		AutoStartBreaks:      false,
		AutoStartFocus:       false,
		SoundEnabled:         true,
		NotificationsEnabled: true,
		Theme:                ThemeDark,
	}
}

// Validate checks that every duration and the long-break interval are sane.
func (s Settings) Validate() error {
	checks := []struct {
		name     string
		value    int
		min, max int
	}{
		{"focus minutes", s.FocusMinutes, 1, 180},
		{"short break minutes", s.ShortBreakMinutes, 1, 60},
		{"long break minutes", s.LongBreakMinutes, 1, 180},
		{"long break interval", s.LongBreakInterval, 1, 12},
	}
	for _, c := range checks {
		if c.value < c.min || c.value > c.max {
			return fmt.Errorf("%s must be between %d and %d", c.name, c.min, c.max)
		}
	}
	if s.Theme != "" && s.Theme != ThemeDark && s.Theme != ThemeLight {
		return fmt.Errorf("theme must be %q or %q", ThemeDark, ThemeLight)
	}
	return nil
}

// Snapshot is the UI-facing state of the timer at one instant.
type Snapshot struct {
	Mode              Mode     `json:"mode"`
	State             State    `json:"state"`
	RemainingSeconds  int      `json:"remainingSeconds"`
	TotalSeconds      int      `json:"totalSeconds"`
	CycleCount        int      `json:"cycleCount"`
	LongBreakInterval int      `json:"longBreakInterval"`
	Settings          Settings `json:"settings"`
}

// Completion describes a phase that reached zero on its own.
type Completion struct {
	FinishedMode   Mode
	NextMode       Mode
	CompletedFocus bool
	AutoStarted    bool
	FocusSeconds   int
}

// Engine is the pure Pomodoro state machine. It is not safe for concurrent
// use; the service wraps it with a mutex.
type Engine struct {
	settings  Settings
	mode      Mode
	state     State
	total     time.Duration
	remaining time.Duration
	deadline  time.Time
	cycle     int
	now       func() time.Time
}

// New creates an engine with the real wall clock.
func New(settings Settings) *Engine {
	return NewWithClock(settings, time.Now)
}

// NewWithClock creates an engine using now as its clock.
func NewWithClock(settings Settings, now func() time.Time) *Engine {
	if err := settings.Validate(); err != nil {
		settings = DefaultSettings()
	}
	e := &Engine{
		settings: settings,
		mode:     ModeFocus,
		state:    StateIdle,
		now:      now,
	}
	e.total = e.durationFor(e.mode)
	e.remaining = e.total
	return e
}

func (e *Engine) durationFor(mode Mode) time.Duration {
	switch mode {
	case ModeShortBreak:
		return time.Duration(e.settings.ShortBreakMinutes) * time.Minute
	case ModeLongBreak:
		return time.Duration(e.settings.LongBreakMinutes) * time.Minute
	default:
		return time.Duration(e.settings.FocusMinutes) * time.Minute
	}
}

// Settings returns a copy of the current settings.
func (e *Engine) Settings() Settings { return e.settings }

// CycleCount returns the number of focus sessions completed since the last
// long break.
func (e *Engine) CycleCount() int { return e.cycle }

// UpdateSettings validates and applies new settings. The active session is
// never shortened or extended; new durations take effect on the next reset or
// phase. An idle timer updates immediately.
func (e *Engine) UpdateSettings(settings Settings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	e.settings = settings
	if settings.LongBreakInterval < e.cycle {
		e.cycle = settings.LongBreakInterval
	}
	if e.state == StateIdle {
		e.total = e.durationFor(e.mode)
		e.remaining = e.total
	}
	return nil
}

// Start begins a new session or resumes a paused one.
func (e *Engine) Start() {
	now := e.now()
	switch e.state {
	case StateRunning:
		return
	case StatePaused:
		if e.remaining <= 0 {
			e.remaining = e.total
		}
		e.state = StateRunning
		e.deadline = now.Add(e.remaining)
	default:
		e.total = e.durationFor(e.mode)
		e.remaining = e.total
		e.state = StateRunning
		e.deadline = now.Add(e.total)
	}
}

// Pause freezes the countdown. Remaining time is preserved.
func (e *Engine) Pause() {
	if e.state != StateRunning {
		return
	}
	now := e.now()
	e.remaining = e.deadline.Sub(now)
	if e.remaining < 0 {
		e.remaining = 0
	}
	e.state = StatePaused
}

// Reset returns the current phase to its full duration.
func (e *Engine) Reset() {
	e.state = StateIdle
	e.total = e.durationFor(e.mode)
	e.remaining = e.total
}

// ResetSession clears round progress and returns to an idle focus session.
// Focus history is untouched; this only restarts the Pomodoro round.
func (e *Engine) ResetSession() {
	e.cycle = 0
	_ = e.SetMode(ModeFocus)
}

// SetMode switches phase and resets the countdown. A long-break cycle is only
// cleared when a long break is actually completed or skipped.
func (e *Engine) SetMode(mode Mode) error {
	if !mode.Valid() {
		return fmt.Errorf("unknown timer mode %q", mode)
	}
	e.mode = mode
	e.state = StateIdle
	e.total = e.durationFor(mode)
	e.remaining = e.total
	return nil
}

// Skip advances to the next phase without crediting a completed focus session.
func (e *Engine) Skip() {
	finished := e.mode
	if finished == ModeLongBreak {
		e.cycle = 0
	}
	next := ModeFocus
	if finished == ModeFocus {
		next = ModeShortBreak
	}
	_ = e.SetMode(next)
}

// Tick advances the clock and reports whether the displayed second changed.
// When a phase reaches zero, completion is returned and the engine has already
// transitioned to the next phase.
func (e *Engine) Tick() (changed bool, completion *Completion) {
	if e.state != StateRunning {
		return false, nil
	}
	now := e.now()
	previous := secondsCeil(e.remaining)
	remaining := e.deadline.Sub(now)
	if remaining <= 0 {
		e.remaining = 0
		c := e.complete(now)
		return true, &c
	}
	e.remaining = remaining
	return secondsCeil(remaining) != previous, nil
}

func (e *Engine) complete(now time.Time) Completion {
	finished := e.mode
	finishedDuration := e.total
	completedFocus := finished == ModeFocus
	autoStarted := false

	if completedFocus {
		e.cycle++
		if e.cycle >= e.settings.LongBreakInterval {
			_ = e.SetMode(ModeLongBreak)
		} else {
			_ = e.SetMode(ModeShortBreak)
		}
	} else {
		if finished == ModeLongBreak {
			e.cycle = 0
		}
		_ = e.SetMode(ModeFocus)
	}

	shouldAutoStart := (completedFocus && e.settings.AutoStartBreaks) ||
		(!completedFocus && e.settings.AutoStartFocus)
	if shouldAutoStart {
		e.state = StateRunning
		e.deadline = now.Add(e.total)
		e.remaining = e.total
		autoStarted = true
	}

	focusSeconds := 0
	if completedFocus {
		focusSeconds = int(math.Round(finishedDuration.Seconds()))
	}
	return Completion{
		FinishedMode:   finished,
		NextMode:       e.mode,
		CompletedFocus: completedFocus,
		AutoStarted:    autoStarted,
		FocusSeconds:   focusSeconds,
	}
}

// Snapshot returns the current UI-facing state.
func (e *Engine) Snapshot() Snapshot {
	remaining := e.remaining
	if e.state == StateRunning {
		remaining = e.deadline.Sub(e.now())
		if remaining < 0 {
			remaining = 0
		}
	}
	return Snapshot{
		Mode:              e.mode,
		State:             e.state,
		RemainingSeconds:  secondsCeil(remaining),
		TotalSeconds:      int(math.Round(e.total.Seconds())),
		CycleCount:        e.cycle,
		LongBreakInterval: e.settings.LongBreakInterval,
		Settings:          e.settings,
	}
}

func secondsCeil(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(math.Ceil(d.Seconds()))
}
