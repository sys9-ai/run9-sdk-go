# run9-sdk-go

`run9-sdk-go` is the public Go SDK for the run9 control-plane API.

The module path is `github.com/sys9-ai/run9-sdk-go`. The package name is `run9`.

## Documentation

- Godoc: [pkg.go.dev/github.com/sys9-ai/run9-sdk-go](https://pkg.go.dev/github.com/sys9-ai/run9-sdk-go)
- Local docs: `go doc github.com/sys9-ai/run9-sdk-go`
- API examples: `go test ./...` compiles the examples shipped with the package

If the public API changes, README, doc comments, and examples are updated in the same change.

## Install

```bash
go get github.com/sys9-ai/run9-sdk-go@latest
```

The SDK uses semantic version tags. For reproducible builds, pin one released tag in your `go.mod` instead of an unpublished commit.

## Quick Start

```go
package main

import (
	"context"
	"log"

	run9 "github.com/sys9-ai/run9-sdk-go"
)

func main() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		log.Fatal(err)
	}

	project := client.WithProject("default")
	boxes, err := project.ListBoxes(context.Background(), run9.ListBoxesRequest{})
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("loaded %d boxes", len(boxes))
}
```

## Calling Model

This SDK is intentionally opinionated. It uses one stable calling style across the package:

1. Create one client from endpoint and credentials.
2. Use the base client for global APIs such as account, org, shared snaps, and project discovery.
3. Use `client.WithProject(...)` before calling any project-scoped API.
4. Keep simple identity inputs positional, and use request structs for optional filters or mutable payloads.
5. Use typed streaming helpers instead of raw NDJSON bodies or websocket frames.

The SDK models the public control-plane contract. It does not include local config persistence, terminal rendering, shell completion, or local cursor persistence.

An image import or an image-backed Box that leaves `StorageGeneration` empty
uses Generation 2 (block-backed ext4) where the region admits new Gen2 disks,
and Generation 1 (JuiceFS) elsewhere. Set `run9.StorageGeneration1` or
`run9.StorageGeneration2` to choose; an explicit Generation 2 fails where the
region does not admit it. An empty volume inherits the root format
unless `VolumeConfig.StorageGeneration` selects another. Every fork inherits
its source Snap's storage generation, including volumes and shared Snaps.
`BoxView`, `SnapView`, and `VolumeView` report the resulting generation.

## Common Workflows

Create a Box with independent persistent Volumes:

For a non-root guest user, set `InitialPermissions: &run9.VolumeInitialPermissions{UID: 1000, GID: 1000, Mode: "0700"}` on its `VolumeConfig`.
This initializes only the new volume's top directory. UID/GID are numeric guest IDs (0–4294967294); omitted IDs mean 0. Mode is an octal string from `0000` through `7777`, default `0755`.
Omitting the entire option preserves the existing empty-volume defaults. Parent directories must already allow guest traversal. Later guest chmod/chown survives Stop and remount; these are creation defaults, not an enforced policy.

```go
box, err := client.WithProject("default").CreateBox(ctx, run9.CreateBoxRequest{
    SourceImageRef: "alpine:3.20",
    Volumes: []run9.VolumeConfig{
        {MountPath: "/state"},
        {MountPath: "/workspace"},
    },
})
```

The mount must be absent or empty in the source filesystem. The disk survives
Stop and runtime replacement, but is deleted with the Box. Root Snap forks do
not include its contents or mount configuration. Each derived Box must opt in
again to receive fresh empty Volumes. The disks and mounts cannot be changed
after creation. Mount paths must be distinct and must not nest inside one another.

`Volumes` is optional: omit it or use an empty slice to create no Volumes. A Box
supports at most nine Volumes, counting [ephemeral ones](#ephemeral-volumes), in
either Normal or Managed networking. Paths are
Linux paths inside the Box, not directories on the caller's machine. Use a
canonical absolute path such as `/state`, with no trailing slash or `.` / `..`
components. Symlinks and runtime-managed paths are rejected by the server.
The same option works with `CreateBoxFromSharedSnapRequest`, for both a pinned
version and the latest version. `BoxView.Volumes` reports each `SnapID` and `MountPath`
in create, get, list, and stop responses; it is not a runtime readiness signal.

Use the existing Box exec, upload/download, and `BoxFileSystem` methods to access
data under the mount path, including read-only access while stopped. There is no
separate attachment API. Each Volume is an attached Snap and appears in
`ListSnaps` with `Attached: true`, its owning Box, and its mount path. `SnapFileSystem`
reads that Volume's own filesystem, without other Box mounts. Fork a Volume by
its Snap ID, including while its healthy Box is running:

```go
project := client.WithProject("default")
snapID, err := box.SnapIDAtMount("/state")
if err != nil {
    return err
}
saved, err := project.ForkSnap(ctx, snapID)
// saved is an independent detached Snap; deleting the Box does not delete it.
```

`SnapIDAtMount` is a local lookup on a `BoxView`, not a network request. It accepts
an exact configured mount path or `/` for the original Attached Snap. It does not
normalize paths or select a containing Volume for a subdirectory. Missing mounts
return an error. Reuse the selected ID with `GetSnap`, `SnapFileSystem`, or
`ForkSnap`; the server checks current readiness and ownership for each operation.
Online Fork briefly pauses the VM, resumes its existing processes, then waits
for the new Snap to become ready. Use a caller context to bound the full wait.
It includes synchronized filesystem writes, but excludes VM memory and
application-private buffers and does not guarantee application-level transactions.
Parent lifecycle hooks do not run. New boxes start fresh processes from the saved
files. `CreateBox` with a source Snap uses the same online capture behavior.

To run a fork next to its source, set `PreferSourceHost`. The new Box's first
start then prefers the host of the Box that `SourceSnapID` is attached to (the
host it runs on, or last ran on while stopped), which already caches the data
the fork reads first. It is only a preference: when that host is not ready or
has no room, the start is placed as usual and never waits or fails for it. A
source that is not attached to a Box is refused with HTTP 400. Compare the
`CurrentHostID` of both Boxes to see where the fork started.

```go
fork, err := project.CreateBox(ctx, run9.CreateBoxRequest{
    SourceSnapID:     parent.BoxSnapID,
    DesiredShape:     "4c8g",
    PreferSourceHost: true,
})
```

Set `Interruptible` on a Box whose work can simply be rerun, such as a
disposable fork for a build. Run9 may then run it on cheaper hosts the cloud
can reclaim at any time, or on hosts that carry only such Boxes. It never uses a
pre-started host, so a start may wait about a minute for a host to launch.
Where the region uses neither, it has no effect. Losing its host is an ordinary
host loss: running execs end as `error` with failure code `host_terminated`,
and the Box can start again. It cannot be changed after creation.

`ListSnaps` defaults to detached Snaps; set `Attached` to a pointer to `true` to
list the original Attached Snaps and Volumes instead.

`BoxView.Storage.Bytes` is the data a Box keeps on its root filesystem and
Volumes: what those disks wrote themselves and still read, plus what Forks taken
from them received. Data inherited from the source Snap is not counted, so a new
Box starts near zero and deleting inherited files does not lower it. The figure
follows writes and deletions within about a minute while the Box runs. An
older disk Run9 has not counted or measured yet adds nothing, and `Storage` is
nil for a deleted Box or an older Box with no such figure on any disk:

```go
box, err := client.GetBox(ctx, "my-box")
if err != nil {
    return err
}
if box.Storage != nil {
    fmt.Printf("%s keeps %d bytes\n", box.BoxID, box.Storage.Bytes)
}
```

`SnapView.Size` is a different number: the filesystem usage of one disk,
including inherited data, as of its last stop.

`BoxView.CurrentRuntimeCPU` is the CPU time the Box's running VM instance has
used, measured by its host from outside the VM, so nothing inside the Box can
change it. `UsageSeconds` counts every vCPU and the VM's devices from when the
instance became the Box's, and `MeasuredAt` is when the host read it; hosts read
it every few seconds. Between two views with the same `InstanceID`, the growth
of `UsageSeconds` divided by the growth of `MeasuredAt` is how many CPUs the Box
kept busy. A new `InstanceID` means a new instance whose usage starts again
from zero. The field is nil when the Box has no running instance or its host
cannot measure it, never a made-up zero. `GetBox` and `ListBoxes` both return
it:

```go
before, err := client.GetBox(ctx, "my-box")
if err != nil {
    return err
}
time.Sleep(time.Minute)
after, err := client.GetBox(ctx, "my-box")
if err != nil {
    return err
}
a, b := before.CurrentRuntimeCPU, after.CurrentRuntimeCPU
if a != nil && b != nil && a.InstanceID == b.InstanceID && b.MeasuredAt.After(a.MeasuredAt) {
    busy := (b.UsageSeconds - a.UsageSeconds) / b.MeasuredAt.Sub(a.MeasuredAt).Seconds()
    fmt.Printf("%s kept %.1f CPUs busy\n", after.BoxID, busy)
}
```

Volumes cannot be deleted independently. Use `SourceSnapID` to initialize a new Volume from a Snap.
A saved Snap may contain only application files, not a bootable root filesystem.
A failed mount
does not fall back to writing the Root directory. The disk uses Run9's existing
durability contract; it adds no cross-disk transaction or zero-loss host-crash
guarantee.

Load the current authenticated identity:

```go
identity, err := client.WhoAmI(ctx)
```

List accessible projects:

```go
projects, err := client.ListProjects(ctx)
```

Create one box in a project:

```go
project := client.WithProject("sandbox")

box, err := project.CreateBox(ctx, run9.CreateBoxRequest{
	BoxID:          "devbox",
	DesiredShape:   "2c4g",
	SourceImageRef: "public.ecr.aws/docker/library/alpine:3.20",
})
if err == nil {
	log.Printf("created %s", box.BoxID)
}
```

`GetBox` and `GetSnap` return a `FileAccessURL`, which reads all files of that
Box or Snap without credentials for one hour. Treat it as a secret and keep it
out of logs. Lists, creates, forks and changes return views without it; call
`GetBox` or `GetSnap` when you need one.

Resolve a reusable read-only filesystem and stream files without transfer jobs:

```go
files, err := project.BoxFileSystem(ctx, "devbox")
if err != nil {
	return err
}
files, err = files.RootedAt("/workspace")
if err != nil {
	return err
}

page, err := files.ReadDir(ctx, "/site", run9.ReadDirRequest{Limit: 100})
if err != nil {
	return err
}

matches, err := files.GlobFiles(ctx, "/", run9.GlobFilesRequest{
	Pattern:            "**/*index*",
	Limit:              20,
	ExcludeDirectories: []string{".git", "node_modules"},
	RankingQuery:       "index",
	RespectGitIgnore:   true,
})
if err != nil {
	return err
}

reader, err := files.Open(ctx, "/site/index.html", run9.OpenFileOptions{})
if err != nil {
	return err
}
defer reader.Close()
_, err = io.Copy(os.Stdout, reader)

archive, err := files.OpenArchive(ctx, "/site")
if err != nil {
	return err
}
defer archive.Close()
entries := tar.NewReader(archive)
for {
	header, err := entries.Next()
	if err == io.EOF {
		break
	}
	if err != nil {
		return err
	}
	_ = header // create header.Name locally, reading file content from entries
}
// tar stops at its end marker; read the rest so a cut or corrupt stream fails.
if _, err := io.Copy(io.Discard, archive); err != nil {
	return err
}

// Make ./site here hold what /site holds, copying only what changed.
result, err := files.Sync(ctx, "/site", "site", run9.SyncOptions{Delete: true})
if err != nil {
	return err
}
fmt.Printf("%d copied, %d unchanged, %d deleted\n", result.Copied, result.Unchanged, result.Deleted)
```

Use `project.SnapFileSystem(ctx, snapID)` for the same operations on a snap. A detached snap reads its immutable settled generation; a Volume reads only its own filesystem, excluding other mounts. The original root Attached Snap retains its owning Box's composed view. `RootedAt` makes the selected directory the filesystem root, including for symlink resolution. Resolve `FileSystem` once and reuse it for concurrent `Open`, `OpenArchive`, `Sync`, `Stat`, `GlobFiles`, and paginated `ReadDir` calls; when its URL expires, the next call loads a new one with the client's credentials. `GlobFiles` applies one case-sensitive doublestar pattern to regular-file paths relative to the requested directory; brace alternatives are not supported. Results are lexically ordered by default. `RankingQuery` instead applies VS Code File Quick Open-style relevance before the limit. `RespectGitIgnore` applies the requested directory's root and nested `.gitignore` files before matching, ranking, and limiting. Both options keep the operation to one bounded request rather than recursively listing remote directories.

`OpenArchive` copies a file or a whole directory out in one request, like `docker cp`: the gateway builds a tar stream next to the data and reads many files, and large files as parallel ranges, ahead of the stream. It works on a stopped Box without starting it. A file becomes one entry named by its base name; a directory becomes `<base>/` and everything below it, and `/` becomes `./` and its contents. A symlink named by the path is followed; symlinks below it stay symlinks. Entries keep their type (directories, regular files, symlinks, hard links within the archive, FIFOs and devices; sockets are omitted) and the guest's mode, owner and nanosecond modification time. Read the archive itself until `io.EOF`, after `archive/tar` reports its end: the reader checks for tar's end-of-archive marker, which the gateway writes only after a complete archive, so a stream cut anywhere, even cleanly at an entry boundary by a failing proxy, returns `io.ErrUnexpectedEOF` instead of reading as a complete archive. `archive/tar` alone accepts a stream that ends after an entry. The gateway aborts a response whose client accepts no data for a minute, and answers 503 when too many archives run at once; retry later. The gateway compresses the stream with zstd when it has a compressor free, and the reader decompresses it. An archive of a running Box is not a snapshot: stop the Box for a consistent copy.

`Sync` makes a local path hold what a remote path holds, as `rsync -a REMOTE/ LOCAL/` does for a directory: a file becomes the local path, and a directory's entries go under it, made with its missing parents. It sends the gateway a manifest of the local regular files' sizes and modification times, and the archive carries only the files that differ, so syncing the same path again costs only what changed. Files keep their permission bits and modification times, symlinks stay symlinks, and hard links between synced names stay linked; FIFOs and devices are left out and listed in `SyncResult.Skipped`. Without `SyncOptions.Delete` it keeps local entries the remote path lacks; with it, it deletes them, and only after the whole archive arrived and verified. A changed file is written beside its name and renamed over it, and gets the remote modification time only once the archive is verified, so a sync that fails midway leaves each file with its old or its new content and copies it again next time; an entry whose type changed, such as a directory that is now a file, is replaced as it arrives. It never writes outside the local path, and with `Delete` it keeps a local name that differs from a remote one only in case, which a case-insensitive filesystem such as macOS's holds as one entry. A local file that changes during the sync fails it; sync again.

`OpenFileSystem(ctx, resolve)` opens the same filesystem for a caller that holds a Box's or Snap's file access URL but no Run9 credentials, such as a service that hands its users one Box's files: `resolve` returns a current URL, and is called again when the gateway reports it expired. No error names the URL.

`CreateBoxFileAccessURL(ctx, boxID, request)` returns such a URL that reads only one folder of a Box, running or stopped, to hand to someone who may read nothing else. Nothing outside the folder can be read, through `..` or a link either. The paths in `Deny`, relative to the folder, show in listings but cannot be read: reading or listing one, or anything below it, fails, through a link elsewhere too, and an archive or `Sync` leaves it out. Name real paths: one that is a symbolic link closes only that link, and one that passes through a symbolic link closes nothing. A copy or hard link elsewhere in the folder stays readable. The folder is the `FileSystem`'s `/`, so `RootedAt` does not apply. Like every file access URL it lasts an hour and cannot be revoked before.

```go
files, err := run9.OpenFileSystem(ctx, func(ctx context.Context) (string, error) {
	return project.CreateBoxFileAccessURL(ctx, "devbox", run9.BoxFileAccessRequest{
		Folder: "/home/dev",
		Deny:   []string{".ssh", ".aws", ".netrc", ".config/gh"},
	})
})
```

`FileEntry.Mode` and `FileInfo.Mode` report the permission bits the guest sees, including a `chmod` made inside the Box, as an `os.FileMode` that `os.Chmod` applies unchanged; preserve them when copying files out, for example to keep build outputs executable. Zero means the gateway did not report a mode.

Run one foreground exec and stream its output:

```go
result, err := project.RunExec(ctx, "devbox", run9.ExecRequest{
	Command: []string{"/bin/sh", "-lc", "echo hello"},
}, run9.ExecOutputWriters{
	Stdout: os.Stdout,
	Stderr: os.Stderr,
})
```

`result` tells you whether the exec exited, was cancelled, or failed. When you need direct event control, `StartExecStream(...)` and `ReadEvent()` are still available.

Run one foreground exec and wait for the final merged transcript:

```go
capture, err := project.RunExecCapture(ctx, "devbox", run9.ExecRequest{
	Command: []string{"/bin/sh", "-lc", "echo hello"},
})
if err != nil {
	return err
}
if capture.TranscriptUnavailableReason != "" {
	return fmt.Errorf("exec finished but its final transcript is unavailable: %s", capture.TranscriptUnavailableReason)
}
fmt.Printf("exit=%d transcript=%s", *capture.Terminal.ExitCode, capture.Transcript)
```

`RunExecCapture(...)` is the stable completion helper. It uses the live foreground stream to start the command, then falls back to durable exec truth plus `log-download` when the stream transport breaks near terminal. The returned transcript always follows the merged `log-download` view, so it does not preserve stdout and stderr as separate streams. If the exec finished but the transcript archive is unavailable, the helper still returns the terminal result and reports the transcript problem through `TranscriptUnavailableReason`.

Start one background exec and follow its output with an internal cursor:

```go
execView, err := project.StartBackgroundExec(ctx, "devbox", run9.ExecRequest{
	Command:        []string{"/bin/sh", "-lc", "long task"},
	StdinEnabled:   true,
	IdempotencyKey: "daemon-generation-42",
	IdleLease:      10 * time.Minute,
})
if err != nil {
	return err
}

follower := project.FollowBackgroundExec(execView.ExecID)
result, err := follower.Pump(ctx, 2*time.Second, run9.ExecOutputWriters{
	Stdout: os.Stdout,
	Stderr: os.Stderr,
})
```

A background exec runs until it ends, is killed, reaches its optional hard deadline (`DeadlineAt`), or nobody reads it for one idle lease. Each successful pull-output or stdin write renews the lease. `IdleLease` sets its length in whole seconds from one minute to one hour; zero selects one hour. `ExecView.IdleLeaseSeconds` reports the chosen length.

Persist one stable `IdempotencyKey` for each logical daemon generation and reuse it when retrying after an uncertain response. The same key and request return the original exec; changing the request while reusing the key returns a conflict. If omitted, the SDK generates a new key for that `StartBackgroundExec` call.

`result.NextCursor` is still exposed for explicit replay use cases, but callers that only want to keep tailing can let the follower manage it.

Record and manage a low-latency workload profile for an exact base snap:

```go
recording, err := project.StartPrewarmRecording(ctx, run9.RecordPrewarmProfileRequest{
	Name:       "typescript",
	BaseSnapID: "snap-base",
	Command:    []string{"npx", "tsc", "--version"},
	MaxRuntime: time.Minute,
})
if err != nil {
	return err
}
result, err := recording.Stream.Pump(ctx, run9.ExecOutputWriters{Stdout: os.Stdout, Stderr: os.Stderr})
profile, err := project.GetPrewarmProfile(context.Background(), recording.ProfileID)
```

`MaxRuntime` limits only the user workload and defaults to one minute; runtime preparation and artifact finalization are outside that interval. Reaching the limit, or cancelling the recording context, stops the workload but does not discard blocks already observed. Use a fresh context to poll the profile until it becomes `ready` or `error`. Use `StopPrewarmRecording` to stop a workload from another client, then wait for `ready` or `error`. `DeletePrewarmProfile` releases the profile name and base snapshot without disrupting already-accepted execs; stop and finalize active recordings before deleting them. Deleting and recording again allows changing the workload on the same base. `HostStatusError` reports host discovery/distribution errors independently of saved state. Ready profiles are enabled by default; `SetPrewarmProfileEnabled` changes automatic selection and enabling also converges already-running tenant hosts.

A ready, enabled profile is selected automatically for boxes created from its base snap or any descendant. If several profiles are present on that ancestor chain, the nearest ready, enabled profile wins.

If you want one merged transcript in event order, call `Read(...)` and then `WriteMergedOutput(...)`:

```go
result, err := follower.Read(ctx, 2*time.Second)
if err != nil {
	return err
}
if err := result.WriteMergedOutput(os.Stdout, os.Stderr); err != nil {
	return err
}
```

### Ephemeral volumes

An `EphemeralVolume` is a directory on the local disk of the Box's host, for data
that can be made again: package caches, build output, a read cache. It is never
uploaded, has no Snap, and is included in the price of the Box's shape.

```go
box, err := client.WithProject("default").CreateBox(ctx, run9.CreateBoxRequest{
    SourceImageRef: "alpine:3.20",
    DesiredShape:   "4c8g",
    EphemeralVolumes: []run9.EphemeralVolume{{
        MountPath:          "/cache",
        SizeGiB:            16,
        InitialPermissions: &run9.VolumeInitialPermissions{UID: 1000, GID: 1000, Mode: "0700"},
    }},
})
```

- It is empty after every start of the Box, and after the Box moves to another
  host. A move can happen at any time, while commands run. A file, working
  directory or bind mount from before the move returns I/O errors for good, and
  access to a file mapped into memory can end the program with `SIGBUS`. Opening
  the path again reaches the empty volume.
- `InitialPermissions` applies each time the volume is made anew, so a program
  that is not root can go on writing after a move. An executable
  `/etc/run9_on_move.sh` in the Box runs once after each move, for anything else.
- Together, the ephemeral volumes of a Box have at most twice the memory of its
  shape: 4 GiB for `1c2g`, 16 GiB for `4c8g`, 64 GiB for `8c32g`. With Volumes, a
  Box has at most nine. Mount paths follow the rules of Volumes.
- The Root and every Volume must be Generation 2.
- Forks do not include them, and `SnapIDAtMount` returns an error. `BoxFileSystem`
  shows an empty directory at the path, so do not mirror it with `Sync`.
- Commands, `UploadArchive` and `DownloadArchive` reach the volume while the Box
  runs. An upload into it is refused while the Box is stopped.

## API Surface

Global APIs live on the base client:

- account identity and SSH keys
- org metadata, members, invitations, API keys, and org hosts
- project list, inspect, and create
- shared snap catalog list, inspect, publish, and delete

Project-scoped APIs require `WithProject(...)`:

- boxes
- snaps
- execs
- recorded prewarm profiles
- file archive upload and download
- reusable read-only box and snap filesystems
- project members
- project and box secrets
- private networks
- outbound IPs
- create-from-shared-snap flows

If a project-scoped method is called without `WithProject(...)`, the SDK returns an explicit error instead of guessing a default project.

## Errors

Non-2xx responses are returned as `*run9.Error`.

```go
if err != nil {
	var apiErr *run9.Error
	if errors.As(err, &apiErr) {
		log.Printf("run9 request failed: status=%d code=%q message=%q", apiErr.StatusCode, apiErr.Code, apiErr.Message)
	}
}
```

`Message` is for people. When callers must tell refusals with the same status apart, branch on `Code`; it is empty for most errors. Creating a Box can return `409` with:

- `ErrorCodeBoxAlreadyExists`: a Box with this `box_id` exists. `box_id` is unique per org, so the Box may be in another project and not readable through this project.
- `ErrorCodeBoxCreateInProgress`: an earlier create of this `box_id` has not settled; retry later.
- `ErrorCodeSnapError`: the storage of the root or volume source Snaps ended in `error`; `SnapIDs` names every one. `ForkSnap` and `PublishSharedSnap` return it for their source too.
- `ErrorCodeSourceSnapUnavailable`: the root or a volume source Snap was deleted, so it cannot be used; retrying will not succeed. `ForkSnap` and `PublishSharedSnap` return it for their source too.

### Storage in error

A Snap is in `error` when its storage can no longer be trusted, usually because the host writing it died. Run9 reports every such disk at once, wherever the failure is seen:

- `BoxView.ErrorSnapIDs` lists the Box's own Snaps (root and Volumes) in error while the Box is in `error`.
- An exec that could not start for this reason ends in `error`, and `ExecView.ErrorSnapIDs()` lists the same Snaps (`Diagnostics["failure_code"]` is `ErrorCodeSnapError`).
- Creating a Box or forking from such sources returns `409` with `ErrorCodeSnapError` and `Error.SnapIDs`.

An error Snap stays in `error`. A caller that accepts losing recent changes can ask to restore it: set `RestoreFromCheckpoint` on `CreateBoxRequest` or on `ForkSnapRequest` (with `ForkSnapWithOptions`). Gen1 restores a saved close or an available creation checkpoint once the remote host is proven terminated and its lease has expired. Gen2 restores the most recently published disk checkpoint once its writer has been fenced, including after a local worker crash. An expired remote lease still requires host termination proof. The copy is a writable Snap. Read `BoxView.BoxSnapRestoredFromCheckpointAt`, `VolumeView.RestoredFromCheckpointAt` or `SnapView.RestoredFromCheckpointAt` to find each disk's cut time. Later writes may be missing. A request without `RestoreFromCheckpoint` never restores.

The SDK avoids silent fallbacks. Missing credentials, invalid endpoints, and missing project scope are returned as direct errors.

## Compatibility

Before `v1.0.0`, breaking API cleanup is allowed when it materially improves clarity or ergonomics. Every exported API change must land together with:

- updated doc comments
- updated README examples
- passing `go test ./...`

### Restore a data Volume

Set `VolumeConfig.SourceSnapID` when creating a Box to fork a Snap into a new
writable Volume. The source can be a detached backup or the Root/Volume of a
stopped or healthy online Box. Its identity and contents stay unchanged; deleting either Box does not
invalidate the other's data. Sources must pass the same Project authorization as
Root sources. Online sources are captured directly without an intermediate backup.
One creation may use sources from at most one online Box instance, mixed with
settled sources and empty Volumes. The Root may come from another settled Snap
or a new image. Each filesystem is captured independently; there is no common
multi-disk snapshot time. The source resumes its existing processes after brief
pauses. The Box is published only after every disk is ready.

```go
Volumes: []run9.VolumeConfig{
    {MountPath: "/state", SourceSnapID: "s12345678"},
    {MountPath: "/cache"},
}
```

`SourceSnapID` and `InitialPermissions` are mutually exclusive. A derived Volume
preserves its source permissions. Deleting a Box still deletes its Root and all
Volumes; retained descendant data may delay physical reclamation of ancestors.

### Snap labels

Snap labels are mutable control-plane metadata, separate from immutable filesystem
contents. A Fork never inherits source or Box labels. Use `ForkSnapWithOptions` to
assign labels atomically to its new Snap, or `UpdateSnap` to replace labels later.
`ListSnapsRequest.Labels` matches every exact key/value pair. A non-nil empty map
in `UpdateSnapRequest.Labels` clears labels; nil leaves them unchanged.

```go
saved, err := project.ForkSnapWithOptions(ctx, sourceID, run9.ForkSnapRequest{
    Labels: map[string]string{"owner": "chord", "purpose": "base"},
})
```

Labels do not grant access, change filesystem contents, or update `last_used_at`.
Import may reuse an existing Snap; it does not assign labels as a side effect.

### Secrets for labeled boxes

A Project Secret applies to every managed box in the project. Set `BoxLabel` to
limit it to managed boxes that carry that exact label. The box label decides at
request time: adding, changing, or removing the label takes effect for new HTTPS
connections within seconds, and a box created with the label can use the secret
from its first command. The label is fixed when the secret is created.

```go
secret, err := project.CreateProjectSecret(ctx, run9.CreateProjectSecretRequest{
    Value:            apiKey,
    Placeholder:      "run9secret_team_web",
    AllowedHosts:     []string{"api.openai.com"},
    InjectHeaderName: "Authorization",
    BoxLabel:         &run9.BoxLabel{Key: "team", Value: "web"},
})
```

Anyone who can change a box's labels can give that box the matching secrets, so
use labels to route secrets to boxes, not to isolate project members from each other.

### Private networks

A private network lets the project's managed Boxes reach the caller's own
Tailscale tailnet, such as a company GitLab or database, without a VPN or any
credential inside the Box. run9 joins the tailnet as one tagged device shared by
every matching Box, and the tailnet's ACLs decide what Boxes can reach.
`BoxLabel` limits a network to Boxes carrying that label. A Box uses the
matching network with the highest `Priority` (0-1000, default 0), the oldest
among equals, so a narrower network with a higher priority layers over a
broader one. Both are fixed at creation.

```go
network, err := project.CreatePrivateNetwork(ctx, run9.CreatePrivateNetworkRequest{
    Name: "corp",
    Type: run9.PrivateNetworkTypeTailscale,
    Tailscale: run9.CreatePrivateNetworkTailscaleRequest{
        OAuthClientSecret: oauthClientSecret, // "tskey-client-...", write-only
        Tags:              []string{"tag:run9"},
    },
})
```

A FeiLian (飞连) network joins a company's FeiLian VPN instead. It needs only
the company's enterprise code; a person then approves its sign-in in Feishu,
and run9 keeps the sign-in so the device reconnects on its own afterwards.
Boxes reach FeiLian's routes, public ones included, and the addresses its DNS
answers for the company's names.

```go
network, err := project.CreatePrivateNetwork(ctx, run9.CreatePrivateNetworkRequest{
    Name:    "example-corp",
    Type:    run9.PrivateNetworkTypeFeiLian,
    FeiLian: &run9.CreatePrivateNetworkFeiLianRequest{EnterpriseCode: "example-corp"},
})
network, err = project.RequestPrivateNetworkSignIn(ctx, network.PrivateNetworkID)
// About 20 seconds later the network's Status.SignIn holds the approval link
// to open in Feishu, or show as a QR code; it is valid for about three minutes.
```

FeiLian's first available node serves a FeiLian network unless it names one.
Once connected, `Status.Nodes` lists the nodes FeiLian offers and `Status.Node`
the one in use; choose another when a service admits only some nodes' exits.
The device reconnects through it with its kept sign-in:

```go
node := "CN2-KS"
network, err = project.UpdatePrivateNetwork(ctx, network.PrivateNetworkID, run9.UpdatePrivateNetworkRequest{
    FeiLian: &run9.UpdatePrivateNetworkFeiLianRequest{Node: &node},
})
```

`PrivateNetworkView.Status` reports whether the device is `connecting`,
`connected`, `failed` or, for FeiLian, `needs_sign_in`, and once connected the
DNS domains and routes it serves. run9 asks FeiLian for its routes, domains and
nodes again every few minutes, so what a company adds later reaches a device
that stays connected.
`BoxView.PrivateNetwork` names the network a running Box uses. Creating,
updating and deleting require project admin; members can list and inspect. A
deployment without a private network gateway refuses creation with
`ErrorCodePrivateNetworkGatewayNotConfigured`.

### Outbound IPs

Boxes reach the internet from a small set of fixed public addresses, so an
external service can allowlist them. A Box keeps its address across starts and
hosts. By default every Box in a project shares one address; other projects may
share it too.

To give each tenant its own address, set the project's outbound IP label to a
Box label key. Each value of that label gets its own address while free ones
remain; Boxes without the label share one. A running Box keeps its address
until it next starts.

```go
label := "tenant"
_, err := project.UpdateProject(ctx, run9.UpdateProjectRequest{OutboundIPLabel: &label})

ips, err := project.ListOutboundIPs(ctx, run9.ListOutboundIPsRequest{LabelValue: "acme"})
for _, group := range ips.Groups {
    fmt.Println(*group.LabelValue, group.Address)
}
```

To choose a Box's address directly, set its outbound IP affinity to a pool
slot, counted from 0. It takes precedence over the project's label and applies
from the Box's next start. `ProjectOutboundIPs.Slots` is the pool size, so
the valid slots are 0 to `Slots-1`; `OutboundIPAddress.Slot` gives each listed
address's slot. Run9 may replace the address of a slot, and a Box whose slot
the pool no longer has uses its group's address; no address is guaranteed or
reserved.

```go
slot := 2
box, err := project.UpdateBox(ctx, boxID, run9.UpdateBoxRequest{OutboundIPAffinity: &slot})

clear := run9.ClearOutboundIPAffinity
box, err = project.UpdateBox(ctx, boxID, run9.UpdateBoxRequest{OutboundIPAffinity: &clear})
```

`BoxView.OutboundIP` is the address a Box uses once it next starts;
`CurrentRuntimeOutboundIP` is the one a running Box uses now. When
`ProjectOutboundIPs.Available` is false, the deployment has no fixed addresses.

### Archive downloads

`project.DownloadArchive(ctx, boxID, absolutePath)` returns an `ArchiveReader`.
Read it through EOF before using downloaded files, then close it. The reader
checks the server's completion trailer; a tar end marker or clean HTTP EOF alone
is not proof that the runtime succeeded. Missing confirmation returns an error
wrapping `io.ErrUnexpectedEOF`, including when a proxy hides a failed stream.
