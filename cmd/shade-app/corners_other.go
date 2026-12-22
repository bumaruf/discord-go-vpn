//go:build app && !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func roundCorners(*application.WebviewWindow) {}
