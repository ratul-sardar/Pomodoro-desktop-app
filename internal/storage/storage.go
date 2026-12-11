// Package storage persists Pomodoro settings and daily focus history as JSON.
package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/timer"
)

const (
	settingsFileName      = "settings.json"
	historyFileName       = "history.json"
	historySnapshotPrefix = "history-"
	historySnapshotSuffix = ".json"
	historySnapshotDays   = 30
)

// Store reads and writes the application's data files.
type Store struct {
	dir       string
	backupDir string
}

// DefaultStore creates a store in the user's config directory. Tests and manual
// verification can point POMODORO_CONFIG_DIR at an isolated directory so they
// never touch real user data.
func DefaultStore() (*Store, error) {
	if dir := os.Getenv("POMODORO_CONFIG_DIR"); dir != "" {
		backupDir := os.Getenv("POMODORO_BACKUP_DIR")
		if backupDir == "" {
			// A custom config directory implies a test run; keep backups inside
			// it so an isolated test can never write real user state.
			backupDir = filepath.Join(dir, "backups")
		}
		return NewWithBackup(dir, backupDir), nil
	}

	base, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return nil, fmt.Errorf("find config directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return NewWithBackup(filepath.Join(base, "Pomodoro"), defaultBackupDir()), nil
}

// defaultBackupDir returns the directory for history/settings mirrors. It is
// deliberately outside the config directory so deleting the config cannot
// erase the backups too.
func defaultBackupDir() string {
	if dir := os.Getenv("POMODORO_BACKUP_DIR"); dir != "" {
		return dir
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "Pomodoro", "backups")
}

// New creates a store rooted at dir without a backup directory.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// NewWithBackup creates a store rooted at dir with backups in backupDir.
func NewWithBackup(dir, backupDir string) *Store {
	return &Store{dir: dir, backupDir: backupDir}
}

// Dir returns the directory holding the application's data files.
func (s *Store) Dir() string { return s.dir }

// BackupDir returns the directory holding backup files, if any.
func (s *Store) BackupDir() string { return s.backupDir }

// SettingsPath returns the settings file path.
func (s *Store) SettingsPath() string { return filepath.Join(s.dir, settingsFileName) }

// HistoryPath returns the history file path.
func (s *Store) HistoryPath() string { return filepath.Join(s.dir, historyFileName) }

func (s *Store) settingsBackupPath() string {
	if s.backupDir == "" {
		return ""
	}
	return filepath.Join(s.backupDir, settingsFileName)
}

func (s *Store) historyBackupPath() string {
	if s.backupDir == "" {
		return ""
	}
	return filepath.Join(s.backupDir, historyFileName)
}

// LoadSettings loads saved settings. A missing file yields defaults; a corrupt
// file yields defaults plus an error so the caller can log it. When a backup
// exists, an unreadable or invalid primary is restored from the backup instead.
func (s *Store) LoadSettings() (timer.Settings, error) {
	settings, err := loadSettingsFile(s.SettingsPath())
	if err == nil {
		return settings, nil
	}

	if backup := s.settingsBackupPath(); backup != "" {
		if restored, backupErr := loadSettingsFile(backup); backupErr == nil {
			log.Printf("settings file %q unusable (%v); restored from %q", s.SettingsPath(), err, backup)
			return restored, nil
		}
	}

	if errors.Is(err, os.ErrNotExist) {
		return timer.DefaultSettings(), nil
	}
	return timer.DefaultSettings(), err
}

func loadSettingsFile(path string) (timer.Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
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

// SaveSettings persists settings atomically and keeps a mirror outside the
// config directory when a backup directory is configured.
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
	if backup := s.settingsBackupPath(); backup != "" {
		if err := writeFileAtomic(backup, data); err != nil {
			// A failed backup must never lose the primary save.
			log.Printf("backing up settings to %q: %v", backup, err)
		}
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
// When the primary file is unusable, the most recent valid backup is restored.
func (s *Store) LoadHistory() (*History, error) {
	history, err := loadHistoryFile(s.HistoryPath())
	if err == nil {
		return history, nil
	}

	for _, backup := range s.historyBackupCandidates() {
		if restored, backupErr := loadHistoryFile(backup); backupErr == nil {
			log.Printf("history file %q unusable (%v); restored from %q", s.HistoryPath(), err, backup)
			return restored, nil
		}
	}

	if errors.Is(err, os.ErrNotExist) {
		return NewHistory(), nil
	}
	return NewHistory(), err
}

func loadHistoryFile(path string) (*History, error) {
	data, err := os.ReadFile(path)
	if err != nil {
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

// SaveHistory persists history atomically, mirrors it outside the config
// directory, and keeps one dated snapshot per day.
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

	if s.backupDir == "" {
		return nil
	}
	// Backup failures are logged but never lose the primary save.
	if err := writeFileAtomic(s.historyBackupPath(), data); err != nil {
		log.Printf("backing up history to %q: %v", s.historyBackupPath(), err)
	}
	snapshot := filepath.Join(s.backupDir, historySnapshotPrefix+DateKey(time.Now())+historySnapshotSuffix)
	if err := writeFileAtomic(snapshot, data); err != nil {
		log.Printf("writing history snapshot %q: %v", snapshot, err)
	}
	s.pruneHistorySnapshots(time.Now())
	return nil
}

// ClearHistoryBackups removes the history mirror and every dated snapshot so a
// deliberately reset history cannot be restored again from backups.
func (s *Store) ClearHistoryBackups() error {
	if s.backupDir == "" {
		return nil
	}

	var firstErr error
	for _, path := range s.historyBackupCandidates() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = fmt.Errorf("remove history backup %q: %w", path, err)
		}
	}
	return firstErr
}

// historyBackupCandidates returns existing backups ordered newest first.
func (s *Store) historyBackupCandidates() []string {
	if s.backupDir == "" {
		return nil
	}

	snapshots, err := s.historySnapshots()
	if err != nil {
		log.Printf("listing history snapshots: %v", err)
	}
	candidates := make([]string, 0, len(snapshots)+1)
	candidates = append(candidates, snapshots...)
	if mirror := s.historyBackupPath(); mirror != "" {
		candidates = append(candidates, mirror)
	}
	return candidates
}

// historySnapshots returns dated history snapshots ordered newest first.
func (s *Store) historySnapshots() ([]string, error) {
	entries, err := os.ReadDir(s.backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, historySnapshotPrefix) || !strings.HasSuffix(name, historySnapshotSuffix) {
			continue
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(name, historySnapshotPrefix), historySnapshotSuffix)); err != nil {
			continue
		}
		names = append(names, name)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))

	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(s.backupDir, name)
	}
	return paths, nil
}

// pruneHistorySnapshots deletes dated snapshots older than the retention window.
func (s *Store) pruneHistorySnapshots(now time.Time) {
	snapshots, err := s.historySnapshots()
	if err != nil {
		log.Printf("listing history snapshots for pruning: %v", err)
		return
	}
	cutoff := DateKey(now.AddDate(0, 0, -historySnapshotDays))
	for _, path := range snapshots {
		name := filepath.Base(path)
		date := strings.TrimSuffix(strings.TrimPrefix(name, historySnapshotPrefix), historySnapshotSuffix)
		if date < cutoff {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				log.Printf("pruning history snapshot %q: %v", path, err)
			}
		}
	}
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
