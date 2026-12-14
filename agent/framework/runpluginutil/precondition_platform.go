// Copyright 2026 Amazon.com, Inc. or its affiliates. All Rights Reserved.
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

// Package runpluginutil run plugin utility functions without referencing the actually plugin impl packages
package runpluginutil

import (
	"runtime"

	"github.com/aws/amazon-ssm-agent/agent/log"
	"github.com/aws/amazon-ssm-agent/agent/platform"
)

// haikuPreconditionPlatformType is the platformType that step preconditions
// see on Haiku (DeBeOS).
const haikuPreconditionPlatformType = "haiku"

// preconditionGOOS is runtime.GOOS. It is a var so tests can exercise the
// Haiku branch on any host.
var preconditionGOOS = runtime.GOOS

// preconditionPlatformType returns the value that a step's
// "StringEquals": ["platformType", X] precondition is compared with.
//
// On Haiku, platform.PlatformType is "linux": the Haiku port reuses the unix
// code paths, Session Manager's control channel sends it, and SSM's
// PlatformType enum has no Haiku value (ssm/service.go reports Linux). Only
// this check uses "haiku". Steps gated on Linux, Windows or MacOS are therefore
// skipped rather than run, since their scripts (python3, apt/yum, the patch
// baseline) cannot work on Haiku. A run whose steps are all skipped counts as
// Success, so AWS-RunPatchBaseline shows green (skipped) instead of failing
// until there is a Haiku patch path. Steps without preconditions still run.
func preconditionPlatformType(log log.T) string {
	if preconditionGOOS == "haiku" {
		return haikuPreconditionPlatformType
	}
	return platform.PlatformType(log)
}
