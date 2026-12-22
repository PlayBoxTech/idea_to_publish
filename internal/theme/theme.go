// Package theme reports whether the operating system is in light or dark mode.
//
// Each OS has its own file (theme_linux.go, theme_windows.go, theme_darwin.go)
// providing detect() and, where the OS can tell us, watch().
package theme

import (
	"context"
	"time"
)

// The two modes. They match the CSS file names in frontend/public/themes.
const (
	Light = "light"
	Dark  = "dark"
)

// Detect returns Light or Dark for the current OS setting.
// It returns Light when the OS gives no answer.
func Detect() string {
	if detect() {
		return Dark
	}
	return Light
}

// Watch calls onChange with the new mode whenever the OS setting changes,
// until ctx is done. It uses OS notifications where available and otherwise
// checks every few seconds.
func Watch(ctx context.Context, onChange func(mode string)) {
	if watch(ctx, onChange) {
		return
	}
	poll(ctx, onChange, 3*time.Second)
}

func poll(ctx context.Context, onChange func(string), every time.Duration) {
	last := Detect()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if m := Detect(); m != last {
				last = m
				onChange(m)
			}
		}
	}
}
