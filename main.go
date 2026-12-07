package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/ratul-sardar/Pomodoro-desktop-app/internal/storage"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func init() {
	application.RegisterEvent[Snapshot]("pomodoro:snapshot")
	application.RegisterEvent[CompletionEvent]("pomodoro:complete")
	application.RegisterEvent[Stats]("pomodoro:stats")
}

func main() {
	store, err := storage.DefaultStore()
	if err != nil {
		log.Printf("finding the config directory, using a temporary fallback: %v", err)
		store = storage.New(filepath.Join(os.TempDir(), "Pomodoro"))
	}

	notifier := newNotifierHub()
	timerService := NewTimerService(store, notifier)

	app := application.New(application.Options{
		Name:        "Pomodoro",
		Description: "A focused Pomodoro timer",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(timerService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Linux: application.LinuxOptions{
			ApplicationID: singleInstanceID,
		},
		SingleInstance: singleInstanceOptions(),
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Pomodoro",
		Width:            1060,
		Height:           720,
		MinWidth:         760,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(13, 14, 18),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
