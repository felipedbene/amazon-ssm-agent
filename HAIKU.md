# amazon-ssm-agent for Haiku (DeBeOS) on arm64

This fork holds the haiku/arm64 port of the AWS Systems Manager agent. The
agent runs on [DeBeOS](https://github.com/felipedbene/Haiku-Graviton) (Haiku on
AWS Graviton) as an EC2-native managed node: Run Command, Session Manager,
inventory and associations.

- **Branch `haiku/<upstream tag>`**, for example `haiku/3.3.3270.0`: upstream's
  release tag plus the port, split into one commit per concern. Each commit
  links the [Haiku-Graviton](https://github.com/felipedbene/Haiku-Graviton) issue or PR it came from.
- **Tags `<upstream tag>-haiku.<N>`**, for example `3.3.3270.0-haiku.1`: what the
  DeBeOS package is built from. Haiku-Graviton pins the tag and its commit sha
  (`graviton/go-arm64/ssm-agent/SOURCE`).
- **`mainline`** is upstream's default branch, untouched.

Only the port's files differ from upstream (`git diff <upstream tag>..haiku/<upstream tag>`).
This file is the one addition.

## Commits on `haiku/3.3.3270.0`

| Commit subject | Origin in Haiku-Graviton |
|---|---|
| build the unix code paths for GOOS=haiku | [#343](https://github.com/felipedbene/Haiku-Graviton/issues/343), [#302](https://github.com/felipedbene/Haiku-Graviton/issues/302) |
| use the skip variants of serialport and startup | [#343](https://github.com/felipedbene/Haiku-Graviton/issues/343) |
| file locking and disk space without flock(2)/statfs(2) | [#343](https://github.com/felipedbene/Haiku-Graviton/issues/343), [#344](https://github.com/felipedbene/Haiku-Graviton/issues/344) |
| detect the platform in-process; report PlatformType Linux to SSM | [#345](https://github.com/felipedbene/Haiku-Graviton/issues/345) |
| fingerprint and detailed inventory without lscpu/uname exec | [#343](https://github.com/felipedbene/Haiku-Graviton/issues/343), [#345](https://github.com/felipedbene/Haiku-Graviton/issues/345) |
| polling fsnotify backend so worker IPC completes promptly | [#847](https://github.com/felipedbene/Haiku-Graviton/issues/847), [#855](https://github.com/felipedbene/Haiku-Graviton/issues/855) |
| pty backend for creack/pty and interactive Session Manager shell | [#553](https://github.com/felipedbene/Haiku-Graviton/issues/553), [#848](https://github.com/felipedbene/Haiku-Graviton/issues/848), [#858](https://github.com/felipedbene/Haiku-Graviton/issues/858) |
| gather AWS:Application from installed hpkg packages | [#1165](https://github.com/felipedbene/Haiku-Graviton/issues/1165), [#1166](https://github.com/felipedbene/Haiku-Graviton/issues/1166) |
| check step preconditions as platformType "haiku" | [#1170](https://github.com/felipedbene/Haiku-Graviton/issues/1170), [#1171](https://github.com/felipedbene/Haiku-Graviton/issues/1171) |
| version: set the agent version to 3.3.3270.0 | [#1177](https://github.com/felipedbene/Haiku-Graviton/issues/1177) |
| run the Linux steps of AmazonCloudWatch-* documents (superseded: its prefix rule is narrowed by the next commit) | [#1260](https://github.com/felipedbene/Haiku-Graviton/issues/1260) |
| run the Linux steps of AmazonCloudWatch-ManageAgent only (narrows the previous commit to the exact document name; this is the rule in effect) | [#1260](https://github.com/felipedbene/Haiku-Graviton/issues/1260) |

The tree before the version commit is byte-identical to upstream `3.3.3270.0`
plus the patch Haiku-Graviton shipped up to `amazon_ssm_agent-3.3.3270.0-8`.
The port's pieces depend on each other, so `GOOS=haiku go build ./...`
succeeds only from the hpkg-provider commit on. Earlier commits are split for
review, not for bisecting.

## Build

You need the haiku/arm64 Go toolchain: the
[korli/go](https://github.com/korli/go) fork at `go1.26.1-haiku1`, with every
`graviton/go-arm64/patches/0*.patch` from Haiku-Graviton applied, built with
`GOOS=haiku GOARCH=arm64 ./make.bash` (see `graviton/go-arm64/README.md`
there). Put its `bin` first on `PATH`.

The supported build is Haiku-Graviton's
`graviton/go-arm64/ssm-agent/cross-build.sh`. It clones this repo at the
pinned tag, checks the commit sha and the agent version, builds the eight
binaries and writes their source manifest. By hand, from a checkout of the tag:

```sh
export GOOS=haiku GOARCH=arm64 CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=vendor
B() { out=$1; shift; go build -ldflags "-s -w" -trimpath -o "bin/$out" "$@"; }
B amazon-ssm-agent    core/agent.go core/agent_unix.go core/agent_parser.go
B ssm-agent-worker    agent/agent.go agent/agent_unix.go agent/agent_parser.go
B updater             agent/update/updater/updater.go agent/update/updater/updater_unix.go
B ssm-cli             agent/cli-main/cli-main.go
B ssm-document-worker agent/framework/processor/executer/outofproc/worker/main.go
B ssm-session-logger  agent/session/logging/main.go
B ssm-session-worker  agent/framework/processor/executer/outofproc/sessionworker/main.go
B ssm-setup-cli       agent/setupcli/setupcli.go
```

The package itself (`amazon_ssm_agent-<tag>-<rev>-arm64.hpkg`) is built on a
DeBeOS box by Haiku-Graviton's `graviton/go-arm64/ssm-agent/package/build-hpkg.sh`.

## Version

`VERSION` holds the upstream release version, and `agent/version/version.go`
is generated from it, as in upstream's release build:

```sh
printf '%s' 3.3.3270.0 > VERSION
GOOS= GOARCH= GOFLAGS=-mod=vendor go run agent/version/versiongenerator/version-gen.go
git checkout -- RELEASENOTES.md   # the generator also edits release notes; keep upstream's
```

`amazon-ssm-agent -version` must print `SSM Agent version: <upstream tag>`.
Haiku-Graviton's build refuses binaries that report anything else.

## Test

On the Linux cross-host, with the toolchain on PATH:

```sh
GOFLAGS=-mod=vendor go test ./agent/plugins/inventory/gatherers/application/ \
    ./agent/framework/runpluginutil/ ./agent/session/controlchannel/ ./agent/platform/ \
    ./agent/framework/processor/executer/basicexecuter/ \
    ./agent/framework/processor/executer/outofproc/worker/
GOOS=haiku GOARCH=arm64 GOFLAGS=-mod=vendor go vet \
    ./agent/plugins/inventory/gatherers/application/ ./agent/framework/runpluginutil/ \
    ./agent/framework/processor/executer/basicexecuter/ \
    ./agent/framework/processor/executer/outofproc/worker/
```

On a DeBeOS box, build the test binaries on the cross-host with
`GOOS=haiku GOARCH=arm64 go test -c` and run them there. The application package
needs its `testdata/` copied next to the binary. The live tests
(`TestCollectHaikuApplicationDataLive`, `TestPreconditionPlatformTypeOnThisHost`)
only run on Haiku. `TestPluginRunnerPassesDocumentName` (basicexecuter and the
document worker) checks on Haiku that the executers hand the document name to
the precondition check; off Haiku it cannot tell the difference.

## Moving to a new upstream tag

The same recipe is in Haiku-Graviton's `graviton/go-arm64/ssm-agent/README.md`,
"Rebasing onto a new upstream release".

1. `git fetch upstream --tags` (upstream is `https://github.com/aws/amazon-ssm-agent`).
2. `git checkout -b haiku/<new tag> <new tag>`.
3. Cherry-pick the port commits only: `git cherry-pick <old tag>..<version commit>^`
   (for 3.3.3270.0: `3.3.3270.0..11c7fe3^`), then the port fixes that came after
   the version commit, in order (for 3.3.3270.0: `9848dcf` then `3785350`, #1260; `3785350` narrows `9848dcf` to `AmazonCloudWatch-ManageAgent`, so pick both, never `9848dcf` alone). Leave out the
   old version commit and the `HAIKU.md` commits. Resolve the conflicts one concern at a time. Files that
   are new upstream and have a `_unix.go` build constraint may need `haiku` added;
   `GOOS=haiku go build ./...` lists them.
4. Regenerate the version (above) with the new tag: keep only `VERSION` and
   `agent/version/version.go`, commit as the version commit.
5. `git checkout haiku/<old tag> -- HAIKU.md`, update it, commit.
6. Run the tests above, then tag `<new tag>-haiku.1` (annotated) and push the
   branch and tag.
7. In Haiku-Graviton, update `graviton/go-arm64/ssm-agent/SOURCE` (tag and
   sha) and the version in `amazon_ssm_agent.PackageInfo`, rebuild the hpkg, and
   merge in the order in `graviton/ops/SOPs.md` 13.12 "Merge order".

A fix on the current tag follows the same path. Commit on `haiku/<tag>`, tag
the next `-haiku.<N+1>`, then bump `SOURCE` and the package revision in
Haiku-Graviton.
