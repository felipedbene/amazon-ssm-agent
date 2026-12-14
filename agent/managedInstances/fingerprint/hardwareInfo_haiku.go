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

// Package fingerprint contains functions that helps identify an instance
// hardwareInfo contains a Haiku-specific way of fetching the hardware hash.
//
// M5 note (Go-on-DeBeOS/arm64): the generic *_unix.go gatherer shells out to
// dmidecode / ls / etc. via os/exec. On Haiku arm64 the Go fork's libc-based
// fork+exec path (syscall.forkAndExecInChild -> forkx) crashes (see
// graviton/go-arm64/ssm-agent/README.md, M5 blocker B1), so ANY os/exec call
// faults the process. This Haiku arm computes the fingerprint purely from
// in-process sources (hostname + network interfaces / MACs) with no
// subprocess, which is all isValidHardwareHash() requires. dmidecode is absent
// on Haiku anyway, so the *_unix path would only have produced empty values
// for the processor/memory/bios/system hashes even if exec worked.
package fingerprint

import (
	"fmt"

	"github.com/aws/amazon-ssm-agent/agent/fileutil"
)

const (
	systemDMachineIDPath = "/etc/machine-id"
	upstartMachineIDPath = "/var/lib/dbus/machine-id"
	hardwareID           = "machine-id"
)

// currentHwHash gathers a hardware fingerprint without spawning any
// subprocess. hostnameInfo, primaryIpInfo and macAddrInfo (defined in
// fingerprint.go) use net/os in-process and are exec-free.
var currentHwHash = func() (map[string]string, error) {
	hardwareHash := make(map[string]string)
	hardwareHash[hardwareID], _ = machineID()
	hardwareHash["hostname-info"], _ = hostnameInfo()
	hardwareHash[ipAddressID], _ = primaryIpInfo()
	hardwareHash["macaddr-info"], _ = macAddrInfo()
	return hardwareHash, nil
}

func machineID() (string, error) {
	if fileutil.Exists(systemDMachineIDPath) {
		return fileutil.ReadAllText(systemDMachineIDPath)
	} else if fileutil.Exists(upstartMachineIDPath) {
		return fileutil.ReadAllText(upstartMachineIDPath)
	}
	return "", fmt.Errorf("unable to fetch machine-id")
}
