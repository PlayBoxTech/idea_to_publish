//go:build !windows

package backup

import (
	"os"
	"path/filepath"
	"syscall"
)

// SameVolume reports whether two paths are on the same file system. A path
// that does not exist yet is judged by its nearest existing parent.
func SameVolume(a, b string) bool {
	da, ok1 := device(a)
	db, ok2 := device(b)
	return ok1 && ok2 && da == db
}

func device(p string) (uint64, bool) {
	p, _ = filepath.Abs(p)
	for {
		if fi, err := os.Stat(p); err == nil {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok {
				return uint64(st.Dev), true
			}
			return 0, false
		}
		parent := filepath.Dir(p)
		if parent == p {
			return 0, false
		}
		p = parent
	}
}
