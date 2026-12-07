//go:build !linux || android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func singleInstanceOptions() *application.SingleInstanceOptions {
	return baseSingleInstanceOptions()
}
