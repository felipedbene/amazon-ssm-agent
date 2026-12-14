//go:build haiku
// +build haiku

// Intentionally empty. ioctl_haiku.go declares sysvicall6 without a body
// (its body is runtime.syscall_sysvicall6, bound by //go:linkname), and the
// compiler only accepts a bodyless declaration in a package that has an
// assembly file.
