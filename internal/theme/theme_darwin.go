package theme

import (
	"context"
	"os/exec"
	"strings"
)

// detect asks macOS for AppleInterfaceStyle, which is "Dark" in dark mode
// and missing in light mode. Not yet tested on a Mac.
func detect() bool {
	out, err := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output()
	return err == nil && strings.EqualFold(strings.TrimSpace(string(out)), "dark")
}

// watch returns false: macOS is polled.
func watch(ctx context.Context, onChange func(string)) bool { return false }
