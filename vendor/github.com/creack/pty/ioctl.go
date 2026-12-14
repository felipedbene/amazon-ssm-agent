// +build !windows,!solaris,!haiku

package pty

import (
	"os"
	"syscall"
	"unsafe"
)

func ioctl(fd, cmd, ptr uintptr) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, cmd, ptr)
	if e != 0 {
		return e
	}
	return nil
}

// ioctlFile is ioctl on f's descriptor, used by util.go's Setsize and
// GetsizeFull. size is the byte length of *arg; only Haiku's libroot ioctl()
// takes a length (ioctl_haiku.go), so it is unused here.
func ioctlFile(f *os.File, cmd uintptr, arg unsafe.Pointer, size uintptr) error {
	return ioctl(f.Fd(), cmd, uintptr(arg))
}
