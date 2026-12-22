//go:build !linux && !windows && !darwin

package theme

import "context"

func detect() bool { return false }

func watch(ctx context.Context, onChange func(string)) bool { return false }
