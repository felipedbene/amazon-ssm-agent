// Copyright 2026 DeBeOS. Licensed under the Apache License, Version 2.0 (the
// "License"). You may not use this file except in compliance with the License.
// A copy of the License is located at http://aws.amazon.com/apache2.0/

//go:build freebsd || linux || netbsd || openbsd || haiku
// +build freebsd linux netbsd openbsd haiku

package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aws/amazon-ssm-agent/agent/log"
	mockcontext "github.com/aws/amazon-ssm-agent/agent/mocks/context"
	"github.com/aws/amazon-ssm-agent/agent/plugins/inventory/model"
	"github.com/stretchr/testify/assert"
)

// testdata/haiku holds output captured read-only on 2026-12-14 from a DeBeOS
// box (i-0d35e00f00cc03a3d, Haiku hrev59996, arm64): `package list -i` of six
// of its hpkgs, its administrative/activated-packages, and
// `pkgman search --installed-only -D -a` (its table padding trimmed).
const haikuFixtures = "testdata/haiku"

func readFixture(t *testing.T, name string) []byte {
	b, err := os.ReadFile(filepath.Join(haikuFixtures, name))
	assert.NoError(t, err)
	return b
}

func TestParseHpkgInfoFixtures(t *testing.T) {
	cases := map[string]model.ApplicationData{
		"amazon_ssm_agent-3.3.3270.0-4-arm64.hpkg.txt": {
			Name: "amazon_ssm_agent", Publisher: "DeBeOS", Version: "3.3.3270.0", Release: "4", Epoch: "0",
			ApplicationType: "Unspecified", Architecture: "arm64", URL: "https://github.com/aws/amazon-ssm-agent",
			Summary: "AWS Systems Manager Agent (amazon-ssm-agent) for DeBeOS on Graviton",
		},
		"bash-5.3_bootstrap-1-arm64.hpkg.txt": {
			Name: "bash", Publisher: "DeBeOS", Version: "5.3_bootstrap", Release: "1", Epoch: "0",
			ApplicationType: "Unspecified", Architecture: "arm64", URL: "https://www.gnu.org/software/bash/",
			Summary: "The GNU Bourne Again Shell",
		},
		// Multi-line description, nested "flags:" list, no URL.
		"haiku-r1~beta6_hrev59996-1-arm64.hpkg.txt": {
			Name: "haiku", Publisher: "Haiku Project", Version: "r1~beta6_hrev59996", Release: "1", Epoch: "0",
			ApplicationType: "Unspecified", Architecture: "arm64", Summary: "The Haiku base system",
		},
	}
	for name, want := range cases {
		got, ok := parseHpkgInfo(readFixture(t, name))
		assert.True(t, ok, name)
		assert.Equal(t, want, got, name)
	}

	// Every fixture parses and keeps the identity pkgman reports.
	for _, name := range []string{
		"ca_root_certificates-2026_07_16-1-any.hpkg.txt",
		"ladybird-0~git90998c5d-3-arm64.hpkg.txt",
		"openssh_debeos-10.4p1-1-arm64.hpkg.txt",
	} {
		got, ok := parseHpkgInfo(readFixture(t, name))
		assert.True(t, ok, name)
		file := strings.TrimSuffix(name, ".hpkg.txt")
		assert.Equal(t, file, got.Name+"-"+got.Version+"-"+got.Release+"-"+got.Architecture, name)
		assert.NotEmpty(t, got.Publisher, name)
		assert.NotEmpty(t, got.Summary, name)
	}
}

func TestParseHpkgInfoVersionSplitAndFallbacks(t *testing.T) {
	out := "package-attributes:\n\tname: x\n\tpackager: Someone <a@b>\n\tversion: 1.2-3-4\n\tURL: https://one\n\tURL: https://two\n"
	got, ok := parseHpkgInfo([]byte(out))
	assert.True(t, ok)
	assert.Equal(t, "1.2-3", got.Version)
	assert.Equal(t, "4", got.Release)
	assert.Equal(t, "Someone <a@b>", got.Publisher, "packager stands in for a missing vendor")
	assert.Equal(t, "https://one", got.URL, "first URL wins")

	got, ok = parseHpkgInfo([]byte("package-attributes:\n\tname: y\n\tversion: 7\n"))
	assert.True(t, ok)
	assert.Equal(t, "7", got.Version)
	assert.Equal(t, "", got.Release)
}

