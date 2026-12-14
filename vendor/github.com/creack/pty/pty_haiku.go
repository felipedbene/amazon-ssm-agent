//go:build haiku
// +build haiku

package pty

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// Haiku's pty driver (src/add-ons/kernel/drivers/pty) hands out a free pty
// (controller) side on open("/dev/ptmx"); the matching tty side is
// /dev/tt/<letter><hex digit>.
// These are libroot's grantpt() and ptsname_r() requests
// (headers/private/drivers/tty.h), done here directly because there is no cgo.
const (
	haikuTCGETA          = 0x8000
	ioctlGetTTYIndex     = haikuTCGETA + 32 // B_IOCTL_GET_TTY_INDEX, param int32*
	ioctlGrantTTY        = haikuTCGETA + 33 // B_IOCTL_GRANT_TTY, no param
	haikuPtyIndexPerName = 16
)

func open() (pty, tty *os.File, err error) {
	p, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	// In case of error after this point, make sure we close the pty fd.
	defer func() {
		if err != nil {
			_ = p.Close() // Best effort.
		}
	}()

	// grantpt(): chown the tty side to the caller. unlockpt() is a no-op on Haiku.
	if err := ioctlFile(p, ioctlGrantTTY, nil, 0); err != nil {
		return nil, nil, err
	}

	sname, err := ptsname(p)
	if err != nil {
		return nil, nil, err
	}

	t, err := os.OpenFile(sname, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	return p, t, nil
}

// ptsname mirrors libroot's ptsname_r().
func ptsname(f *os.File) (string, error) {
	var index int32
	if err := ioctlFile(f, ioctlGetTTYIndex, unsafe.Pointer(&index),
		unsafe.Sizeof(index)); err != nil {
		return "", err
	}
	if index < 0 {
		return "", syscall.EINVAL
	}
	return fmt.Sprintf("/dev/tt/%c%x", 'p'+rune(index/haikuPtyIndexPerName),
		index%haikuPtyIndexPerName), nil
}
