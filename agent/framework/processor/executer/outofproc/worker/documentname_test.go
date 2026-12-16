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

//go:build freebsd || linux || netbsd || openbsd || haiku
// +build freebsd linux netbsd openbsd haiku

package main

import (
	"runtime"
	"testing"

	"github.com/aws/amazon-ssm-agent/agent/context"
	"github.com/aws/amazon-ssm-agent/agent/contracts"
	"github.com/aws/amazon-ssm-agent/agent/framework/processor/executer/iohandler"
	"github.com/aws/amazon-ssm-agent/agent/framework/runpluginutil"
	contextmocks "github.com/aws/amazon-ssm-agent/agent/mocks/context"
	"github.com/aws/amazon-ssm-agent/agent/task"
	"github.com/stretchr/testify/assert"
)

// realPluginRunner is pluginRunner before any test replaces it.
var realPluginRunner = pluginRunner

type recordingPlugin struct{ ran *bool }

func (p recordingPlugin) Execute(contracts.Configuration, task.CancelFlag, iohandler.IOHandler) {
	*p.ran = true
}

type recordingFactory struct{ plugin runpluginutil.T }

func (f recordingFactory) Create(context.T) (runpluginutil.T, error) { return f.plugin, nil }

// The document worker's pluginRunner must hand the document name to runpluginutil (#1260): on Haiku
// the Linux-gated step of AmazonCloudWatch-ManageAgent runs, the same step
// of any other document is skipped. Off Haiku both run. The Haiku half needs
// the test binary on a DeBeOS box.
func TestPluginRunnerPassesDocumentName(t *testing.T) {
	origRegistry := runpluginutil.SSMPluginRegistry
	t.Cleanup(func() { runpluginutil.SSMPluginRegistry = origRegistry })

	linux := contracts.PreconditionArgument{InitialArgumentValue: "Linux", ResolvedArgumentValue: "Linux"}
	platformType := contracts.PreconditionArgument{InitialArgumentValue: "platformType", ResolvedArgumentValue: "platformType"}
	for doc, wantRun := range map[string]bool{
		"AmazonCloudWatch-ManageAgent":                   true,
		"AWS-RunShellScript":                             runtime.GOOS != "haiku",
		"AmazonCloudWatch-NetworkFlowMonitorManageAgent": runtime.GOOS != "haiku",
	} {
		ran := false
		runpluginutil.SSMPluginRegistry = runpluginutil.PluginRegistry{
			"aws:runShellScript": recordingFactory{recordingPlugin{&ran}},
		}
		docState := contracts.DocumentState{
			DocumentInformation: contracts.DocumentInfo{DocumentName: doc},
			IOConfig:            contracts.IOConfiguration{OrchestrationDirectory: t.TempDir()},
			InstancePluginsInformation: []contracts.PluginState{{
				Name: "aws:runShellScript",
				Id:   "ControlCloudWatchAgentLinux",
				Configuration: contracts.Configuration{
					PluginName:            "aws:runShellScript",
					PluginID:              "ControlCloudWatchAgentLinux",
					IsPreconditionEnabled: true,
					Preconditions:         map[string][]contracts.PreconditionArgument{"StringEquals": {platformType, linux}},
				},
			}},
		}
		resChan := make(chan contracts.PluginResult, 4)
		realPluginRunner(contextmocks.NewMockDefault(), docState, resChan, task.NewChanneledCancelFlag())
		assert.Equal(t, wantRun, ran, doc)
		var results []contracts.PluginResult
		for r := range resChan { // pluginRunner closes resChan
			results = append(results, r)
		}
		if assert.NotEmpty(t, results, doc) && !wantRun {
			assert.Equal(t, contracts.ResultStatusSkipped, results[len(results)-1].Status, doc)
		}
	}
}
