package theme

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

// The freedesktop settings portal works on GNOME, KDE and most current
// desktops: color-scheme 1 = prefer dark, 2 = prefer light, 0 = no preference.
const (
	portalName  = "org.freedesktop.portal.Desktop"
	portalPath  = "/org/freedesktop/portal/desktop"
	portalIface = "org.freedesktop.portal.Settings"
	appearance  = "org.freedesktop.appearance"
	colorScheme = "color-scheme"
)

func detect() bool {
	if v, ok := portalScheme(); ok && v != 0 {
		return v == 1
	}
	return gtkThemeIsDark()
}

func portalScheme() (uint32, bool) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return 0, false
	}
	obj := conn.Object(portalName, portalPath)
	var v dbus.Variant
	if err := obj.Call(portalIface+".ReadOne", 0, appearance, colorScheme).Store(&v); err != nil {
		// Older portals only have Read, which wraps the value twice.
		if err := obj.Call(portalIface+".Read", 0, appearance, colorScheme).Store(&v); err != nil {
			return 0, false
		}
	}
	return variantUint(v)
}

func variantUint(v dbus.Variant) (uint32, bool) {
	for {
		switch x := v.Value().(type) {
		case dbus.Variant:
			v = x
		case uint32:
			return x, true
		default:
			return 0, false
		}
	}
}

// gtkThemeIsDark is the fallback when the portal has no preference:
// a GTK theme named like "Adwaita-dark" means dark mode.
func gtkThemeIsDark() bool {
	if t := os.Getenv("GTK_THEME"); t != "" {
		return strings.Contains(strings.ToLower(t), "dark")
	}
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "gtk-theme").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "dark")
}

// watch listens for the portal's SettingChanged signal. It returns false if
// the portal is not available, so the caller falls back to polling.
func watch(ctx context.Context, onChange func(string)) bool {
	if _, ok := portalScheme(); !ok {
		return false
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(portalIface),
		dbus.WithMatchMember("SettingChanged"),
	); err != nil {
		conn.Close()
		return false
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	go func() {
		defer conn.Close()
		last := Detect()
		for {
			select {
			case <-ctx.Done():
				return
			case sig := <-ch:
				if sig == nil || len(sig.Body) < 2 {
					continue
				}
				ns, _ := sig.Body[0].(string)
				key, _ := sig.Body[1].(string)
				if ns != appearance || key != colorScheme {
					continue
				}
				if m := Detect(); m != last {
					last = m
					onChange(m)
				}
			}
		}
	}()
	return true
}
