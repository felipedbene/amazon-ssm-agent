// Copyright 2026 DeBeOS. Licensed under the Apache License, Version 2.0 (the
// "License"). You may not use this file except in compliance with the License.
// A copy of the License is located at http://aws.amazon.com/apache2.0/

//go:build freebsd || linux || netbsd || openbsd || haiku
// +build freebsd linux netbsd openbsd haiku

// Haiku (DeBeOS) package provider for the AWS:Application gatherer. Haiku has
// no dpkg/rpm: every installed package is an .hpkg file in a packages
// directory, mounted by packagefs. This file only builds into the unix set so
// that its parser and enumeration are unit-tested on the Linux cross-host; it
// is reached only when platform.PlatformName reports "Haiku".
package application

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/amazon-ssm-agent/agent/log"
	"github.com/aws/amazon-ssm-agent/agent/plugins/inventory/model"
)

const (
	// haikuPlatformName is what the port's platform.PlatformName returns.
	haikuPlatformName = "Haiku"

	// haikuActivationFile is packagefs's record of the active packages,
	// relative to a packages directory (PACKAGES_DIRECTORY_ADMIN_DIRECTORY "/"
	// PACKAGES_DIRECTORY_ACTIVATION_FILE, headers/private/package/PackagesDirectoryDefs.h).
	haikuActivationFile = "administrative/activated-packages"
)

var (
	// haikuBinDir holds the `package` tool. The agent's launch job puts it on
	// PATH, but a worker started some other way may not have it. Overridable
	// for tests.
	haikuBinDir = "/boot/system/bin"

	// The system and user installation locations. Overridable for tests.
	haikuPackagesDirs = []string{"/boot/system/packages", "/boot/home/config/packages"}

	// Per-package bound on `package list -i`; a whole scan of the 58 packages
	// on a canonical box takes about 1 s.
	haikuPackageInfoTimeout = 30 * time.Second

	// Bound on the whole scan, so a wedged tool cannot stall inventory.
	haikuScanTimeout = 5 * time.Minute

	// decoupling for easy testability
	hpkgInfoExecutor = executeHpkgInfo
)

// haikuPackageTool returns the absolute path of the `package` tool:
// <haikuBinDir>/package, else whatever the agent's own PATH resolves. The PATH
// set on the child (executeHpkgInfo) cannot help find the tool itself:
// exec resolves the name with the parent's PATH.
func haikuPackageTool() (string, error) {
	tool := filepath.Join(haikuBinDir, "package")
	if _, err := os.Stat(tool); err == nil {
		return tool, nil
	}
	return exec.LookPath("package")
}

// executeHpkgInfo runs `package list -i <hpkg>`, which prints the package's
// meta info only (src/bin/package/command_list.cpp, LIST_META_INFO_ONLY).
// On failure the tool's stderr is part of the returned error.
func executeHpkgInfo(ctx context.Context, tool, hpkgPath string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, tool, "list", "-i", hpkgPath)
	cmd.Env = append(os.Environ(), "PATH="+haikuBinDir+":/bin:"+os.Getenv("PATH"))
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(bytes.TrimSpace(ee.Stderr)) > 0 {
		err = errors.New(err.Error() + ": " + strings.TrimSpace(string(ee.Stderr)))
	}
	return out, err
}

// collectHaikuApplicationData lists the active hpkgs and reads each one's
// meta info. It fails soft: a package whose info cannot be read is logged and
// skipped, and a missing packages directory contributes nothing.
func collectHaikuApplicationData(log log.T) (appData []model.ApplicationData) {
	tool, err := haikuPackageTool()
	if err != nil {
		log.Errorf("Cannot gather %v on Haiku: no `package` tool at %v or on PATH: %v",
			GathererName, filepath.Join(haikuBinDir, "package"), err)
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), haikuScanTimeout)
	defer cancel()

	for _, dir := range haikuPackagesDirs {
		names, err := haikuActivePackages(dir)
		if err != nil {
			log.Debugf("No Haiku packages read from %v: %v", dir, err)
			continue
		}
		for _, name := range names {
			path := filepath.Join(dir, name)
			st, err := os.Stat(path)
			if err != nil {
				log.Warnf("Skipping Haiku package %v: %v", path, err)
				continue
			}
			pctx, pcancel := context.WithTimeout(ctx, haikuPackageInfoTimeout)
			out, err := hpkgInfoExecutor(pctx, tool, path)
			pcancel()
			if err != nil {
				log.Warnf("Skipping Haiku package %v: package list -i failed: %v", path, err)
				continue
			}
			data, ok := parseHpkgInfo(out)
			if !ok {
				log.Warnf("Skipping Haiku package %v: no name/version in package list -i output", path)
				continue
			}
			data.PackageId = name
			// Upstream names the agent amazon-ssm-agent; the hpkg is amazon_ssm_agent.
			data.CompType = componentType(strings.ReplaceAll(data.Name, "_", "-"))
			data.InstalledTime = st.ModTime().UTC().Format(time.RFC3339)
			appData = append(appData, data)
		}
	}
	log.Infof("Gathered %d Haiku packages for %v", len(appData), GathererName)
	return appData
}

