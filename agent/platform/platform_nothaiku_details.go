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

//go:build !haiku
// +build !haiku

package platform

// getHaikuPlatformDetails is a no-op on non-Haiku platforms; getPlatformDetails
// uses its normal os-release / lsb_release path there. See the haiku build of
// this file for why Haiku needs an exec-free path.
func getHaikuPlatformDetails() (name string, version string, ok bool) {
	return "", "", false
}
