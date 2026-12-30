package run9_test

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"log"
	"time"

	run9 "github.com/sys9-ai/run9-sdk-go"
)

func ExampleClient_CreateBox() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	box, err := client.WithProject("default").CreateBox(context.Background(), run9.CreateBoxRequest{
		SourceImageRef:    "alpine:3.20",
		StorageGeneration: run9.StorageGeneration2,
		Volumes: []run9.VolumeConfig{{
			MountPath:          "/state",
			InitialPermissions: &run9.VolumeInitialPermissions{UID: 1000, GID: 1000, Mode: "0700"},
		}, {MountPath: "/cache"}},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Box %s has persistent Volumes %v", box.BoxID, box.Volumes)
}

func ExampleClient_CreateBox_ephemeralVolume() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	// /workspace is kept. /cache is on the host's local disk: it is empty after
	// every start and after a move to another host.
	box, err := client.WithProject("default").CreateBox(context.Background(), run9.CreateBoxRequest{
		SourceImageRef: "alpine:3.20",
		DesiredShape:   "4c8g",
		Volumes:        []run9.VolumeConfig{{MountPath: "/workspace"}},
		EphemeralVolumes: []run9.EphemeralVolume{{
			MountPath:          "/cache",
			SizeGiB:            16,
			InitialPermissions: &run9.VolumeInitialPermissions{UID: 1000, GID: 1000, Mode: "0700"},
		}},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Box %s has ephemeral volumes %v", box.BoxID, box.EphemeralVolumes)
}

func ExampleClient_CreateBox_onlineVolumes() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	project := client.WithProject("default")
	ctx := context.Background()
	parent, err := project.GetBox(ctx, "working-box")
	if err != nil {
		log.Fatal(err)
	}
	workspace, err := parent.SnapIDAtMount("/workspace")
	if err != nil {
		log.Fatal(err)
	}
	// The parent keeps running. The child gets independent writable disks.
	child, err := project.CreateBox(ctx, run9.CreateBoxRequest{
		SourceSnapID: parent.BoxSnapID,
		Volumes: []run9.VolumeConfig{
			{MountPath: "/workspace", SourceSnapID: workspace},
			{MountPath: "/private"},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Created independent Box %s", child.BoxID)
}

func ExampleClient_CreateBoxFromSharedSnap() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	// The latest shared version supplies Root only. This Box gets its own
	// empty Volume; neither the data nor this option is inherited from a Snap.
	box, err := client.WithProject("default").CreateBoxFromSharedSnap(context.Background(), "python-dev", run9.CreateBoxFromSharedSnapRequest{
		Volumes: []run9.VolumeConfig{{MountPath: "/state"}, {MountPath: "/cache"}},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Box %s has persistent Volumes %v", box.BoxID, box.Volumes)
}

func ExampleClient_ForkSnap() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	project := client.WithProject("default")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	box, err := project.GetBox(ctx, "stateful-box")
	if err != nil {
		log.Fatal(err)
	}
	// Select an exact mount, not an array position or a directory inside a Volume.
	snapID, err := box.SnapIDAtMount("/state")
	if err != nil {
		log.Fatal(err)
	}
	saved, err := project.ForkSnap(ctx, snapID)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Saved independent detached Snap %s", saved.SnapID)
}

func ExampleNewClient() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	projectClient := client.WithProject("default")
	_, _ = client, projectClient
}

func ExampleClient_WithProject() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	project := client.WithProject("sandbox")
	_, _ = project.ListBoxes(context.Background(), run9.ListBoxesRequest{})
}

func ExampleClient_RunExec() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	project := client.WithProject("sandbox")
	_, err = project.RunExec(context.Background(), "devbox", run9.ExecRequest{
		Command: []string{"/bin/sh", "-lc", "echo hello"},
	}, run9.ExecOutputWriters{
		Stdout: io.Discard,
		Stderr: io.Discard,
	})
	if err != nil {
		panic(err)
	}

	_ = project
}

func ExampleClient_StartPrewarmRecording() {
	client, _ := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	project := client.WithProject("sandbox")
	recording, err := project.StartPrewarmRecording(context.Background(), run9.RecordPrewarmProfileRequest{
		Name:       "typescript",
		BaseSnapID: "snap-base",
		Command:    []string{"npx", "tsc", "--version"},
		MaxRuntime: time.Minute,
	})
	if err != nil {
		return
	}
	defer recording.Stream.Close()
	_ = recording.ProfileID
}

func ExampleClient_BoxFileSystem() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	files, err := client.WithProject("sandbox").BoxFileSystem(context.Background(), "devbox")
	if err != nil {
		panic(err)
	}
	files, err = files.RootedAt("/workspace")
	if err != nil {
		panic(err)
	}
	_, err = files.GlobFiles(context.Background(), "/", run9.GlobFilesRequest{
		Pattern:            "**/*index*",
		Limit:              20,
		ExcludeDirectories: []string{".git", "node_modules"},
	})
	if err != nil {
		panic(err)
	}
	reader, err := files.Open(context.Background(), "/site/index.html", run9.OpenFileOptions{})
	if err != nil {
		panic(err)
	}
	defer reader.Close()
	_, _ = io.Copy(io.Discard, reader)

	// Copy a whole directory as one tar stream, even from a stopped Box.
	archive, err := files.OpenArchive(context.Background(), "/site")
	if err != nil {
		panic(err)
	}
	defer archive.Close()
	tarReader := tar.NewReader(archive)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		_ = header.Name
	}
	// tar stops at its end marker; read the rest so a cut or corrupt stream fails.
	if _, err := io.Copy(io.Discard, archive); err != nil {
		panic(err)
	}

	// Make ./site here hold what /site holds, copying only what changed.
	if _, err := files.Sync(context.Background(), "/site", "site", run9.SyncOptions{Delete: true}); err != nil {
		panic(err)
	}
}