// haikuActivePackages returns the package file names packagefs activates in
// dir: the activation file when there is one, else every *.hpkg in dir. This
// is packagefs's own order of preference
// (src/add-ons/kernel/file_systems/packagefs/volume/Volume.cpp, Volume::_AddInitialPackages:
// activation file first, then _AddInitialPackagesFromDirectory).
//
// Two packagefs edge cases are not followed; both can only under-report:
// a box booted into an older state reads administrative/state_*/activated-packages
// instead (Volume.cpp:765-786), and when a listed file is missing packagefs falls
// back to the whole directory, where this skips the one entry.
func haikuActivePackages(dir string) ([]string, error) {
	var names []string
	if content, err := os.ReadFile(filepath.Join(dir, haikuActivationFile)); err == nil {
		for _, line := range strings.Split(string(content), "\n") {
			name := strings.TrimSpace(line)
			// Names only; reject anything that could leave dir.
			if name == "" || strings.ContainsRune(name, '/') || name == "." || name == ".." {
				continue
			}
			names = append(names, name)
		}
	} else {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".hpkg") {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

// parseHpkgInfo maps `package list -i` output to an AWS:Application entry.
// The output is "package-attributes:" followed by one "\t<key>: <value>" line
// per attribute (PackageInfoPrinter, src/bin/package/PackageInfoPrinter.h).
// Version is "<version>-<revision>": the revision follows the last '-'.
//
// The first line of each key wins. Free-text values (description, copyright,
// license) are printed raw, so a multi-line one can carry a line that looks
// like "\t<key>: ...". name and summary are printed before any free text and
// vendor..version before copyright (PackageInfoPrinter::PrintPackageInfo), so
// first-wins is safe for every key except a description line that fakes
// vendor, packager, architecture or version.
func parseHpkgInfo(out []byte) (data model.ApplicationData, ok bool) {
	var vendor, packager, fullVersion string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "\t\t") {
			continue
		}
		key, value, found := strings.Cut(strings.TrimPrefix(line, "\t"), ": ")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		switch key {
		case "name":
			data.Name = value
		case "summary":
			data.Summary = cleanupHpkgSummary(value)
		case "vendor":
			vendor = value
		case "packager":
			packager = value
		case "architecture":
			data.Architecture = value
		case "version":
			fullVersion = value
		case "URL":
			data.URL = value
		}
	}
	if data.Name == "" || fullVersion == "" {
		return model.ApplicationData{}, false
	}
	data.Version, data.Release = fullVersion, ""
	if i := strings.LastIndex(fullVersion, "-"); i > 0 {
		data.Version, data.Release = fullVersion[:i], fullVersion[i+1:]
	}
	data.Publisher = vendor
	if data.Publisher == "" {
		data.Publisher = packager
	}
	data.Epoch = "0"
	data.ApplicationType = "Unspecified"
	return data, true
}

// cleanupHpkgSummary mirrors upstream's cleanupJSONField for the dpkg/rpm
// Summary (first line, no CR, at most maxSummaryLength bytes) without its JSON
// escaping: here the value is a Go string that is marshalled later.
func cleanupHpkgSummary(summary string) string {
	if i := strings.Index(summary, "\n"); i >= 0 {
		summary = summary[:i]
	}
	summary = strings.ReplaceAll(summary, "\x0D", "")
	if len(summary) > maxSummaryLength {
		summary = strings.ToValidUTF8(summary[:maxSummaryLength], "")
	}
	return summary
}
