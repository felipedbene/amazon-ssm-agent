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

package runpluginutil

import (
	"runtime"
	"testing"

	"github.com/aws/amazon-ssm-agent/agent/appconfig"
	"github.com/aws/amazon-ssm-agent/agent/contracts"
	"github.com/aws/amazon-ssm-agent/agent/log"
	contextmocks "github.com/aws/amazon-ssm-agent/agent/mocks/context"
	logmocks "github.com/aws/amazon-ssm-agent/agent/mocks/log"
	"github.com/aws/amazon-ssm-agent/agent/platform"
	"github.com/aws/amazon-ssm-agent/agent/task"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// withPreconditionGOOS runs the test as if the agent ran on goos.
func withPreconditionGOOS(t *testing.T, goos string) {
	orig := preconditionGOOS
	preconditionGOOS = goos
	t.Cleanup(func() { preconditionGOOS = orig })
}

func platformTypePrecondition(platformFirst bool, value string) map[string][]contracts.PreconditionArgument {
	v := contracts.PreconditionArgument{InitialArgumentValue: "platformType", ResolvedArgumentValue: "platformType"}
	c := contracts.PreconditionArgument{InitialArgumentValue: value, ResolvedArgumentValue: value}
	if platformFirst {
		return map[string][]contracts.PreconditionArgument{"StringEquals": {v, c}}
	}
	return map[string][]contracts.PreconditionArgument{"StringEquals": {c, v}}
}

func TestPreconditionPlatformType(t *testing.T) {
	logger := logmocks.NewMockLog()

	withPreconditionGOOS(t, "haiku")
	assert.Equal(t, "haiku", preconditionPlatformType(logger, ""))
	assert.Equal(t, "haiku", preconditionPlatformType(logger, "AWS-RunPatchBaseline"))
	assert.Equal(t, "haiku", preconditionPlatformType(logger, "EpoxyChronicleInstallationDocument"))
	assert.Equal(t, "linux", preconditionPlatformType(logger, "AmazonCloudWatch-ManageAgent"))

	withPreconditionGOOS(t, "linux")
	assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger, ""))
	assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger, "AmazonCloudWatch-ManageAgent"))
}

func TestIsLinuxPreconditionDocument(t *testing.T) {
	for name, want := range map[string]bool{
		"AmazonCloudWatch-ManageAgent":                                                   true,
		"AmazonCloudWatch-ManageAgent:18":                                                true,
		"AmazonCloudWatch-NetworkFlowMonitorManageAgent":                                 false,
		"AmazonCloudWatch-MigrateCloudWatchAgent":                                        false,
		"arn:aws:ssm:us-east-2::document/AmazonCloudWatch-NetworkFlowMonitorManageAgent": false,
		"AmazonCloudWatch-NetworkFlowMonitorManageAgent:4":                               false,
		"AmazonCloudWatch-ManageAgentX":                                                  false,
		"AmazonCloudWatch-ManageAgen":                                                    false,
		"xAmazonCloudWatch-ManageAgent":                                                  false,
		"arn:aws:ssm:us-east-2::document/AmazonCloudWatch-ManageAgent":                   true,
		"arn:aws:ssm:us-east-2::document/AmazonCloudWatch-ManageAgent:$LATEST":           true,
		"":                     false,
		"AmazonCloudWatch-":    false,
		"AmazonCloudWatch-:18": false,
		"arn:aws:ssm:us-east-2::document/AmazonCloudWatch-:$LATEST": false,
		"AmazonCloudWatchAgent":              false,
		"amazoncloudwatch-ManageAgent":       false,
		"AMAZONCLOUDWATCH-MANAGEAGENT":       false,
		"MyAmazonCloudWatch-ManageAgent":     false,
		"AWS-RunPatchBaseline":               false,
		"AWS-RunShellScript":                 false,
		"AWS-ConfigureAWSPackage":            false,
		"EpoxyChronicleInstallationDocument": false,
		"arn:aws:ssm:us-east-2:668984504585:document/EpoxyChronicleInstallationDocument": false,
		"arn:aws:ssm:us-east-2::AmazonCloudWatch-ManageAgent":                            false,
	} {
		assert.Equal(t, want, isLinuxPreconditionDocument(name), name)
	}
}

