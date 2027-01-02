//go:build !linux

package workspace

import (
	"errors"
	"syscall"
)

func landlockVersion() (int, error) { return 0, syscall.ENOSYS }

func restrict([]string) error { return errors.New("Landlock is of Linux") }
