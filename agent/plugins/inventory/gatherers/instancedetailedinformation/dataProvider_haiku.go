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

// The Linux/BSD detailed-instance gatherer parses lscpu(1) for CPU topology and
// reads the kernel version via unix.Uname. Haiku has no lscpu, so the CPU
// topology fields are left empty; the kernel/release string is populated from
// the Haiku Go port's syscall.Uname (a real libroot uname(2) wrapper). This
// gatherer is not on the core control path.
// TODO(go-arm64): populate CPU topology (model/count/cores/sockets) from
// Haiku's get_system_info() once a native source is wired up.
package instancedetailedinformation

import (
	"syscall"

	"github.com/aws/amazon-ssm-agent/agent/context"
	"github.com/aws/amazon-ssm-agent/agent/plugins/inventory/model"
)

// int8ToString converts a NUL-terminated C char array (as Go [N]int8) to a Go
// string, stopping at the first NUL.
func int8ToString(b []int8) string {
	buf := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		buf = append(buf, byte(c))
	}
	return string(buf)
}

func collectPlatformDependentInstanceData(context context.T) (appData []model.InstanceDetailedInformation) {
	log := context.Log()

	var info model.InstanceDetailedInformation

	var uname syscall.Utsname
	if err := syscall.Uname(&uname); err == nil {
		info.KernelVersion = int8ToString(uname.Release[:])
	} else {
		log.Errorf("Failed to gather kernel version: %v", err)
	}

	// CPU topology (model, count, cores, sockets, speed) is not available
	// without lscpu on Haiku; leave those fields empty.
	appData = append(appData, info)
	return
}
