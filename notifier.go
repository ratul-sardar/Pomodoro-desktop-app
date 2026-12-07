package main

import (
	"context"
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// notifierHub owns the Wails notification service. Desktop notifications are a
// nice-to-have: on Linux the service needs a session D-Bus connection, and a
// failure there must never stop the timer from starting. This wrapper swallows
// startup errors and reports itself as unavailable instead.
type notifierHub struct {
	service *notifications.NotificationService
	ready   atomic.Bool
}

func newNotifierHub() *notifierHub {
	return &notifierHub{service: notifications.New()}
}

// start launches the notification backend, tolerating failure.
func (n *notifierHub) start(ctx context.Context) {
	if err := n.service.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		log.Printf("desktop notifications are unavailable: %v", err)
		return
	}
	n.ready.Store(true)
}

// stop releases D-Bus and timer resources if startup succeeded.
func (n *notifierHub) stop() {
	if !n.ready.Swap(false) {
		return
	}
	if err := n.service.ServiceShutdown(); err != nil {
		log.Printf("shutting down desktop notifications: %v", err)
	}
}

// notify sends a desktop notification when the backend is available.
func (n *notifierHub) notify(options notifications.NotificationOptions) error {
	if n == nil || !n.ready.Load() {
		return nil
	}
	return n.service.SendNotification(options)
}
