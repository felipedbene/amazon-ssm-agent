// Copyright 2025 Amazon.com, Inc. or its affiliates. All Rights Reserved.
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

package fileutil

import (
	"os"
	"syscall"
)

// GetDiskSpaceInfo returns available, free, and total bytes for the filesystem
// backing the working directory. Haiku's libroot reports filesystem statistics
// through statvfs(3), which the Haiku Go port now wraps as syscall.Statfs /
// syscall.Statfs_t. The block counts (Blocks/Bfree/Bavail) are in units of the
// fundamental block size (statvfs f_frsize / Statfs_t.Frsize), so bytes are
// counts * Frsize.
func GetDiskSpaceInfo() (diskSpaceInfo DiskSpaceInfo, err error) {
	var stat syscall.Statfs_t
	var wd string

	// get a rooted path name
	if wd, err = os.Getwd(); err != nil {
		return
	}

	// get filesystem statistics
	if err = syscall.Statfs(wd, &stat); err != nil {
		return
	}

	// on Haiku, block counts are expressed in units of the fundamental block
	// size (f_frsize), not f_bsize
	unit := uint64(stat.Frsize)

	return DiskSpaceInfo{
		AvailBytes: int64(uint64(stat.Bavail) * unit), // available to unprivileged processes
		FreeBytes:  int64(uint64(stat.Bfree) * unit),  // total free
		TotalBytes: int64(uint64(stat.Blocks) * unit), // total capacity
	}, nil
}
