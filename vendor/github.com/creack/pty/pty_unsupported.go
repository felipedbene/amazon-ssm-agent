// +build !linux,!darwin,!freebsd,!dragonfly,!openbsd,!solaris,!haiku

package pty

import (
	"os"
)

func open() (pty, tty *os.File, err error) {
	return nil, nil, ErrUnsupported
}
