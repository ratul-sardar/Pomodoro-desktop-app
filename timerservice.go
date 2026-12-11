package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/storage"
	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/timer"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// Snapshot is the complete UI state sent to the frontend on every change.
type Snapshot struct {
	Mode              string         `json:"mode"`
	State             string         `json:"state"`
	RemainingSeconds  int            `json:"remainingSeconds"`
	TotalSeconds      int            `json:"totalSeconds"`
	CycleCount        int            `json:"cycleCount"`
	LongBreakInterval int            `json:"longBreakInterval"`
	TodayCompleted    int            `json:"todayCompleted"`
	TodayFocusMinutes int            `json:"todayFocusMinutes"`
	Settings          timer.Settings `json:"settings"`
	DataDirectory     string         `json:"dataDirectory"`
}

// Stats is the persisted focus history summary.
type Stats struct {
	TodayCompleted    int                  `json:"todayCompleted"`
	TodayFocusMinutes int                  `json:"todayFocusMinutes"`
	CurrentStreak     int                  `json:"currentStreak"`
	TotalCompleted    int                  `json:"totalCompleted"`
	Last7Days         []storage.DaySummary `json:"last7Days"`
}

// CompletionEvent is emitted when a phase reaches zero.
type CompletionEvent struct {
	FinishedMode   string `json:"finishedMode"`
	NextMode       string `json:"nextMode"`
	CompletedFocus bool   `json:"completedFocus"`
	AutoStarted    bool   `json:"autoStarted"`
	FocusSeconds   int    `json:"focusSeconds"`
}

// TimerService owns the timer, settings, and focus history.
type TimerService struct {
	mu       sync.Mutex
	engine   *timer.Engine
	store    *storage.Store
	history  *storage.History
	notifier *notifierHub
	chime    *chimePlayer
	app      *application.App
}

// NewTimerService creates the service. Wails calls ServiceStartup before the
// frontend is able to call any methods.
func NewTimerService(store *storage.Store, notifier *notifierHub) *TimerService {
	return &TimerService{
		engine:   timer.New(timer.DefaultSettings()),
		store:    store,
		history:  storage.NewHistory(),
		notifier: notifier,
		chime:    newChimePlayer(),
	}
}

// ServiceStartup loads persisted state and starts the timer loop.
func (s *TimerService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	s.app = application.Get()

	s.notifier.start(ctx)

	settings, err := s.store.LoadSettings()
	if err != nil {
		log.Printf("loading settings, using defaults: %v", err)
	}
	history, err := s.store.LoadHistory()
	if err != nil {
		log.Printf("loading history, starting empty: %v", err)
	}

	s.mu.Lock()
	s.engine = timer.New(settings)
	s.history = history
	s.mu.Unlock()

	go s.run(ctx)
	return nil
}

// ServiceShutdown persists the latest state.
func (s *TimerService) ServiceShutdown() error {
	s.notifier.stop()

	s.mu.Lock()
	settings := s.engine.Settings()
	history := s.history.Clone()
	s.mu.Unlock()

	history.Prune(time.Now().AddDate(-1, 0, 0))

	var firstErr error
	if err := s.store.SaveSettings(settings); err != nil {
		firstErr = err
	}
	if err := s.store.SaveHistory(history); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (s *TimerService) run(ctx context.Context) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.handleTick()
		}
	}
}

func (s *TimerService) handleTick() {
	s.mu.Lock()
	changed, completion := s.engine.Tick()

	var snapshot Snapshot
	var stats Stats
	var event CompletionEvent
	var history *storage.History
	settings := s.engine.Settings()

	if changed {
		snapshot = s.snapshotLocked()
	}
	if completion != nil {
		s.recordCompletionLocked(*completion)
		snapshot = s.snapshotLocked()
		stats = s.statsLocked()
		event = CompletionEvent{
			FinishedMode:   string(completion.FinishedMode),
			NextMode:       string(completion.NextMode),
			CompletedFocus: completion.CompletedFocus,
			AutoStarted:    completion.AutoStarted,
			FocusSeconds:   completion.FocusSeconds,
		}
		if completion.CompletedFocus {
			history = s.history.Clone()
			history.Prune(time.Now().AddDate(-1, 0, 0))
		}
	}
	s.mu.Unlock()

	if completion == nil {
		if changed {
			s.emitSnapshot(snapshot)
		}
		return
	}

	s.emitSnapshot(snapshot)
	s.emitCompletion(event)
	s.emitStats(stats)
	s.notifyCompletion(*completion, settings)
	if settings.SoundEnabled {
		s.chime.Play(completion.CompletedFocus)
	}

	if history != nil {
		if err := s.store.SaveHistory(history); err != nil {
			log.Printf("saving history: %v", err)
		}
	}
}

func (s *TimerService) recordCompletionLocked(completion timer.Completion) {
	if !completion.CompletedFocus {
		return
	}
	s.history.RecordFocus(storage.DateKey(time.Now()), completion.FocusSeconds)
}

// Start begins the timer or resumes a pause.
func (s *TimerService) Start() Snapshot {
	s.mu.Lock()
	s.engine.Start()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	s.emitSnapshot(snapshot)
	return snapshot
}

// Pause freezes the countdown.
func (s *TimerService) Pause() Snapshot {
	s.mu.Lock()
	s.engine.Pause()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	s.emitSnapshot(snapshot)
	return snapshot
}

// Reset returns the current phase to its full duration.
func (s *TimerService) Reset() Snapshot {
	s.mu.Lock()
	s.engine.Reset()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	s.emitSnapshot(snapshot)
	return snapshot
}

