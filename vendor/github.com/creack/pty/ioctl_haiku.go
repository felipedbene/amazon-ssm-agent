//go:build haiku
// +build haiku

package pty

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

// Haiku has no raw ioctl trap that syscall.Syscall can reach: on Haiku,
// syscall.Syscall dispatches through _kern_generic_syscall, which treats its
// first argument as a subsystem name, so the raw SYS_IOCTL form used by
// ioctl.go cannot work. The package calls libroot's ioctl() itself instead.
//
// libroot's ioctl() is variadic, ioctl(int fd, ulong cmd, ...), and always
// va_args both a void* argument and a size_t length, which it hands to
// _kern_ioctl() (src/system/libroot/posix/unistd/ioctl.c). On arm64 those
// land in x2 and x3, so every call passes all four: whatever sat in x3 would
// otherwise become the length.
//
// ABI: librootIoctl is the dynamic import of libroot's ioctl symbol, and
// sysvicall6 is runtime.syscall_sysvicall6, the dispatcher behind the fork's
// syscall.sysvicall6 that every libroot call in its syscall package goes
// through. The runtime exports it by name with a push //go:linkname, so this
// binds to a deliberately exported entry point rather than tail-jumping into a
// private syscall-package helper; if the runtime ever drops it, the link
// fails. It loads nargs arguments from a1..a6 into x0..x5, calls fn, and
// returns x0 in r1 and libroot's errno in err. errno is read after every call,
// so r1 decides whether the call failed. checkIoctlABI below catches a
// signature change that still links.
// asm_haiku.s is only there so the bodyless declaration below compiles.
//
//go:cgo_import_dynamic pty_libroot_ioctl ioctl "libroot.so"
//go:linkname librootIoctl pty_libroot_ioctl
var librootIoctl uintptr

//go:linkname sysvicall6 runtime.syscall_sysvicall6
func sysvicall6(fn, nargs, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr)

func librootIoctlCall(fd, cmd uintptr, arg unsafe.Pointer, size uintptr) syscall.Errno {
	r1, _, e := sysvicall6(uintptr(unsafe.Pointer(&librootIoctl)), 4,
		fd, cmd, uintptr(arg), size, 0, 0)
	if int32(r1) >= 0 {
		return 0
	}
	if e == 0 {
		return syscall.EINVAL
	}
	return syscall.Errno(e)
}

var (
	abiCheckOnce sync.Once
	abiCheckErr  error
)

// checkIoctlABI makes one ioctl on a descriptor that cannot be open. If the
// linkname above ever stops matching the runtime's dispatcher, the result and
// errno slots are misread and this does not come back as EBADF, so the pty is
// refused with a clear error rather than run with garbage results.
func checkIoctlABI() error {
	abiCheckOnce.Do(func() {
		if e := librootIoctlCall(^uintptr(0), ioctlGetTTYIndex, nil, 0); e != syscall.EBADF {
			abiCheckErr = fmt.Errorf("pty: libroot ioctl ABI check: got %v (%#x), want EBADF", e, uintptr(e))
		}
	})
	return abiCheckErr
}

// ioctl is libroot's ioctl(fd, cmd, arg, size). size is the byte length of
// *arg, or 0 when the request takes no argument.
func ioctl(fd, cmd uintptr, arg unsafe.Pointer, size uintptr) error {
	if err := checkIoctlABI(); err != nil {
		return err
	}
	if e := librootIoctlCall(fd, cmd, arg, size); e != 0 {
		return e
	}
	return nil
}

// ioctlFile is ioctl on f's descriptor. It reaches the descriptor through
// SyscallConn().Control, never f.Fd(): Fd() switches the file to blocking
// mode for good, after which Close() can no longer wake a goroutine blocked
// in Read on the pty side. A session that ends while its shell is idle would
// then leak that goroutine and its thread, or hang teardown. Upstream
// creack/pty moved to SyscallConn for the same reason.
func ioctlFile(f *os.File, cmd uintptr, arg unsafe.Pointer, size uintptr) error {
	sc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var ierr error
	if err := sc.Control(func(fd uintptr) {
		ierr = ioctl(fd, cmd, arg, size)
	}); err != nil {
		return err
	}
	return ierr
}
