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
//go:build !linux
// +build !linux

package platform

import (
	"net"
	"runtime"

	"github.com/aws/amazon-ssm-agent/agent/log"
)

func getDefaultRouteIP(log log.T) (string, error) {
	// On Haiku (DeBeOS/arm64) net.Interfaces() is not yet implemented in the Go
	// port and returns an empty list (M5 blocker B3), so originalIP() yields no
	// address and UpdateInstanceInformation is rejected (IPAddress min size 1).
	// Determine the primary egress IP with a connect(2) on a UDP socket
	// (getsockname), which needs no interface enumeration and sends no packets.
	if runtime.GOOS == "haiku" {
		if ip, err := haikuEgressIP(); err == nil && ip != "" {
			return ip, nil
		}
	}
	return originalIP()
}

// haikuEgressIP returns the local IP the kernel would use to reach an external
// address, via a UDP connect + LocalAddr (no packets sent).
func haikuEgressIP() (string, error) {
	conn, err := net.Dial("udp", "169.254.169.254:80")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if ua, ok := conn.LocalAddr().(*net.UDPAddr); ok && ua.IP != nil && !ua.IP.IsUnspecified() {
		return ua.IP.String(), nil
	}
	return "", nil
}