// On a real Haiku build the precondition value is "haiku" while the value
// shared with Session Manager and the rest of the agent stays "linux".
func TestPreconditionPlatformTypeOnThisHost(t *testing.T) {
	logger := logmocks.NewMockLog()
	if runtime.GOOS == "haiku" {
		assert.Equal(t, "haiku", preconditionPlatformType(logger, ""))
		assert.Equal(t, "linux", preconditionPlatformType(logger, "AmazonCloudWatch-ManageAgent"))
		assert.Equal(t, "linux", platform.PlatformType(logger))
	} else {
		assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger, ""))
		assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger, "AmazonCloudWatch-ManageAgent"))
	}
}

func assertPlatformTypePreconditions(t *testing.T, documentName string, cases map[string]bool) {
	logger := logmocks.NewMockLog()
	for value, want := range cases {
		for _, platformFirst := range []bool{true, false} {
			allowed, unrecognized := evaluatePreconditions(logger, documentName, platformTypePrecondition(platformFirst, value))
			assert.Equal(t, want, allowed, "%s: platformType == %s (platformFirst=%v)", documentName, value, platformFirst)
			if want {
				assert.Empty(t, unrecognized, value)
			} else {
				assert.Len(t, unrecognized, 1, value)
			}
		}
	}
	// Steps without preconditions are always allowed.
	allowed, unrecognized := evaluatePreconditions(logger, documentName, map[string][]contracts.PreconditionArgument{})
	assert.True(t, allowed, documentName)
	assert.Empty(t, unrecognized, documentName)
}

func TestEvaluatePreconditionsPlatformTypeOnHaiku(t *testing.T) {
	withPreconditionGOOS(t, "haiku")
	for _, doc := range []string{"", "AWS-RunPatchBaseline", "EpoxyChronicleInstallationDocument", "AWS-RunShellScript"} {
		assertPlatformTypePreconditions(t, doc, map[string]bool{
			"Linux":   false,
			"linux":   false,
			"Windows": false,
			"MacOS":   false,
			"haiku":   true,
			"Haiku":   true,
		})
	}
}

// AmazonCloudWatch-ManageAgent (#1260): Linux-gated steps run on Haiku, Windows
// and MacOS ones are still skipped.
func TestEvaluatePreconditionsPlatformTypeOnHaikuForCloudWatchDocuments(t *testing.T) {
	withPreconditionGOOS(t, "haiku")
	for _, doc := range []string{"AmazonCloudWatch-ManageAgent", "arn:aws:ssm:us-east-2::document/AmazonCloudWatch-ManageAgent"} {
		assertPlatformTypePreconditions(t, doc, map[string]bool{
			"Linux":   true,
			"linux":   true,
			"Windows": false,
			"MacOS":   false,
			"haiku":   false,
		})
	}
}

// Upstream behaviour is unchanged off Haiku: a Linux-gated step runs on Linux,
// whatever the document.
func TestEvaluatePreconditionsPlatformTypeOnLinux(t *testing.T) {
	withPreconditionGOOS(t, "linux")
	logger := logmocks.NewMockLog()
	if pt := platform.PlatformType(logger); pt != "linux" {
		t.Skipf("platform.PlatformType is %q on this host", pt)
	}
	for _, doc := range []string{"", "AWS-RunPatchBaseline", "AmazonCloudWatch-ManageAgent"} {
		assertPlatformTypePreconditions(t, doc, map[string]bool{
			"Linux":   true,
			"Windows": false,
			"MacOS":   false,
			"haiku":   false,
		})
	}
}

type precondStep struct {
	name          string
	preconditions map[string][]contracts.PreconditionArgument
	runs          bool
}