func ExampleOpenFileSystem() {
	// fileAccessURL returns a current file access URL, for example from the
	// service that handed this caller one Box's files.
	fileAccessURL := func(context.Context) (string, error) { return "https://files.example/access/...", nil }
	files, err := run9.OpenFileSystem(context.Background(), fileAccessURL)
	if err != nil {
		panic(err)
	}
	result, err := files.Sync(context.Background(), "/workspace/build", "build", run9.SyncOptions{})
	if err != nil {
		panic(err)
	}
	fmt.Println(result.Copied, result.Unchanged)
}

func ExampleClient_RunExecCapture() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	project := client.WithProject("sandbox")
	capture, err := project.RunExecCapture(context.Background(), "devbox", run9.ExecRequest{
		Command: []string{"/bin/sh", "-lc", "echo hello"},
	})
	if err != nil {
		panic(err)
	}

	_, _ = capture.Transcript, capture.Terminal
}

func ExampleClient_FollowBackgroundExec() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	project := client.WithProject("sandbox")
	follower := project.FollowBackgroundExec("exec-123")
	result, err := follower.Pump(context.Background(), 2*time.Second, run9.ExecOutputWriters{
		Stdout: io.Discard,
		Stderr: io.Discard,
	})
	if err != nil {
		panic(err)
	}

	_ = result.TerminalResult()
}

func ExampleClient_StartBackgroundExec() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}

	project := client.WithProject("sandbox")
	_, err = project.StartBackgroundExec(context.Background(), "devbox", run9.ExecRequest{
		Command:        []string{"/bin/sh", "-lc", "long task"},
		IdempotencyKey: "daemon-generation-42",
		IdleLease:      10 * time.Minute,
	})
	if err != nil {
		panic(err)
	}
}

func ExampleBackgroundExecPullOutput_WriteMergedOutput() {
	result := run9.BackgroundExecPullOutput{
		Events: []run9.BackgroundExecOutputEvent{
			{Type: run9.BackgroundExecOutputEventStdout, Data: []byte("hello\n")},
			{Type: run9.BackgroundExecOutputEventStderr, Data: []byte("warn\n")},
		},
	}

	if err := result.WriteMergedOutput(io.Discard, io.Discard); err != nil {
		panic(err)
	}
}

