// Package storage persists Pomodoro settings and daily focus history as JSON.
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/timer"
)

const (
	settingsFileName = "settings.json"
	historyFileName  = "history.json"
)

// Store reads and writes the application's data files.
type Store struct {
	dir string
}

// DefaultStore creates a store in the user's config directory.
func DefaultStore() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return nil, fmt.Errorf("find config directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return New(filepath.Join(base, "Pomodoro")), nil
}

// New creates a store rooted at dir.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Dir returns the directory holding the application's data files.
func (s *Store) Dir() string { return s.dir }

// SettingsPath returns the settings file path.
func (s *Store) SettingsPath() string { return filepath.Join(s.dir, settingsFileName) }

// HistoryPath returns the history file path.
func (s *Store) HistoryPath() string { return filepath.Join(s.dir, historyFileName) }

// LoadSettings loads saved settings. A missing file yields defaults; a corrupt
// file yields defaults plus an error so the caller can log it.
func (s *Store) LoadSettings() (timer.Settings, error) {
	data, err := os.ReadFile(s.SettingsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return timer.DefaultSettings(), nil
		}
		return timer.DefaultSettings(), fmt.Errorf("read settings: %w", err)
	}

	var settings timer.Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return timer.DefaultSettings(), fmt.Errorf("decode settings: %w", err)
	}
	if err := settings.Validate(); err != nil {
		return timer.DefaultSettings(), fmt.Errorf("validate settings: %w", err)
	}
	if settings.Theme == "" {
		// Settings written before themes existed default to the dark UI.
		settings.Theme = timer.ThemeDark
	}
	return settings, nil
}

// SaveSettings persists settings atomically.
func (s *Store) SaveSettings(settings timer.Settings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := writeFileAtomic(s.SettingsPath(), data); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// DayRecord is the persisted history for a single day.
type DayRecord struct {
	FocusSessions int `json:"focusSessions"`
	FocusSeconds  int `json:"focusSeconds"`
}

// History is the persisted collection of daily focus records.
type History struct {
	Days map[string]DayRecord `json:"days"`
}

// NewHistory returns an empty history.
func NewHistory() *History {
	return &History{Days: make(map[string]DayRecord)}
}

// Clone returns a deep copy so it can be marshalled without holding a lock.
func (h *History) Clone() *History {
	copy := NewHistory()
	if h == nil {
		return copy
	}
	for date, record := range h.Days {
		copy.Days[date] = record
	}
	return copy
}

// Day returns the record for date, or a zero record.
func (h *History) Day(date string) DayRecord {
	if h == nil || h.Days == nil {
		return DayRecord{}
	}
	return h.Days[date]
}

// RecordFocus credits one completed focus session.
func (h *History) RecordFocus(date string, seconds int) {
	if h.Days == nil {
		h.Days = make(map[string]DayRecord)
	}
	record := h.Days[date]
	record.FocusSessions++
	if seconds > 0 {
		record.FocusSeconds += seconds
	}
	h.Days[date] = record
}

// DaySummary is the UI-facing summary for one day.
type DaySummary struct {
	Date          string `json:"date"`
	FocusSessions int    `json:"focusSessions"`
	FocusMinutes  int    `json:"focusMinutes"`
}

// Last7 returns the last seven days ending today, oldest first.
func (h *History) Last7(now time.Time) []DaySummary {
	days := make([]DaySummary, 0, 7)
	for offset := 6; offset >= 0; offset-- {
		date := DateKey(now.AddDate(0, 0, -offset))
		record := h.Day(date)
		days = append(days, DaySummary{
			Date:          date,
			FocusSessions: record.FocusSessions,
			FocusMinutes:  record.FocusSeconds / 60,
		})
	}
	return days
} // Streak returns the number of consecutive days with at least one completed
// focus session. The streak may be anchored at yesterday if today has no
// sessions yet.
func (h *History) Streak(now time.Time) int {
	start := now
	if h.Day(DateKey(start)).FocusSessions == 0 {
		start = start.AddDate(0, 0, -1)
	}

	streak := 0
	for offset := 0; offset < 3650; offset++ {
		date := DateKey(start.AddDate(0, 0, -offset))
		if h.Day(date).FocusSessions == 0 {
			break
		}
		streak++
	}
	return streak
}

// TotalCompleted returns the number of focus sessions recorded.
func (h *History) TotalCompleted() int {
	total := 0
	if h == nil {
		return total
	}
	for _, record := range h.Days {
		total += record.FocusSessions
	}
	return total
}

// Prune deletes records older than the supplied date.
func (h *History) Prune(before time.Time) {
	if h == nil || h.Days == nil {
		return
	}
	cutoff := DateKey(before)
	for date := range h.Days {
		if date < cutoff {
			delete(h.Days, date)
		}
	}
}

// DateKey formats a local date as YYYY-MM-DD.
func DateKey(t time.Time) string {
	return t.Format("2006-01-02")
}

// LoadHistory loads saved history. A missing file yields an empty history; a
// corrupt file yields an empty history plus an error so the caller can log it.
func (s *Store) LoadHistory() (*History, error) {
	data, err := os.ReadFile(s.HistoryPath())
	if err != nil {
		if os.IsNotExist(err) {
			return NewHistory(), nil
		}
		return NewHistory(), fmt.Errorf("read history: %w", err)
	}

	var history History
	if err := json.Unmarshal(data, &history); err != nil {
		return NewHistory(), fmt.Errorf("decode history: %w", err)
	}
	if history.Days == nil {
		history.Days = make(map[string]DayRecord)
	}
	return &history, nil
}

// SaveHistory persists history atomically.
func (s *Store) SaveHistory(history *History) error {
	if history == nil {
		history = NewHistory()
	}
	if history.Days == nil {
		history.Days = make(map[string]DayRecord)
	}
	data, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	if err := writeFileAtomic(s.HistoryPath(), data); err != nil {
		return fmt.Errorf("save history: %w", err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".pomodoro-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)

	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