func TestParseHpkgInfoRejects(t *testing.T) {
	for _, out := range []string{
		"",
		"Error: not a package file\n",
		"package-attributes:\n\tname: onlyname\n",
		"package-attributes:\n\tversion: 1-1\n",
	} {
		_, ok := parseHpkgInfo([]byte(out))
		assert.False(t, ok, out)
	}
}

// The activation file is the installed set: it names exactly what
// `pkgman search --installed-only` lists on the same box.
func TestActivationFileMatchesPkgmanInstalled(t *testing.T) {
	var fromPkgman []string
	for _, line := range strings.Split(string(readFixture(t, "pkgman-search-installed-D.txt")), "\n") {
		f := strings.Fields(line)
		if len(f) == 4 && f[0] == "<system>" {
			fromPkgman = append(fromPkgman, f[1]+"-"+f[2]+"-"+f[3]+".hpkg")
		}
	}
	sort.Strings(fromPkgman)

	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "administrative"), 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, haikuActivationFile), readFixture(t, "activated-packages"), 0644))
	names, err := haikuActivePackages(dir)
	assert.NoError(t, err)
	assert.Len(t, names, 58)
	assert.Equal(t, fromPkgman, names)
}

func TestHaikuActivePackages(t *testing.T) {
	// With an activation file: only its names, junk ignored.
	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "administrative"), 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "inactive-1-1-arm64.hpkg"), nil, 0644))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, haikuActivationFile),
		[]byte("b-1-1-arm64.hpkg\n\n../evil.hpkg\n..\na-1-1-arm64.hpkg\n"), 0644))
	names, err := haikuActivePackages(dir)
	assert.NoError(t, err)
	assert.Equal(t, []string{"a-1-1-arm64.hpkg", "b-1-1-arm64.hpkg"}, names)

	// Without one: every *.hpkg directly in dir.
	dir = t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "administrative"), 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "z-1-1-arm64.hpkg"), nil, 0644))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0644))
	names, err = haikuActivePackages(dir)
	assert.NoError(t, err)
	assert.Equal(t, []string{"z-1-1-arm64.hpkg"}, names)

	_, err = haikuActivePackages(filepath.Join(dir, "missing"))
	assert.Error(t, err)
}

func TestCollectHaikuApplicationData(t *testing.T) {
	dir := t.TempDir()
	ok1 := "bash-5.3_bootstrap-1-arm64.hpkg"
	ok2 := "haiku-r1~beta6_hrev59996-1-arm64.hpkg"
	failing := "broken-1-1-arm64.hpkg"
	garbage := "garbage-1-1-arm64.hpkg"
	mtime := time.Date(2026, 12, 13, 1, 50, 0, 0, time.FixedZone("x", -6*3600))
	for _, n := range []string{ok1, ok2, failing, garbage} {
		p := filepath.Join(dir, n)
		assert.NoError(t, os.WriteFile(p, nil, 0644))
		assert.NoError(t, os.Chtimes(p, mtime, mtime))
	}

	savedDirs, savedExec := haikuPackagesDirs, hpkgInfoExecutor
	defer func() { haikuPackagesDirs, hpkgInfoExecutor = savedDirs, savedExec }()
	fakePackageTool(t)
	haikuPackagesDirs = []string{dir, filepath.Join(dir, "no-such-user-dir")}
	hpkgInfoExecutor = func(ctx context.Context, tool, path string) ([]byte, error) {
		_, hasDeadline := ctx.Deadline()
		assert.True(t, hasDeadline, "every exec is bounded")
		switch filepath.Base(path) {
		case failing:
			return nil, errors.New("exit status 1")
		case garbage:
			return []byte("not package output"), nil
		}
		return os.ReadFile(filepath.Join(haikuFixtures, filepath.Base(path)+".txt"))
	}

	got := collectHaikuApplicationData(mockcontext.NewMockDefault().Log())
	assert.Len(t, got, 2, "failed and unparseable packages are skipped")
	assert.Equal(t, "bash", got[0].Name)
	assert.Equal(t, ok1, got[0].PackageId)
	assert.Equal(t, "2026-12-13T07:50:00Z", got[0].InstalledTime, "hpkg mtime, RFC3339 UTC")
	assert.Equal(t, "haiku", got[1].Name)
	assert.Equal(t, ok2, got[1].PackageId)
}

