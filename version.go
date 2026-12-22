package main

// The app version, set here and only here. The frontend reads it through
// App.Version, and TestWailsJSONVersion fails if wails.json's
// info.productVersion (used for the Windows and macOS file details) differs.
const (
	Version = "0.1.0" // numbers only: Windows needs x.y.z
	Stage   = "alpha" // shown after the number; "" for a full release
)

// VersionLabel is the version as shown to people, e.g. "0.0.1 alpha".
func VersionLabel() string {
	if Stage == "" {
		return Version
	}
	return Version + " " + Stage
}
