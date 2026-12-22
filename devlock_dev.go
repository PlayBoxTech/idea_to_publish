//go:build dev

package main

// A development build (wails dev) gets its own single-instance lock, so it
// runs beside an installed copy instead of handing over to it and quitting.
func init() { singleInstanceID += "-dev" }