// runPrecondSteps runs steps through RunPluginsForDocument (documentName), or
// RunPlugins when documentName is "", and
// checks that exactly the steps marked runs are executed and the others are
// Skipped for unsatisfied preconditions.
func runPrecondSteps(t *testing.T, documentName string, steps []precondStep) {
	origIsSupportedPlugin := isSupportedPlugin
	isSupportedPlugin = func(log.T, string) (bool, bool, string) { return true, true, "" }
	t.Cleanup(func() { isSupportedPlugin = origIsSupportedPlugin })
	origDeleteDirectory := deleteDirectoryRef
	deleteDirectoryRef = func(string) error { return nil }
	t.Cleanup(func() { deleteDirectoryRef = origDeleteDirectory })

	config := appconfig.SsmagentConfig{}
	config.Ssm.OrchestrationDirectoryCleanup = appconfig.OrchestrationDirCleanupForSuccessFailedCommand
	ctx := contextmocks.NewMockDefaultWithConfig(config)
	cancelFlag := task.NewChanneledCancelFlag()
	registry := PluginRegistry{}
	plugins := map[string]*PluginMock{}
	states := make([]contracts.PluginState, 0, len(steps))
	for _, s := range steps {
		cfg := contracts.Configuration{
			PluginID:              s.name,
			PluginName:            s.name,
			IsPreconditionEnabled: true,
			Preconditions:         s.preconditions,
			UpstreamServiceName:   contracts.MessageGatewayService,
		}
		p := new(PluginMock)
		if s.runs {
			p.On("Execute", cfg, cancelFlag, mock.Anything).Return()
		}
		plugins[s.name] = p
		factory := new(PluginFactoryMock)
		factory.On("Create", mock.Anything).Return(p, nil)
		registry[s.name] = factory
		states = append(states, contracts.PluginState{Name: s.name, Id: s.name, Configuration: cfg})
	}

	ch := make(chan contracts.PluginResult)
	done := make(chan struct{})
	go func() {
		for range ch {
		}
		close(done)
	}()
	ioConfig := contracts.IOConfiguration{OrchestrationDirectory: t.TempDir()}
	var outputs map[string]*contracts.PluginResult
	if documentName == "" {
		// RunPlugins, as the session worker calls it.
		outputs = RunPlugins(ctx, states, ioConfig, contracts.MessageGatewayService, registry, ch, cancelFlag)
	} else {
		outputs = RunPluginsForDocument(ctx, documentName, states, ioConfig, contracts.MessageGatewayService, registry, ch, cancelFlag)
	}
	close(ch)
	<-done

	for _, s := range steps {
		res := outputs[s.name]
		if !assert.NotNil(t, res, s.name) {
			continue
		}
		if s.runs {
			assert.NotEqual(t, contracts.ResultStatusSkipped, res.Status, "%s: %s", documentName, s.name)
			plugins[s.name].AssertExpectations(t)
		} else {
			assert.Equal(t, contracts.ResultStatusSkipped, res.Status, "%s: %s", documentName, s.name)
			assert.Contains(t, res.Output, "Step execution skipped due to unsatisfied preconditions", s.name)
			plugins[s.name].AssertNotCalled(t, "Execute", mock.Anything, mock.Anything, mock.Anything)
		}
	}
}

// A document shaped like EpoxyChronicleInstallationDocument / AWS-RunPatchBaseline
// (platformType-gated steps) plus an ungated step like the PVRE inventory
// document's aws:runShellScript: on Haiku the gated steps are skipped and the
// ungated step still runs.
func TestRunPluginsOnHaikuSkipsPlatformGatedSteps(t *testing.T) {
	withPreconditionGOOS(t, "haiku")
	steps := []precondStep{
		{"InstallOnLinux", platformTypePrecondition(true, "Linux"), false},
		{"InstallOnWindows", platformTypePrecondition(true, "Windows"), false},
		{"PatchMacOS", platformTypePrecondition(false, "MacOS"), false},
		{"runShellScript", map[string][]contracts.PreconditionArgument{}, true},
	}
	// RunPlugins (no document name) and named documents that are not
	// AmazonCloudWatch-ManageAgent, including the other AmazonCloudWatch-*
	// documents.
	for _, doc := range []string{"", "EpoxyChronicleInstallationDocument", "AWS-RunPatchBaseline", "AmazonCloudWatchAgent",
		"AmazonCloudWatch-NetworkFlowMonitorManageAgent", "AmazonCloudWatch-MigrateCloudWatchAgent"} {
		t.Run(doc, func(t *testing.T) { runPrecondSteps(t, doc, steps) })
	}
}

// AmazonCloudWatch-ManageAgent v18 has ControlCloudWatchAgentWindows,
// ControlCloudWatchAgentLinux and ControlCloudWatchAgentMacOS, each
// platformType-gated (#1260). On Haiku only the Linux step runs.
func TestRunPluginsOnHaikuRunsLinuxStepOfCloudWatchDocuments(t *testing.T) {
	withPreconditionGOOS(t, "haiku")
	steps := []precondStep{
		{"ControlCloudWatchAgentWindows", platformTypePrecondition(true, "Windows"), false},
		{"ControlCloudWatchAgentLinux", platformTypePrecondition(true, "Linux"), true},
		{"ControlCloudWatchAgentMacOS", platformTypePrecondition(true, "MacOS"), false},
	}
	runPrecondSteps(t, "AmazonCloudWatch-ManageAgent", steps)

	// The same steps under any other name stay skipped.
	for i := range steps {
		steps[i].runs = false
	}
	runPrecondSteps(t, "", steps)
	runPrecondSteps(t, "AWS-RunShellScript", steps)
	runPrecondSteps(t, "AmazonCloudWatch-NetworkFlowMonitorManageAgent", steps)
}
