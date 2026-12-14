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

package controlchannel

import (
	"encoding/json"
	"testing"

	"github.com/aws/amazon-ssm-agent/agent/session/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// The Haiku port checks step preconditions as platformType "haiku"
// (runpluginutil.preconditionPlatformType), but Session Manager must still be
// told "linux" in OpenControlChannel, on Haiku as on Linux.
func TestOpenSendsLinuxPlatformType(t *testing.T) {
	initializeMocks()
	controlChannel := getControlChannel()

	var sent []byte
	mockWsChannel.On("Open", mock.Anything, mock.Anything).Return(nil)
	mockWsChannel.On("GetChannelToken").Return(token)
	mockWsChannel.On("SendMessage", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(1).([]byte) }).Return(nil)
	mockEventLog.On("SendAuditMessage")

	var ableToOpenMGSConnection uint32
	assert.Nil(t, controlChannel.Open(mockContext, &ableToOpenMGSConnection))

	var input service.OpenControlChannelInput
	assert.Nil(t, json.Unmarshal(sent, &input))
	if assert.NotNil(t, input.PlatformType) {
		assert.Equal(t, "linux", *input.PlatformType)
	}
}
