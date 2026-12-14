//go:build haiku
// +build haiku

// Haiku file-locking arm for go-billy's osfs. os_posix.go reaches flock(2)
// through golang.org/x/sys/unix, which the agent's vendored x/sys/unix has no
// haiku port for; the Haiku Go port exposes the same call as syscall.Flock
// (a real libroot flock(2) wrapper), so this arm mirrors os_posix.go exactly
// with syscall in place of x/sys/unix. rename/umask are identical to POSIX.
package osfs

import (
	"os"
	"syscall"
)

func (f *file) Lock() error {
	f.m.Lock()
	defer f.m.Unlock()

	return syscall.Flock(int(f.File.Fd()), syscall.LOCK_EX)
}

func (f *file) Unlock() error {
	f.m.Lock()
	defer f.m.Unlock()

	return syscall.Flock(int(f.File.Fd()), syscall.LOCK_UN)
}

func rename(from, to string) error {
	return os.Rename(from, to)
}

// umask sets umask to a new value, and returns a func which allows the
// caller to reset it back to what it was originally.
func umask(new int) func() {
	old := syscall.Umask(new)
	return func() {
		syscall.Umask(old)
	}
}
