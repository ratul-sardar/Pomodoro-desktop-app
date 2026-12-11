package main

import (
	"os"
	"testing"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/storage"
)

func TestResetHistoryClearsHistoryAndBackups(t *testing.T) {
	store := storage.NewWithBackup(t.TempDir(), t.TempDir())
	history := storage.NewHistory()
	history.RecordFocus("2026-12-09", 1500)
	if err := store.SaveHistory(history); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	service := NewTimerService(store, nil)
	service.history = history

	snapshot, err := service.ResetHistory()
	if err != nil {
		t.Fatalf("ResetHistory: %v", err)
	}
	if snapshot.TodayCompleted != 0 || snapshot.TodayFocusMinutes != 0 {
		t.Fatalf("snapshot still reports history: %+v", snapshot)
	}

	loaded, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if got := loaded.TotalCompleted(); got != 0 {
		t.Fatalf("history total after reset = %d, want 0", got)
	}

	// Removing the primary must not resurrect the old history from a backup.
	if err := os.Remove(store.HistoryPath()); err != nil {
		t.Fatalf("remove primary history: %v", err)
	}
	restored, err := store.LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory after removal: %v", err)
	}
	if got := restored.TotalCompleted(); got != 0 {
		t.Fatalf("backup restored %d sessions after reset, want 0", got)
	}
}

func TestResetSessionKeepsHistory(t *testing.T) {
	store := storage.NewWithBackup(t.TempDir(), t.TempDir())
	history := storage.NewHistory()
	history.RecordFocus("2026-12-09", 1500)

	service := NewTimerService(store, nil)
	service.history = history

	snapshot := service.ResetSession()
	if snapshot.CycleCount != 0 || snapshot.Mode != "focus" {
		t.Fatalf("session was not reset: %+v", snapshot)
	}
	if got := service.history.TotalCompleted(); got != 1 {
		t.Fatalf("ResetSession changed history: %d sessions", got)
	}
}
