package theme

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

// detect reads AppsUseLightTheme (0 = dark) from the current user's
// personalization settings.
func detect() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return v == 0
}

// watch returns false: Windows is polled.
func watch(ctx context.Context, onChange func(string)) bool { return false }