func ExampleClient_DeletePrewarmProfile() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak-example", SK: "sk-example"})
	if err != nil {
		log.Fatal(err)
	}
	if err := client.WithProject("default").DeletePrewarmProfile(context.Background(), "typescript"); err != nil {
		log.Fatal(err)
	}
}

func ExampleVolumeConfig() {
	volume := run9.VolumeConfig{MountPath: "/state", SourceSnapID: "s12345678"}
	fmt.Println(volume.MountPath, volume.SourceSnapID)
	// Output: /state s12345678
}

func ExampleClient_ForkSnapWithOptions() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak", SK: "sk"})
	if err != nil {
		log.Fatal(err)
	}
	project := client.WithProject("default")
	snap, err := project.ForkSnapWithOptions(context.Background(), "snap-source", run9.ForkSnapRequest{
		Labels: map[string]string{"owner": "chord", "purpose": "base"},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Labeled Snap %s", snap.SnapID)
}

func ExampleClient_CreateProjectSecret() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak", SK: "sk"})
	if err != nil {
		log.Fatal(err)
	}
	secret, err := client.WithProject("default").CreateProjectSecret(context.Background(), run9.CreateProjectSecretRequest{
		Value:            "sk-real-key",
		Placeholder:      "run9secret_team_web",
		AllowedHosts:     []string{"api.openai.com"},
		InjectHeaderName: "Authorization",
		BoxLabel:         &run9.BoxLabel{Key: "team", Value: "web"},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Boxes labeled team=web can use %s", secret.Placeholder)
}

func ExampleClient_CreatePrivateNetwork() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "ak", SK: "sk"})
	if err != nil {
		log.Fatal(err)
	}
	network, err := client.WithProject("default").CreatePrivateNetwork(context.Background(), run9.CreatePrivateNetworkRequest{
		Name: "corp",
		Type: run9.PrivateNetworkTypeTailscale,
		Tailscale: run9.CreatePrivateNetworkTailscaleRequest{
			OAuthClientSecret: "tskey-client-example",
			Tags:              []string{"tag:run9"},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Private network %s is %s", network.Name, network.Status.State)
}

func ExampleClient_DownloadArchive() {
	client, _ := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{AK: "access-key", SK: "secret-key"})
	reader, err := client.WithProject("default").DownloadArchive(context.Background(), "my-box", "/work/result.txt")
	if err != nil {
		return
	}
	defer reader.Close()
	// Consume the whole reader, including its completion check, before publishing files.
	_, _ = io.Copy(io.Discard, reader)
}

func ExampleClient_ListOutboundIPs() {
	client, err := run9.NewClient("https://api.run.sys9.ai", run9.Credentials{
		AK: "ak-...",
		SK: "sk-...",
	})
	if err != nil {
		panic(err)
	}
	project := client.WithProject("default")

	label := "tenant"
	if _, err := project.UpdateProject(context.Background(), run9.UpdateProjectRequest{OutboundIPLabel: &label}); err != nil {
		panic(err)
	}
	ips, err := project.ListOutboundIPs(context.Background(), run9.ListOutboundIPsRequest{})
	if err != nil {
		panic(err)
	}
	for _, address := range ips.Addresses {
		fmt.Println(address.Address)
	}
}

func ExampleBoxRuntimeCPU() {
	// Two views of the same Box, for example from two GetBox calls a minute apart.
	measuredAt := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	before := &run9.BoxRuntimeCPU{InstanceID: "cid-a", UsageSeconds: 30, MeasuredAt: measuredAt}
	after := &run9.BoxRuntimeCPU{InstanceID: "cid-a", UsageSeconds: 120, MeasuredAt: measuredAt.Add(time.Minute)}

	if before == nil || after == nil || before.InstanceID != after.InstanceID || !after.MeasuredAt.After(before.MeasuredAt) {
		// Not measured, a new instance, or the same measurement: wait for the next view.
		return
	}
	busy := (after.UsageSeconds - before.UsageSeconds) / after.MeasuredAt.Sub(before.MeasuredAt).Seconds()
	fmt.Printf("%.1f CPUs busy\n", busy)
	// Output: 1.5 CPUs busy
}
