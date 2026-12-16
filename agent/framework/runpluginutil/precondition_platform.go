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
	"strings"

	"github.com/aws/amazon-ssm-agent/agent/log"
	"github.com/aws/amazon-ssm-agent/agent/platform"
)

// haikuPreconditionPlatformType is the platformType that step preconditions
// see on Haiku (DeBeOS).
const haikuPreconditionPlatformType = "haiku"

// linuxPreconditionPlatformType is the platformType that step preconditions
// see on Haiku for the documents in linuxPreconditionDocumentPrefixes.
const linuxPreconditionPlatformType = "linux"

// linuxPreconditionDocumentPrefixes are the documents whose Linux-gated steps
// run on Haiku (Haiku-Graviton #1260). DeBeOS ships
// /opt/aws/amazon-cloudwatch-agent/bin/amazon-cloudwatch-agent-ctl, which runs
// the Linux step of AmazonCloudWatch-ManageAgent as written. SSM reserves the
// "Amazon" document name prefix (CreateDocument refuses it), so only
// Amazon-owned documents can match.
var linuxPreconditionDocumentPrefixes = []string{"AmazonCloudWatch-"}

// preconditionGOOS is runtime.GOOS. It is a var so tests can exercise the
// Haiku branch on any host.
var preconditionGOOS = runtime.GOOS

// preconditionPlatformType returns the value that a step's
// "StringEquals": ["platformType", X] precondition is compared with, for a
// step of the document documentName ("" when unknown, e.g. a sub-document run
// by aws:runDocument).
//
// On Haiku, platform.PlatformType is "linux": the Haiku port reuses the unix
// code paths, Session Manager's control channel sends it, and SSM's
// PlatformType enum has no Haiku value (ssm/service.go reports Linux). Only
// this check uses "haiku". Steps gated on Linux, Windows or MacOS are therefore
// skipped rather than run, since their scripts (python3, apt/yum, the patch
// baseline) cannot work on Haiku. A run whose steps are all skipped counts as
// Success, so AWS-RunPatchBaseline shows green (skipped) instead of failing
// until there is a Haiku patch path. Steps without preconditions still run.
//
// The exception is the documents in linuxPreconditionDocumentPrefixes: for
// them the value is "linux", so their Linux steps run and their Windows and
// MacOS steps are still skipped.
func preconditionPlatformType(log log.T, documentName string) string {
	if preconditionGOOS == "haiku" {
		if isLinuxPreconditionDocument(documentName) {
			return linuxPreconditionPlatformType
		}
		return haikuPreconditionPlatformType
	}
	return platform.PlatformType(log)
}

// isLinuxPreconditionDocument reports whether documentName, a bare name or a
// document ARN, with or without a ":<version>" suffix, starts with one of
// linuxPreconditionDocumentPrefixes. The match is case-sensitive.
func isLinuxPreconditionDocument(documentName string) bool {
	name := documentName
	if strings.HasPrefix(name, "arn:") {
		i := strings.Index(name, ":document/")
		if i < 0 {
			return false
		}
		name = name[i+len(":document/"):]
	}
	if i := strings.Index(name, ":"); i >= 0 {
		name = name[:i]
	}
	for _, prefix := range linuxPreconditionDocumentPrefixes {
		if strings.HasPrefix(name, prefix) && len(name) > len(prefix) {
			return true
		}
	}
	return false
}