func TestCollectHaikuApplicationDataNoPackagesDir(t *testing.T) {
	savedDirs := haikuPackagesDirs
	defer func() { haikuPackagesDirs = savedDirs }()
	haikuPackagesDirs = []string{filepath.Join(t.TempDir(), "none")}
	fakePackageTool(t)
	assert.Empty(t, collectHaikuApplicationData(mockcontext.NewMockDefault().Log()))
}

// The real executor runs <haikuBinDir>/package with /boot/system/bin-style
// PATH and is killed at its deadline.
func TestExecuteHpkgInfo(t *testing.T) {
	saved := haikuBinDir
	defer func() { haikuBinDir = saved }()
	haikuBinDir = t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n\"list -i /x/slow.hpkg\") exec sleep 30 ;;\n*) echo \"args=$* path=$PATH\" ;;\nesac\n"
	assert.NoError(t, os.WriteFile(filepath.Join(haikuBinDir, "package"), []byte(script), 0755))

	out, err := executeHpkgInfo(context.Background(), filepath.Join(haikuBinDir, "package"), "/x/fast.hpkg")
	assert.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(out), "args=list -i /x/fast.hpkg path="+haikuBinDir+":/bin:"), string(out))

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = executeHpkgInfo(ctx, filepath.Join(haikuBinDir, "package"), "/x/slow.hpkg")
	assert.Error(t, err)
	assert.Less(t, time.Since(start), 10*time.Second, "the timeout kills the tool")
}

// On Haiku the gatherer uses the hpkg provider and never probes dpkg/rpm/snap.
func TestCollectPlatformDependentApplicationDataHaiku(t *testing.T) {
	dir := t.TempDir()
	name := "bash-5.3_bootstrap-1-arm64.hpkg"
	assert.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0644))

	savedDirs, savedExec, savedPlatform, savedCheck := haikuPackagesDirs, hpkgInfoExecutor, platformInfoProvider, checkCommandExists
	defer func() {
		haikuPackagesDirs, hpkgInfoExecutor, platformInfoProvider, checkCommandExists = savedDirs, savedExec, savedPlatform, savedCheck
	}()
	haikuPackagesDirs = []string{dir}
	fakePackageTool(t)
	hpkgInfoExecutor = func(ctx context.Context, tool, path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(haikuFixtures, filepath.Base(path)+".txt"))
	}
	platformInfoProvider = func(log.T) (string, error) { return "Haiku", nil }
	checkCommandExists = func(cmd string) bool {
		t.Errorf("probed %q on Haiku", cmd)
		return false
	}

	got := collectPlatformDependentApplicationData(mockcontext.NewMockDefault())
	assert.Len(t, got, 1)
	assert.Equal(t, "bash", got[0].Name)
	assert.Equal(t, name, got[0].PackageId)
}

// Live check on a real DeBeOS box (skipped elsewhere): the real `package`
// tool, the real packages directory, every active package mapped.
func TestCollectHaikuApplicationDataLive(t *testing.T) {
	if runtime.GOOS != "haiku" {
		t.Skip("needs Haiku")
	}
	names, err := haikuActivePackages(haikuPackagesDirs[0])
	assert.NoError(t, err)
	got := collectHaikuApplicationData(mockcontext.NewMockDefault().Log())
	assert.Equal(t, len(names), len(got), "every active system package is reported")
	for _, d := range got {
		assert.NotEmpty(t, d.Name)
		assert.NotEmpty(t, d.Version)
		assert.NotEmpty(t, d.Architecture)
		assert.NotEmpty(t, d.Publisher)
		_, err := time.Parse(time.RFC3339, d.InstalledTime)
		assert.NoError(t, err, d.Name)
		t.Logf("%s %s-%s %s %q %s", d.Name, d.Version, d.Release, d.Architecture, d.Publisher, d.PackageId)
	}
}

// fakePackageTool points haikuBinDir at a temp dir holding a `package` file,
// so haikuPackageTool finds one off Haiku. Restored after the test.
func fakePackageTool(t *testing.T) {
	saved := haikuBinDir
	t.Cleanup(func() { haikuBinDir = saved })
	haikuBinDir = t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(haikuBinDir, "package"), []byte("#!/bin/sh\n"), 0755))
}

