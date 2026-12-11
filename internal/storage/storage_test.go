package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/timer"
)

func TestSettingsRoundTrip(t *testing.T) {
	store := New(t.TempDir())
	settings := timer.DefaultSettings()
	settings.FocusMinutes = 50
	settings.LongBreakInterval = 2
	settings.AutoStartBreaks = true

	if err := store.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded != settings {
		t.Fatalf("loaded = %+v, want %+v", loaded, settings)
	}

	info, err := os.Stat(store.SettingsPath())
	if err != nil {
		t.Fatalf("stat settings: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestLoadSettingsDefaultsWhenMissing(t *testing.T) {
	store := New(t.TempDir())
	settings, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if settings != timer.DefaultSettings() {
		t.Fatalf("settings = %+v, want defaults", settings)
	}
}

func TestLoadSettingsCorruptFallsBack(t *testing.T) {
	store := New(t.TempDir())
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.SettingsPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	settings, err := store.LoadSettings()
	if err == nil {
		t.Fatal("expected a decode error")
	}
	if settings != timer.DefaultSettings() {
		t.Fatalf("settings = %+v, want defaults", settings)
	}
}

func TestLoadSettingsRejectsInvalidValues(t *testing.T) {
	store := New(t.TempDir())
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.SettingsPath(), []byte(`{"focusMinutes":0,"shortBreakMinutes":5,"longBreakMinutes":15,"longBreakInterval":4}`), 0o600); err != nil {
		t.Fatal(err)
	}

	settings, err := store.LoadSettings()
	if err == nil {
		t.Fatal("expected a validation error")
	}
	if settings != timer.DefaultSettings() {
		t.Fatalf("settings = %+v, want defaults", settings)
	}
}

func TestLoadSettingsDefaultsThemeForLegacyFile(t *testing.T) {
	store := New(t.TempDir())
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"focusMinutes":25,"shortBreakMinutes":5,"longBreakMinutes":15,"longBreakInterval":4}`)
	if err := os.WriteFile(store.SettingsPath(), legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	settings, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if settings.Theme != timer.ThemeDark {
		t.Fatalf("theme = %q, want %q", settings.Theme, timer.ThemeDark)
	}
}

func TestSaveSettingsRejectsInvalidValues(t *testing.T) {
	store := New(t.TempDir())
	settings := timer.DefaultSettings()
	settings.LongBreakInterval = 0
	if err := store.SaveSettings(settings); err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestHistoryRoundTrip(t *testing.T) {
	store := New(t.TempDir())
	history := NewHistory()
	history.RecordFocus("2026-12-07", 25*60)

	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}
	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	record := loaded.Day("2026-12-07")
	if record.FocusSessions != 1 || record.FocusSeconds != 1500 {
		t.Fatalf("record = %+v, want one 25 minute session", record)
	}
}

func TestLoadHistoryDefaultsWhenMissing(t *testing.T) {
	store := New(t.TempDir())
	history, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if history.TotalCompleted() != 0 {
		t.Fatalf("total = %d, want 0", history.TotalCompleted())
	}
}

func TestLoadHistoryCorruptFallsBack(t *testing.T) {
	store := New(t.TempDir())
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.HistoryPath(), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}

	history, err := store.LoadHistory()
	if err == nil {
		t.Fatal("expected a decode error")
	}
	if history.TotalCompleted() != 0 {
		t.Fatalf("total = %d, want 0", history.TotalCompleted())
	}
}

func TestLast7AndStreak(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	history := NewHistory()
	for i := 0; i < 3; i++ {
		history.RecordFocus(DateKey(now.AddDate(0, 0, -i)), 25*60)
	}

	days := history.Last7(now)
	if len(days) != 7 {
		t.Fatalf("len(days) = %d, want 7", len(days))
	}
	if days[6].Date != "2026-12-07" || days[6].FocusSessions != 1 {
		t.Fatalf("last day = %+v, want today with one session", days[6])
	}
	if days[0].Date != "2026-12-01" {
		t.Fatalf("first day = %q, want 2026-12-01", days[0].Date)
	}
	if got := history.Streak(now); got != 3 {
		t.Fatalf("streak = %d, want 3", got)
	}
}

func TestStreakFallsBackToYesterday(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	history := NewHistory()
	history.RecordFocus(DateKey(now.AddDate(0, 0, -1)), 25*60)
	history.RecordFocus(DateKey(now.AddDate(0, 0, -2)), 25*60)

	if got := history.Streak(now); got != 2 {
		t.Fatalf("streak = %d, want 2", got)
	}
}

func TestStreakStopsAtGap(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	history := NewHistory()
	history.RecordFocus(DateKey(now), 25*60)
	history.RecordFocus(DateKey(now.AddDate(0, 0, -2)), 25*60)

	if got := history.Streak(now); got != 1 {
		t.Fatalf("streak = %d, want 1", got)
	}
}

func TestPrune(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	history := NewHistory()
	history.RecordFocus("2025-01-01", 1500)
	history.RecordFocus("2026-12-07", 1500)

	history.Prune(now.AddDate(-1, 0, 0))
	if got := history.Day("2025-01-01").FocusSessions; got != 0 {
		t.Fatalf("old record survived pruning: %d", got)
	}
	if got := history.Day("2026-12-07").FocusSessions; got != 1 {
		t.Fatalf("recent record was removed: %d", got)
	}
}

func TestHistoryCloneIsIndependent(t *testing.T) {
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)

	clone := history.Clone()
	clone.RecordFocus("2026-12-08", 1500)

	if got := history.Day("2026-12-08").FocusSessions; got != 0 {
		t.Fatalf("original history was mutated: %d", got)
	}
	if got := clone.Day("2026-12-08").FocusSessions; got != 1 {
		t.Fatalf("clone record = %d, want 1", got)
	}
}

func TestDefaultStoreUsesPomodoroDirectory(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	store, err := DefaultStore()
	if err != nil {
		t.Fatalf("DefaultStore: %v", err)
	}
	want := filepath.Join(configHome, "Pomodoro")
	if store.Dir() != want {
		t.Fatalf("dir = %q, want %q", store.Dir(), want)
	}
}

func TestDefaultStoreHonorsEnvOverrides(t *testing.T) {
	configDir := t.TempDir()
	backupDir := t.TempDir()
	t.Setenv("POMODORO_CONFIG_DIR", configDir)
	t.Setenv("POMODORO_BACKUP_DIR", backupDir)

	store, err := DefaultStore()
	if err != nil {
		t.Fatalf("DefaultStore: %v", err)
	}
	if store.Dir() != configDir {
		t.Fatalf("dir = %q, want %q", store.Dir(), configDir)
	}
	if store.BackupDir() != backupDir {
		t.Fatalf("backup dir = %q, want %q", store.BackupDir(), backupDir)
	}
}

func TestDefaultStoreDerivesBackupDirForIsolatedConfig(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("POMODORO_CONFIG_DIR", configDir)
	t.Setenv("POMODORO_BACKUP_DIR", "")

	store, err := DefaultStore()
	if err != nil {
		t.Fatalf("DefaultStore: %v", err)
	}
	want := filepath.Join(configDir, "backups")
	if store.BackupDir() != want {
		t.Fatalf("backup dir = %q, want %q", store.BackupDir(), want)
	}
}

func TestSaveHistoryWritesMirrorAndDailySnapshot(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)

	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	mirror := filepath.Join(backupDir, historyFileName)
	if _, err := os.Stat(mirror); err != nil {
		t.Fatalf("history mirror missing: %v", err)
	}
	snapshot := filepath.Join(backupDir, historySnapshotPrefix+DateKey(time.Now())+historySnapshotSuffix)
	if _, err := os.Stat(snapshot); err != nil {
		t.Fatalf("daily snapshot missing: %v", err)
	}
}

func TestSaveSettingsWritesBackupAndRestoresAfterDeletion(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	settings := timer.DefaultSettings()
	settings.FocusMinutes = 42
	if err := store.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := os.Remove(store.SettingsPath()); err != nil {
		t.Fatalf("remove primary settings: %v", err)
	}
	loaded, err := store.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded != settings {
		t.Fatalf("loaded = %+v, want %+v", loaded, settings)
	}
}

func TestLoadHistoryRestoresFromMirror(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)
	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	if err := os.Remove(store.HistoryPath()); err != nil {
		t.Fatalf("remove primary history: %v", err)
	}
	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if got := loaded.Day("2026-12-07").FocusSessions; got != 1 {
		t.Fatalf("restored sessions = %d, want 1", got)
	}
}

func TestLoadHistoryRestoresFromSnapshotWithoutMirror(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)
	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	if err := os.Remove(store.HistoryPath()); err != nil {
		t.Fatalf("remove primary history: %v", err)
	}
	if err := os.Remove(filepath.Join(backupDir, historyFileName)); err != nil {
		t.Fatalf("remove history mirror: %v", err)
	}

	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if got := loaded.Day("2026-12-07").FocusSessions; got != 1 {
		t.Fatalf("restored sessions = %d, want 1", got)
	}
}

func TestLoadHistoryCorruptPrimaryRestoresFromBackup(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)
	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}
	if err := os.WriteFile(store.HistoryPath(), []byte("not json"), 0o600); err != nil {
		t.Fatalf("corrupt primary history: %v", err)
	}

	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if got := loaded.Day("2026-12-07").FocusSessions; got != 1 {
		t.Fatalf("restored sessions = %d, want 1", got)
	}
}

func TestLoadHistoryWithoutBackupsStillReportsCorruption(t *testing.T) {
	store := New(t.TempDir())
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.HistoryPath(), []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}

	history, err := store.LoadHistory()
	if err == nil {
		t.Fatal("expected a decode error")
	}
	if history.TotalCompleted() != 0 {
		t.Fatalf("total = %d, want 0", history.TotalCompleted())
	}
}

func TestClearHistoryBackupsRemovesMirrorAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	backupDir := t.TempDir()
	store := NewWithBackup(dir, backupDir)
	history := NewHistory()
	history.RecordFocus("2026-12-07", 1500)
	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	if err := store.ClearHistoryBackups(); err != nil {
		t.Fatalf("ClearHistoryBackups: %v", err)
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read backup dir: %v", err)
	}
	for _, entry := range entries {
		t.Fatalf("backup file survived reset: %s", entry.Name())
	}

	// The service saves the cleared history after removing backups; loading it
	// must not resurrect the old records.
	if err := store.SaveHistory(NewHistory()); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}
	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if got := loaded.Day("2026-12-07").FocusSessions; got != 0 {
		t.Fatalf("history bounced back after reset: %d", got)
	}
}

func TestPruneHistorySnapshotsKeepsRecent(t *testing.T) {
	backupDir := t.TempDir()
	store := NewWithBackup(t.TempDir(), backupDir)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)

	old := filepath.Join(backupDir, historySnapshotPrefix+"2026-01-01"+historySnapshotSuffix)
	recent := filepath.Join(backupDir, historySnapshotPrefix+DateKey(now)+historySnapshotSuffix)
	for _, path := range []string{old, recent} {
		if err := os.WriteFile(path, []byte(`{"days":{}}`), 0o600); err != nil {
			t.Fatalf("write snapshot: %v", err)
		}
	}

	store.pruneHistorySnapshots(now)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old snapshot was not pruned: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent snapshot was pruned: %v", err)
	}
}
