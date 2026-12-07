//go:build linux && !android

package main

import (
	"log"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// singleInstanceOptions enables single-instance launching when a session bus is
// available. Wails uses D-Bus for the lock on Linux and treats a connection
// failure as fatal, so fall back to multi-instance behaviour rather than
// refusing to start on systems without a session bus.
func singleInstanceOptions() *application.SingleInstanceOptions {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Printf("session bus unavailable, single instance disabled: %v", err)
		return nil
	}
	conn.Close()
	return baseSingleInstanceOptions()
}