// ResetSession clears round progress and returns to an idle focus session.
func (s *TimerService) ResetSession() Snapshot {
	s.mu.Lock()
	s.engine.ResetSession()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	s.emitSnapshot(snapshot)
	return snapshot
}

// ResetHistory clears focus history and its backups. Settings are untouched.
func (s *TimerService) ResetHistory() (Snapshot, error) {
	s.mu.Lock()
	s.history = storage.NewHistory()
	snapshot := s.snapshotLocked()
	stats := s.statsLocked()
	s.mu.Unlock()

	if err := s.store.ClearHistoryBackups(); err != nil {
		log.Printf("clearing history backups: %v", err)
	}
	var saveErr error
	if err := s.store.SaveHistory(storage.NewHistory()); err != nil {
		saveErr = err
		log.Printf("saving empty history: %v", err)
	}

	s.emitSnapshot(snapshot)
	s.emitStats(stats)
	return snapshot, saveErr
}

// Skip advances to the next phase without crediting the current one.
func (s *TimerService) Skip() Snapshot {
	s.mu.Lock()
	s.engine.Skip()
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	s.emitSnapshot(snapshot)
	return snapshot
}

// SetMode switches to focus, short-break, or long-break.
func (s *TimerService) SetMode(mode string) (Snapshot, error) {
	if !timer.Mode(mode).Valid() {
		return Snapshot{}, fmt.Errorf("unknown timer mode %q", mode)
	}

	s.mu.Lock()
	err := s.engine.SetMode(timer.Mode(mode))
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	if err != nil {
		return Snapshot{}, err
	}
	s.emitSnapshot(snapshot)
	return snapshot, nil
}

// UpdateSettings validates and applies new settings.
func (s *TimerService) UpdateSettings(settings timer.Settings) (Snapshot, error) {
	if err := settings.Validate(); err != nil {
		return Snapshot{}, err
	}

	s.mu.Lock()
	err := s.engine.UpdateSettings(settings)
	snapshot := s.snapshotLocked()
	s.mu.Unlock()

	if err != nil {
		return Snapshot{}, err
	}
	if err := s.store.SaveSettings(settings); err != nil {
		log.Printf("saving settings: %v", err)
	}
	s.emitSnapshot(snapshot)
	return snapshot, nil
}

// GetSnapshot returns the current timer state.
func (s *TimerService) GetSnapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// GetStats returns the focus history summary.
func (s *TimerService) GetStats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statsLocked()
}

// GetSettings returns the current settings.
func (s *TimerService) GetSettings() timer.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine.Settings()
}

// GetDataDirectory returns where settings and history are stored.
func (s *TimerService) GetDataDirectory() string {
	return s.store.Dir()
}

func (s *TimerService) snapshotLocked() Snapshot {
	engineSnapshot := s.engine.Snapshot()
	today := s.history.Day(storage.DateKey(time.Now()))
	return Snapshot{
		Mode:              string(engineSnapshot.Mode),
		State:             string(engineSnapshot.State),
		RemainingSeconds:  engineSnapshot.RemainingSeconds,
		TotalSeconds:      engineSnapshot.TotalSeconds,
		CycleCount:        engineSnapshot.CycleCount,
		LongBreakInterval: engineSnapshot.LongBreakInterval,
		TodayCompleted:    today.FocusSessions,
		TodayFocusMinutes: today.FocusSeconds / 60,
		Settings:          engineSnapshot.Settings,
		DataDirectory:     s.store.Dir(),
	}
}

func (s *TimerService) statsLocked() Stats {
	now := time.Now()
	today := s.history.Day(storage.DateKey(now))
	return Stats{
		TodayCompleted:    today.FocusSessions,
		TodayFocusMinutes: today.FocusSeconds / 60,
		CurrentStreak:     s.history.Streak(now),
		TotalCompleted:    s.history.TotalCompleted(),
		Last7Days:         s.history.Last7(now),
	}
}

func (s *TimerService) notifyCompletion(completion timer.Completion, settings timer.Settings) {
	if s.notifier == nil || !settings.NotificationsEnabled {
		return
	}

	title, body := notificationCopy(completion, settings)
	err := s.notifier.notify(notifications.NotificationOptions{
		ID:                fmt.Sprintf("pomodoro-%d", time.Now().UnixNano()),
		Title:             title,
		Body:              body,
		ThreadID:          "pomodoro",
		InterruptionLevel: notifications.InterruptionLevelActive,
		Sound:             &notifications.NotificationSound{Silent: true},
	})
	if err != nil {
		log.Printf("sending notification: %v", err)
	}
}

func notificationCopy(completion timer.Completion, settings timer.Settings) (string, string) {
	if completion.CompletedFocus {
		breakName, minutes := "short break", settings.ShortBreakMinutes
		if completion.NextMode == timer.ModeLongBreak {
			breakName, minutes = "long break", settings.LongBreakMinutes
		}
		if completion.AutoStarted {
			return "Focus complete", fmt.Sprintf("Nice work. Your %d-minute %s has started.", minutes, breakName)
		}
		return "Focus complete", fmt.Sprintf("Nice work. Time for a %d-minute %s.", minutes, breakName)
	}

	if completion.NextMode == timer.ModeFocus && completion.AutoStarted {
		return "Break complete", "Ready to go. Your next focus session has started."
	}
	return "Break complete", "Ready for another focus session?"
}

func (s *TimerService) emitSnapshot(snapshot Snapshot) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("pomodoro:snapshot", snapshot)
}

func (s *TimerService) emitCompletion(event CompletionEvent) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("pomodoro:complete", event)
}

func (s *TimerService) emitStats(stats Stats) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("pomodoro:stats", stats)
}
