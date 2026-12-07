package main

import "github.com/wailsapp/wails/v3/pkg/application"

// singleInstanceID identifies this application on the platform's single
// instance channel. It matches the Linux application ID and desktop file name.
const singleInstanceID = "com.ratulsardar.pomodoro"

// baseSingleInstanceOptions focuses the running timer when the user launches
// Pomodoro a second time, instead of starting an independent duplicate timer.
func baseSingleInstanceOptions() *application.SingleInstanceOptions {
	return &application.SingleInstanceOptions{
		UniqueID: singleInstanceID,
		ExitCode: 0,
		OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			focusMainWindow()
		},
	}
}

func focusMainWindow() {
	app := application.Get()
	if app == nil {
		return
	}
	window, ok := app.Window.GetByName("main")
	if !ok {
		return
	}
	window.Restore()
	window.Show()
	window.Focus()
}
