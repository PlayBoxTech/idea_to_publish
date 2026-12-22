//go:build !darwin

package main

// setNativeEditMenu is for macOS's native Edit menu (editmenu_darwin.go);
// Windows and Linux have the app's own (addEditMenu).
func setNativeEditMenu(map[string]bool) {}
