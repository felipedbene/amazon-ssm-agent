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
	assert.Equal(t, "haiku", preconditionPlatformType(logger))

	withPreconditionGOOS(t, "linux")
	assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger))
}

// On a real Haiku build the precondition value is "haiku" while the value
// shared with Session Manager and the rest of the agent stays "linux".
func TestPreconditionPlatformTypeOnThisHost(t *testing.T) {
	logger := logmocks.NewMockLog()
	if runtime.GOOS == "haiku" {
		assert.Equal(t, "haiku", preconditionPlatformType(logger))
		assert.Equal(t, "linux", platform.PlatformType(logger))
	} else {
		assert.Equal(t, platform.PlatformType(logger), preconditionPlatformType(logger))
	}
}

func TestEvaluatePreconditionsPlatformTypeOnHaiku(t *testing.T) {
	withPreconditionGOOS(t, "haiku")
	logger := logmocks.NewMockLog()
	for _, tc := range []struct {
		value   string
		allowed bool
	}{
		{"Linux", false},
		{"linux", false},
		{"Windows", false},
		{"MacOS", false},
		{"haiku", true},
		{"Haiku", true},
	} {
		for _, platformFirst := range []bool{true, false} {
			allowed, unrecognized := evaluatePreconditions(logger, platformTypePrecondition(platformFirst, tc.value))
			assert.Equal(t, tc.allowed, allowed, "platformType == %s (platformFirst=%v)", tc.value, platformFirst)
			if tc.allowed {
				assert.Empty(t, unrecognized, tc.value)
			} else {
				assert.Len(t, unrecognized, 1, tc.value)
			}
		}
	}

	// Steps without preconditions are always allowed.
	allowed, unrecognized := evaluatePreconditions(logger, map[string][]contracts.PreconditionArgument{})
	assert.True(t, allowed)
	assert.Empty(t, unrecognized)
}

// Upstream behaviour is unchanged off Haiku: a Linux-gated step runs on Linux.
func TestEvaluatePreconditionsPlatformTypeOnLinux(t *testing.T) {
	withPreconditionGOOS(t, "linux")
	logger := logmocks.NewMockLog()
	if pt := platform.PlatformType(logger); pt != "linux" {
		t.Skipf("platform.PlatformType is %q on this host", pt)
	}
	allowed, _ := evaluatePreconditions(logger, platformTypePrecondition(true, "Linux"))
	assert.True(t, allowed)
	allowed, _ = evaluatePreconditions(logger, platformTypePrecondition(true, "Windows"))
	assert.False(t, allowed)
}

// A document shaped like EpoxyChronicleInstallationDocument / AWS-RunPatchBaseline
// (platformType-gated steps) plus an ungated step like the PVRE inventory
// document's aws:runShellScript: on Haiku the gated steps are skipped and the
// ungated step still runs.
func TestRunPluginsOnHaikuSkipsPlatformGatedSteps(t *testing.T) {
	withPreconditionGOOS(t, "haiku")

	origIsSupportedPlugin := isSupportedPlugin
	isSupportedPlugin = func(log.T, string) (bool, bool, string) { return true, true, "" }
	t.Cleanup(func() { isSupportedPlugin = origIsSupportedPlugin })
	origDeleteDirectory := deleteDirectoryRef
	deleteDirectoryRef = func(string) error { return nil }
	t.Cleanup(func() { deleteDirectoryRef = origDeleteDirectory })

	steps := []struct {
		name          string
		preconditions map[string][]contracts.PreconditionArgument
		runs          bool
	}{
		{"InstallOnLinux", platformTypePrecondition(true, "Linux"), false},
		{"InstallOnWindows", platformTypePrecondition(true, "Windows"), false},
		{"PatchMacOS", platformTypePrecondition(false, "MacOS"), false},
		{"runShellScript", map[string][]contracts.PreconditionArgument{}, true},
	}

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
	outputs := RunPlugins(ctx, states, contracts.IOConfiguration{OrchestrationDirectory: "test"},
		contracts.MessageGatewayService, registry, ch, cancelFlag)
	close(ch)
	<-done

	for _, s := range steps {
		res := outputs[s.name]
		if !assert.NotNil(t, res, s.name) {
			continue
		}
		if s.runs {
			assert.NotEqual(t, contracts.ResultStatusSkipped, res.Status, s.name)
		} else {
			assert.Equal(t, contracts.ResultStatusSkipped, res.Status, s.name)
			assert.Contains(t, res.Output, "Step execution skipped due to unsatisfied preconditions", s.name)
		}
		plugins[s.name].AssertExpectations(t)
	}
	for _, s := range steps {
		if !s.runs {
			plugins[s.name].AssertNotCalled(t, "Execute", mock.Anything, mock.Anything, mock.Anything)
		}
	}
}
