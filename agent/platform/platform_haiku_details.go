// Copyright 2016 Amazon.com, Inc. or its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License"). You may not
// use this file except in compliance with the License. A copy of the
// License is located at
//
// http://aws.amazon.com/apache2.0/
//
// or in the "license" file accompanying this file. This file is distributed
// on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
// either express or implied. See the License for the specific language governing
// permissions and limitations under the License.

//go:build haiku
// +build haiku

package platform

import "syscall"

// getHaikuPlatformDetails resolves the OS name and version on Haiku without
// spawning a subprocess. The generic unix path shells out to lsb_release /
// uname via os/exec, which is unstable on haiku/arm64 (M5 blocker B1: the Go
// fork's libc fork+exec path faults nondeterministically). uname(2) is a real
// libroot wrapper (wired in M4), so read the release string directly.
func getHaikuPlatformDetails() (name string, version string, ok bool) {
	name = "Haiku"
	version = notAvailableMessage
	var u syscall.Utsname
	if err := syscall.Uname(&u); err == nil {
		if r := haikuInt8ToString(u.Release[:]); r != "" {
			version = r
		}
	}
	return name, version, true
}

// haikuInt8ToString converts a NUL-terminated C char array (Go [N]int8, e.g.
// syscall.Utsname.Release) to a Go string, stopping at the first NUL.
func haikuInt8ToString(b []int8) string {
	buf := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		buf = append(buf, byte(c))
	}
	return string(buf)
}