// Review point 1: the first line of a key wins, so free text printed after a
// field (a multi-line description or copyright) cannot overwrite it.
func TestParseHpkgInfoFirstValueWins(t *testing.T) {
	out := "package-attributes:\n" +
		"\tname: real\n" +
		"\tsummary: Real summary\n" +
		"\tdescription: first line\n" +
		"\tname: fake-from-description\n" +
		"\tsummary: fake summary\n" +
		"\tvendor: Real Vendor\n" +
		"\tarchitecture: arm64\n" +
		"\tversion: 1.0-2\n" +
		"\tcopyright: 2026 someone\n" +
		"\tversion: 9.9-9\n" +
		"\tvendor: fake-from-copyright\n" +
		"\tURL: https://first\n" +
		"\tURL: https://second\n"
	got, ok := parseHpkgInfo([]byte(out))
	assert.True(t, ok)
	assert.Equal(t, "real", got.Name)
	assert.Equal(t, "Real summary", got.Summary)
	assert.Equal(t, "Real Vendor", got.Publisher)
	assert.Equal(t, "1.0", got.Version)
	assert.Equal(t, "2", got.Release)
	assert.Equal(t, "https://first", got.URL)
}

// Review point 2: Summary gets upstream's cleanup (one line, no CR, <= 100 bytes).
func TestCleanupHpkgSummary(t *testing.T) {
	assert.Equal(t, "one", cleanupHpkgSummary("one\ntwo"))
	assert.Equal(t, "ab", cleanupHpkgSummary("a\x0Db"))
	long := strings.Repeat("x", 150)
	assert.Equal(t, strings.Repeat("x", maxSummaryLength), cleanupHpkgSummary(long))
	// Truncation never splits a UTF-8 rune.
	multi := strings.Repeat("x", maxSummaryLength-1) + "é"
	assert.Equal(t, strings.Repeat("x", maxSummaryLength-1), cleanupHpkgSummary(multi))
	got, _ := parseHpkgInfo([]byte("package-attributes:\n\tname: n\n\tsummary: " + long + "\n\tversion: 1-1\n"))
	assert.Len(t, got.Summary, maxSummaryLength)
}

// Review point 3: the agent's own hpkg is tagged as an AWS component, so it
// also reaches AWS:AWSComponent like amazon-ssm-agent does on Linux.
func TestCollectHaikuApplicationDataAWSComponent(t *testing.T) {
	dir := t.TempDir()
	agent := "amazon_ssm_agent-3.3.3270.0-4-arm64.hpkg"
	other := "bash-5.3_bootstrap-1-arm64.hpkg"
	for _, n := range []string{agent, other} {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0644))
	}
	savedDirs, savedExec := haikuPackagesDirs, hpkgInfoExecutor
	defer func() { haikuPackagesDirs, hpkgInfoExecutor = savedDirs, savedExec }()
	fakePackageTool(t)
	haikuPackagesDirs = []string{dir}
	hpkgInfoExecutor = func(ctx context.Context, tool, path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(haikuFixtures, filepath.Base(path)+".txt"))
	}
	got := collectHaikuApplicationData(mockcontext.NewMockDefault().Log())
	assert.Len(t, got, 2)
	assert.Equal(t, "amazon_ssm_agent", got[0].Name)
	assert.Equal(t, model.AWSComponent, got[0].CompType)
	assert.Equal(t, model.ComponentType(0), got[1].CompType)
}

// Review point 4: with no `package` tool anywhere, the scan logs and returns
// nothing instead of failing every package.
func TestCollectHaikuApplicationDataNoTool(t *testing.T) {
	savedDir, savedExec, savedPath := haikuBinDir, hpkgInfoExecutor, os.Getenv("PATH")
	defer func() { haikuBinDir, hpkgInfoExecutor = savedDir, savedExec; os.Setenv("PATH", savedPath) }()
	haikuBinDir = t.TempDir()
	os.Setenv("PATH", t.TempDir())
	_, err := haikuPackageTool()
	assert.Error(t, err)
	hpkgInfoExecutor = func(ctx context.Context, tool, path string) ([]byte, error) {
		t.Errorf("exec attempted without a tool: %s", path)
		return nil, nil
	}
	assert.Empty(t, collectHaikuApplicationData(mockcontext.NewMockDefault().Log()))
}

// Review point 5: the tool's stderr is part of the error that gets logged.
func TestExecuteHpkgInfoStderr(t *testing.T) {
	fakePackageTool(t)
	tool := filepath.Join(haikuBinDir, "package")
	assert.NoError(t, os.WriteFile(tool, []byte("#!/bin/sh\necho 'Error: failed to read package: Bad data' >&2\nexit 1\n"), 0755))
	_, err := executeHpkgInfo(context.Background(), tool, "/x/bad.hpkg")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "exit status 1")
	assert.Contains(t, err.Error(), "failed to read package: Bad data")
}
