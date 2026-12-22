package backup

import (
	"path/filepath"
	"strings"
)

// SameVolume reports whether two paths are on the same drive.
func SameVolume(a, b string) bool {
	va, vb := volume(a), volume(b)
	return va != "" && strings.EqualFold(va, vb)
}

func volume(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	return filepath.VolumeName(abs)
}
