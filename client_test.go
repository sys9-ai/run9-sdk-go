package run9

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestNewClientValidatesAndNormalizesEndpointAndCredentials(t *testing.T) {
	client, err := NewClient(" http://example.com/api/ ", Credentials{
		AK: " ak-1 ",
		SK: " sk-1 ",
	})
	require.NoError(t, err)
	require.Equal(t, "http://example.com/api", client.baseURL)
	require.Equal(t, Credentials{AK: "ak-1", SK: "sk-1"}, client.creds)
	require.Zero(t, client.http.Timeout)

	_, err = NewClient("", Credentials{AK: "ak-1", SK: "sk-1"})
	require.EqualError(t, err, "missing run9 endpoint")

	_, err = NewClient("example.com", Credentials{AK: "ak-1", SK: "sk-1"})
	require.EqualError(t, err, `invalid endpoint: "example.com"`)

	_, err = NewClient("https://api.run.sys9.ai?debug=true", Credentials{AK: "ak-1", SK: "sk-1"})
	require.EqualError(t, err, `invalid endpoint: must not contain query or fragment: "https://api.run.sys9.ai?debug=true"`)

	_, err = NewClient("https://api.run.sys9.ai", Credentials{SK: "sk-1"})
	require.EqualError(t, err, "missing run9 access key")

	_, err = NewClient("https://api.run.sys9.ai", Credentials{AK: "ak-1"})
	require.EqualError(t, err, "missing run9 secret key")
}

func TestClientListBoxesRequiresProject(t *testing.T) {
	client := newTestClient(t, "https://api.run.sys9.ai")

	_, err := client.ListBoxes(context.Background(), ListBoxesRequest{})
	require.EqualError(t, err, "missing project cid: use client.WithProject(...) for project-scoped APIs")
}

func TestClientWithProjectListBoxesUsesWorkspacePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/projects/default/workspace/boxes", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		writeJSONResponse(t, w, http.StatusOK, []BoxView{{
			BoxID:         "box-a",
			FileAccessURL: "https://file-abc123def456.files.run9usercontent.com/",
			Storage:       &BoxStorage{Bytes: 3 << 30},
		}, {BoxID: "box-deleted"}})
	}))
	defer server.Close()

	views, err := newProjectTestClient(t, server.URL+"/api", "default").ListBoxes(context.Background(), ListBoxesRequest{})
	require.NoError(t, err)
	require.Len(t, views, 2)
	require.Equal(t, "https://file-abc123def456.files.run9usercontent.com/", views[0].FileAccessURL)
	require.Equal(t, &BoxStorage{Bytes: 3 << 30}, views[0].Storage)
	require.Nil(t, views[1].Storage)
}

func TestClientCreateProjectPostsCanonicalPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)

		var req CreateProjectRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, CreateProjectRequest{
			DisplayName: "Sandbox",
			Description: "Isolated experiments",
		}, req)

		writeJSONResponse(t, w, http.StatusCreated, ProjectView{
			ProjectID:   "proj-sandbox",
			OrgID:       "org-1",
			ProjectCID:  "sandbox123abc",
			DisplayName: "Sandbox",
			Description: "Isolated experiments",
			Role:        ProjectRole("admin"),
		})
	}))
	defer server.Close()

	view, err := newTestClient(t, server.URL).CreateProject(context.Background(), CreateProjectRequest{
		DisplayName: "Sandbox",
		Description: "Isolated experiments",
	})
	require.NoError(t, err)
	require.Equal(t, "sandbox123abc", view.ProjectCID)
	require.Equal(t, "Sandbox", view.DisplayName)
}

func TestClientUpdateAccountUsesAccountRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/account", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		var req UpdateMeRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.NotNil(t, req.DisplayName)
		require.Equal(t, "Alice CLI", *req.DisplayName)

		writeJSONResponse(t, w, http.StatusOK, MeView{
			UserID:       "user-1",
			PrimaryEmail: "alice@example.com",
			DisplayName:  "Alice CLI",
		})
	}))
	defer server.Close()

	name := "Alice CLI"
	view, err := newTestClient(t, server.URL).UpdateAccount(context.Background(), UpdateMeRequest{DisplayName: &name})
	require.NoError(t, err)
	require.Equal(t, "Alice CLI", view.DisplayName)
}

func TestClientRevokeInvitationReturnsDeleteResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/orgs/org-1/invitations/invite-1", r.URL.Path)
		require.Equal(t, http.MethodDelete, r.Method)
		writeJSONResponse(t, w, http.StatusOK, DeleteInvitationResult{
			InvitationID: "invite-1",
			Status:       "revoked",
		})
	}))
	defer server.Close()

	result, err := newTestClient(t, server.URL).RevokeInvitation(context.Background(), "org-1", "invite-1")
	require.NoError(t, err)
	require.Equal(t, DeleteInvitationResult{
		InvitationID: "invite-1",
		Status:       "revoked",
	}, result)
}

func TestClientUpdateBoxCanClearLabelsWithoutSendingNull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes/box-1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"labels":{},"desired_shape":"2c4g","network_mode":"managed"}`, string(body))

		writeJSONResponse(t, w, http.StatusOK, BoxView{
			BoxID:        "box-1",
			DesiredShape: "2c4g",
			Labels:       map[string]string{},
		})
	}))
	defer server.Close()

	labels := map[string]string{}
	shape := "2c4g"
	networkMode := BoxNetworkModeManaged
	view, err := newProjectTestClient(t, server.URL, "default").UpdateBox(context.Background(), "box-1", UpdateBoxRequest{
		Labels:       &labels,
		DesiredShape: &shape,
		NetworkMode:  &networkMode,
	})
	require.NoError(t, err)
	require.Equal(t, "box-1", view.BoxID)
	require.Empty(t, view.Labels)
}

func TestClientCreateProjectSecretSendsBoxLabel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/secrets", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"value":"sk-1","placeholder":"run9secret_web","allowed_hosts":["api.openai.com"],"inject_header_name":"Authorization","box_label":{"key":"team","value":"web"}}`, string(body))

		writeJSONResponse(t, w, http.StatusCreated, ProjectSecretView{
			SecretID: "secret-1",
			Scope:    ProjectSecretScopeProject,
			BoxLabel: &BoxLabel{Key: "team", Value: "web"},
		})
	}))
	defer server.Close()

	view, err := newProjectTestClient(t, server.URL, "default").CreateProjectSecret(context.Background(), CreateProjectSecretRequest{
		Value:            "sk-1",
		Placeholder:      "run9secret_web",
		AllowedHosts:     []string{"api.openai.com"},
		InjectHeaderName: "Authorization",
		BoxLabel:         &BoxLabel{Key: "team", Value: "web"},
	})
	require.NoError(t, err)
	require.Equal(t, &BoxLabel{Key: "team", Value: "web"}, view.BoxLabel)
}

func TestClientUpdateProjectSecretOmitsAllowedHostsWhenUnset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/secrets/secret-1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"name":"OPENAI_API_KEY"}`, string(body))

		writeJSONResponse(t, w, http.StatusOK, ProjectSecretView{
			SecretID: "secret-1",
			Name:     "OPENAI_API_KEY",
		})
	}))
	defer server.Close()

	name := "OPENAI_API_KEY"
	view, err := newProjectTestClient(t, server.URL, "default").UpdateProjectSecret(context.Background(), "secret-1", UpdateProjectSecretRequest{
		Name: &name,
	})
	require.NoError(t, err)
	require.Equal(t, "secret-1", view.SecretID)
	require.Equal(t, "OPENAI_API_KEY", view.Name)
}

func TestClientUpdateProjectSecretCanClearAllowedHosts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/secrets/secret-1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"allowed_hosts":[]}`, string(body))

		writeJSONResponse(t, w, http.StatusOK, ProjectSecretView{
			SecretID: "secret-1",
			Name:     "OPENAI_API_KEY",
		})
	}))
	defer server.Close()

	allowedHosts := []string{}
	view, err := newProjectTestClient(t, server.URL, "default").UpdateProjectSecret(context.Background(), "secret-1", UpdateProjectSecretRequest{
		AllowedHosts: &allowedHosts,
	})
	require.NoError(t, err)
	require.Equal(t, "secret-1", view.SecretID)
}

func TestClientUpdateBoxSecretOmitsAllowedHostsWhenUnset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes/box-1/secrets/secret-1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"value":"next-value"}`, string(body))

		writeJSONResponse(t, w, http.StatusOK, ProjectSecretView{
			SecretID: "secret-1",
			Name:     "OPENAI_API_KEY",
		})
	}))
	defer server.Close()

	value := "next-value"
	view, err := newProjectTestClient(t, server.URL, "default").UpdateBoxSecret(context.Background(), "box-1", "secret-1", UpdateProjectSecretRequest{
		Value: &value,
	})
	require.NoError(t, err)
	require.Equal(t, "secret-1", view.SecretID)
}

func TestClientCreateBoxWithVolumes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)
		var req CreateBoxRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, StorageGeneration2, req.StorageGeneration)
		require.Equal(t, []VolumeConfig{{MountPath: "/state", StorageGeneration: StorageGeneration1, InitialPermissions: &VolumeInitialPermissions{UID: 1000, GID: 2000, Mode: "0700"}}, {MountPath: "/cache", SourceSnapID: "backup"}}, req.Volumes)
		writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "box-1", StorageGeneration: StorageGeneration2, Volumes: []VolumeView{{SnapID: "svolume01", MountPath: "/state", StorageGeneration: StorageGeneration1}, {SnapID: "svolume02", MountPath: "/cache"}}})
	}))
	defer server.Close()
	box, err := newProjectTestClient(t, server.URL, "default").CreateBox(t.Context(), CreateBoxRequest{
		SourceImageRef: "alpine", StorageGeneration: StorageGeneration2, Volumes: []VolumeConfig{{MountPath: "/state", StorageGeneration: StorageGeneration1, InitialPermissions: &VolumeInitialPermissions{UID: 1000, GID: 2000, Mode: "0700"}}, {MountPath: "/cache", SourceSnapID: "backup"}},
	})
	require.NoError(t, err)
	require.Equal(t, StorageGeneration2, box.StorageGeneration)
	require.Equal(t, StorageGeneration1, box.Volumes[0].StorageGeneration)
	require.Equal(t, "/state", box.Volumes[0].MountPath)
	require.Equal(t, "svolume01", box.Volumes[0].SnapID)
}

func TestClientCreateBoxOmitsDisabledVolumes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{}`, string(body))
		writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "box-1"})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")
	box, err := client.CreateBox(t.Context(), CreateBoxRequest{})
	require.NoError(t, err)
	require.Empty(t, box.Volumes)
	box, err = client.CreateBoxFromSharedSnap(t.Context(), "python-dev", CreateBoxFromSharedSnapRequest{})
	require.NoError(t, err)
	require.Empty(t, box.Volumes)
}

func TestClientCreateBoxFromSharedSnapUsesWorkspaceRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/sandbox/workspace/shared-snaps/python-dev/boxes", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)

		var req CreateBoxFromSharedSnapRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, []VolumeConfig{{MountPath: "/state", InitialPermissions: &VolumeInitialPermissions{Mode: "0000"}}, {MountPath: "/cache"}}, req.Volumes)
		require.Equal(t, "box-1", req.BoxID)
		require.Equal(t, "2c4g", req.DesiredShape)

		writeJSONResponse(t, w, http.StatusCreated, BoxView{
			Volumes:      []VolumeView{{SnapID: "svolume01", MountPath: "/state"}, {SnapID: "svolume02", MountPath: "/cache"}},
			BoxID:        "box-1",
			DesiredShape: "2c4g",
		})
	}))
	defer server.Close()

	view, err := newProjectTestClient(t, server.URL, "sandbox").CreateBoxFromSharedSnap(context.Background(), "python-dev", CreateBoxFromSharedSnapRequest{
		Volumes:      []VolumeConfig{{MountPath: "/state", InitialPermissions: &VolumeInitialPermissions{Mode: "0000"}}, {MountPath: "/cache"}},
		BoxID:        "box-1",
		DesiredShape: "2c4g",
	})
	require.NoError(t, err)
	require.Equal(t, "box-1", view.BoxID)
	require.Equal(t, "/state", view.Volumes[0].MountPath)
}

func TestClientCreatesBoxesWithEphemeralVolumes(t *testing.T) {
	volumes := []EphemeralVolume{
		{MountPath: "/cache", SizeGiB: 16, InitialPermissions: &VolumeInitialPermissions{UID: 1000, GID: 1000, Mode: "0700"}},
		{MountPath: "/build", SizeGiB: 1},
	}
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"desired_shape":"8c16g","ephemeral_volumes":[
			{"mount_path":"/cache","size_gib":16,"initial_permissions":{"uid":1000,"gid":1000,"mode":"0700"}},
			{"mount_path":"/build","size_gib":1}
		]}`, string(body))
		writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "box-1", EphemeralVolumes: volumes})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	box, err := client.CreateBox(t.Context(), CreateBoxRequest{DesiredShape: "8c16g", EphemeralVolumes: volumes})
	require.NoError(t, err)
	require.Equal(t, volumes, box.EphemeralVolumes)
	box, err = client.CreateBoxFromSharedSnap(t.Context(), "python-dev", CreateBoxFromSharedSnapRequest{DesiredShape: "8c16g", EphemeralVolumes: volumes})
	require.NoError(t, err)
	require.Equal(t, volumes, box.EphemeralVolumes)
	require.Equal(t, []string{
		"/projects/default/workspace/boxes",
		"/projects/default/workspace/shared-snaps/python-dev/boxes",
	}, paths)
}

func TestClientListExecsIncludesExtendedFilters(t *testing.T) {
	acceptedAfter := time.Unix(1_700_000_000, 123_456_789).UTC()
	acceptedBefore := time.Unix(1_700_000_000, 987_654_321).UTC()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/execs", r.URL.Path)
		require.Equal(t, "box-1", r.URL.Query().Get("box_id"))
		require.Equal(t, "running", r.URL.Query().Get("state"))
		require.Equal(t, "user-1", r.URL.Query().Get("creator"))
		require.Equal(t, acceptedAfter.Format(time.RFC3339Nano), r.URL.Query().Get("accepted_after"))
		require.Equal(t, acceptedBefore.Format(time.RFC3339Nano), r.URL.Query().Get("accepted_before"))
		require.Equal(t, "asc", r.URL.Query().Get("order"))
		require.Equal(t, "true", r.URL.Query().Get("paged"))
		require.Equal(t, "10", r.URL.Query().Get("limit"))
		require.Equal(t, "cursor-1", r.URL.Query().Get("cursor"))
		w.Header().Set("X-Run9-Next-Cursor", "cursor-2")
		writeJSONResponse(t, w, http.StatusOK, []ExecView{})
	}))
	defer server.Close()

	limit := 10
	result, err := newProjectTestClient(t, server.URL, "default").ListExecs(context.Background(), ListExecsRequest{
		BoxID:          "box-1",
		State:          "running",
		Creator:        "user-1",
		AcceptedAfter:  &acceptedAfter,
		AcceptedBefore: &acceptedBefore,
		Order:          "asc",
		Paged:          true,
		Limit:          &limit,
		Cursor:         "cursor-1",
	})
	require.NoError(t, err)
	require.Empty(t, result.Execs)
	require.Equal(t, "cursor-2", result.NextCursor)
}

func TestClientDownloadExecLogReturnsRawBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/execs/exec-1/log-download", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err := w.Write([]byte("line one\nline two\n"))
		require.NoError(t, err)
	}))
	defer server.Close()

	body, err := newProjectTestClient(t, server.URL, "default").DownloadExecLog(context.Background(), "exec-1")
	require.NoError(t, err)
	defer body.Close()

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Equal(t, "line one\nline two\n", string(data))
}

func TestClientListBoxesReturnsJSONErrorMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		require.NoError(t, json.NewEncoder(w).Encode(map[string]string{
			"error": "invalid state filter",
		}))
	}))
	defer server.Close()

	_, err := newProjectTestClient(t, server.URL, "default").ListBoxes(context.Background(), ListBoxesRequest{
		State: BoxState("broken"),
	})
	require.Error(t, err)

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	require.Equal(t, "invalid state filter", apiErr.Message)
}

func TestClientWhoAmIReturnsErrorOnEmptyResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/whoami", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(" \n\t "))
		require.NoError(t, err)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).WhoAmI(context.Background())
	require.EqualError(t, err, "portal api returned empty response body")
}

func TestClientForkSnapPostsToCanonicalEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/snaps/snap-1/fork", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)
		ak, sk, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "ak-1", ak)
		require.Equal(t, "sk-1", sk)
		writeJSONResponse(t, w, http.StatusCreated, SnapView{
			SnapID:      "snap-2",
			ParentChain: []string{"snap-1"},
		})
	}))
	defer server.Close()

	view, err := newProjectTestClient(t, server.URL, "default").ForkSnap(context.Background(), " snap-1 ")
	require.NoError(t, err)
	require.Equal(t, "snap-2", view.SnapID)
	require.Equal(t, []string{"snap-1"}, view.ParentChain)
}

func TestClientDownloadArchiveFallsBackToRawBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes/box-1/files/download", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		w.WriteHeader(http.StatusBadGateway)
		_, err := w.Write([]byte("gateway overloaded"))
		require.NoError(t, err)
	}))
	defer server.Close()

	_, err := newProjectTestClient(t, server.URL, "default").DownloadArchive(context.Background(), "box-1", "/work/result.txt")
	require.Error(t, err)

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
	require.Equal(t, "gateway overloaded", apiErr.Message)
}

func TestClientUploadArchivePreservesExplicitTarContentType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes/box-1/files/upload", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/work/result.txt", r.URL.Query().Get("box_abs_path"))
		require.Equal(t, "application/x-tar", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "tar-body", string(body))

		writeJSONResponse(t, w, http.StatusOK, RuntimeRequestView{
			RuntimeRequestID: "runtime-upload-1",
			State:            "prepared",
		})
	}))
	defer server.Close()

	view, err := newProjectTestClient(t, server.URL, "default").UploadArchive(context.Background(), "box-1", "/work/result.txt", bytes.NewBufferString("tar-body"))
	require.NoError(t, err)
	require.Equal(t, "runtime-upload-1", view.RuntimeRequestID)
	require.Equal(t, "prepared", view.State)
}

func TestClientStartExecStreamUsesRelayHandoffAndKeepsFinalExecIDHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/box-1/execs/stream":
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "application/x-ndjson", r.Header.Get("Accept"))
			require.Empty(t, r.Header.Get("X-Run9-Exec-Stream-Mode"))
			http.Redirect(w, r, "/foreground-relay/execs/ticket-1/exec-stream", http.StatusSeeOther)
		case "/foreground-relay/execs/ticket-1/exec-stream":
			require.Equal(t, http.MethodGet, r.Method)
			require.Equal(t, "application/x-ndjson", r.Header.Get("Accept"))
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("X-Run9-Exec-ID", "exec-redirected")
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "started"}))
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "exit", ExitCode: 0}))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	stream, err := newProjectTestClient(t, server.URL, "default").StartExecStream(context.Background(), "box-1", ExecRequest{
		Command: []string{"printf", "hello"},
	})
	require.NoError(t, err)
	require.Equal(t, "exec-redirected", stream.ExecID)
	defer stream.Close()

	started, err := stream.ReadEvent()
	require.NoError(t, err)
	require.Equal(t, "started", started.Type)

	exited, err := stream.ReadEvent()
	require.NoError(t, err)
	require.Equal(t, "exit", exited.Type)
	require.EqualValues(t, 0, exited.ExitCode)
}

func TestClientRunExecWritesOutputAndReturnsTerminalResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/box-1/execs/stream":
			require.Equal(t, http.MethodPost, r.Method)
			http.Redirect(w, r, "/foreground-relay/execs/ticket-1/exec-stream", http.StatusSeeOther)
		case "/foreground-relay/execs/ticket-1/exec-stream":
			require.Equal(t, http.MethodGet, r.Method)
			w.Header().Set("Content-Type", "application/x-ndjson")
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "started"}))
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "stdout", Data: []byte("hello\n")}))
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "stderr", Data: []byte("warn\n")}))
			require.NoError(t, json.NewEncoder(w).Encode(ExecStreamEvent{Type: "exit", ExitCode: 23}))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	result, err := newProjectTestClient(t, server.URL, "default").RunExec(context.Background(), "box-1", ExecRequest{
		Command: []string{"printf", "hello"},
	}, ExecOutputWriters{
		Stdout: &stdout,
		Stderr: &stderr,
	})
	require.NoError(t, err)
	require.Equal(t, "hello\n", stdout.String())
	require.Equal(t, "warn\n", stderr.String())
	require.Equal(t, ExecTerminalStatusExited, result.Status)
	require.NotNil(t, result.ExitCode)
	require.Equal(t, 23, *result.ExitCode)
}

func TestClientOpenExecAttachOverridesDefaultWebsocketHandshakeTimeout(t *testing.T) {
	oldTimeout := websocket.DefaultDialer.HandshakeTimeout
	websocket.DefaultDialer.HandshakeTimeout = time.Millisecond
	t.Cleanup(func() {
		websocket.DefaultDialer.HandshakeTimeout = oldTimeout
	})

	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/foreground-relay/execs/ticket-1/exec-attach", r.URL.Path)
		time.Sleep(50 * time.Millisecond)
		conn, err := upgrader.Upgrade(w, r, nil)
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	}))
	defer server.Close()

	socket, err := newTestClient(t, server.URL).OpenExecAttach(context.Background(), "/foreground-relay/execs/ticket-1/exec-attach")
	require.NoError(t, err)
	require.NoError(t, socket.Close())
}

func TestClientOpenExecAttachResolvesRelativePathAgainstBaseURL(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/foreground-relay/execs/ticket-1/exec-attach", r.URL.Path)
		conn, err := upgrader.Upgrade(w, r, nil)
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	}))
	defer server.Close()

	socket, err := newTestClient(t, server.URL).OpenExecAttach(context.Background(), "foreground-relay/execs/ticket-1/exec-attach")
	require.NoError(t, err)
	require.NoError(t, socket.Close())
}

func TestClientOpenExecAttachReturnsJSONHandshakeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/foreground-relay/execs/ticket-1/exec-attach", r.URL.Path)
		writeJSONResponse(t, w, http.StatusUnauthorized, map[string]string{
			"error": "invalid API key",
		})
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).OpenExecAttach(context.Background(), "/foreground-relay/execs/ticket-1/exec-attach")
	require.Error(t, err)

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	require.Equal(t, "invalid API key", apiErr.Message)
}

func newTestClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	client, err := NewClient(endpoint, Credentials{
		AK: "ak-1",
		SK: "sk-1",
	})
	require.NoError(t, err)
	return client
}

func newProjectTestClient(t *testing.T, endpoint string, projectCID string) *Client {
	t.Helper()
	return newTestClient(t, endpoint).WithProject(projectCID)
}

func writeJSONResponse(t *testing.T, w http.ResponseWriter, status int, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	require.NoError(t, json.NewEncoder(w).Encode(value))
}

func TestClientListOutboundIPsSendsFiltersAndDecodesGroups(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/outbound-ips", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "acme", r.URL.Query().Get("label_value"))
		require.Equal(t, "10", r.URL.Query().Get("limit"))
		require.Equal(t, "c1", r.URL.Query().Get("cursor"))
		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `{"available":true,"slots":3,"label":"tenant","addresses":[{"address":"52.0.0.1","slot":0,"label_values":1,"unlabeled":true},{"address":"52.0.0.3","slot":2,"affinity_boxes":4}],"groups":[{"boxes":2,"address":"52.0.0.1"},{"label_value":"acme","address":"52.0.0.1","boxes":1}],"next_cursor":"c2"}`)
		require.NoError(t, err)
	}))
	defer server.Close()

	ips, err := newProjectTestClient(t, server.URL, "default").ListOutboundIPs(context.Background(), ListOutboundIPsRequest{LabelValue: "acme", Limit: 10, Cursor: "c1"})
	require.NoError(t, err)
	require.True(t, ips.Available)
	require.Equal(t, 3, ips.Slots)
	require.Equal(t, []OutboundIPAddress{
		{Address: "52.0.0.1", Slot: 0, LabelValues: 1, Unlabeled: true},
		{Address: "52.0.0.3", Slot: 2, AffinityBoxes: 4},
	}, ips.Addresses)
	require.Len(t, ips.Groups, 2)
	require.Nil(t, ips.Groups[0].LabelValue)
	require.Equal(t, "acme", *ips.Groups[1].LabelValue)
	require.Equal(t, "c2", ips.NextCursor)
}

func TestClientListAPIKeysDecodesLastUsedOnlyForUsedKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api-keys", r.URL.Path)
		require.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `[{"api_key_id":"key-used","ak":"ak-used","last_used_at":"2026-12-11T10:20:00Z"},{"api_key_id":"key-new","ak":"ak-new"}]`)
		require.NoError(t, err)
	}))
	defer server.Close()

	keys, err := newTestClient(t, server.URL).ListAPIKeys(context.Background())
	require.NoError(t, err)
	require.Len(t, keys, 2)
	require.Equal(t, time.Date(2026, 12, 11, 10, 20, 0, 0, time.UTC), keys[0].LastUsedAt.UTC())
	require.Nil(t, keys[1].LastUsedAt)
}

func TestClientDecodesBoxRuntimeCPUOnlyWhenTheHostMeasuredIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var err error
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/box-a":
			_, err = io.WriteString(w, `{"box_id":"box-a","current_runtime_cpu":{"instance_id":"cid-a","usage_seconds":2.5,"measured_at":"2026-11-15T10:00:00.123Z"}}`)
		case "/projects/default/workspace/boxes":
			_, err = io.WriteString(w, `[{"box_id":"box-a","current_runtime_cpu":{"instance_id":"cid-a","usage_seconds":2.5,"measured_at":"2026-11-15T10:00:00.123Z"}},{"box_id":"box-stopped"}]`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		require.NoError(t, err)
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")
	want := &BoxRuntimeCPU{InstanceID: "cid-a", UsageSeconds: 2.5, MeasuredAt: time.Date(2026, 11, 15, 10, 0, 0, 123_000_000, time.UTC)}

	box, err := client.GetBox(context.Background(), "box-a")
	require.NoError(t, err)
	require.Equal(t, want, box.CurrentRuntimeCPU)

	boxes, err := client.ListBoxes(context.Background(), ListBoxesRequest{})
	require.NoError(t, err)
	require.Len(t, boxes, 2)
	require.Equal(t, want, boxes[0].CurrentRuntimeCPU)
	require.Nil(t, boxes[1].CurrentRuntimeCPU)
}

func TestClientUpdateProjectCanClearOutboundIPLabel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"outbound_ip_label":""}`, string(body))
		writeJSONResponse(t, w, http.StatusOK, ProjectView{ProjectID: "p1", ProjectCID: "default"})
	}))
	defer server.Close()

	empty := ""
	view, err := newProjectTestClient(t, server.URL, "default").UpdateProject(context.Background(), UpdateProjectRequest{OutboundIPLabel: &empty})
	require.NoError(t, err)
	require.Empty(t, view.OutboundIPLabel)
}

func TestClientSetsAndClearsOutboundIPAffinity(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		bodies = append(bodies, string(body))
		status := http.StatusOK
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, err = io.WriteString(w, `{"box_id":"box-a","outbound_ip_affinity":2,"outbound_ip":"52.0.0.3"}`)
		require.NoError(t, err)
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	slot := 2
	box, err := client.CreateBox(context.Background(), CreateBoxRequest{OutboundIPAffinity: &slot})
	require.NoError(t, err)
	require.Equal(t, 2, *box.OutboundIPAffinity)
	require.Equal(t, "52.0.0.3", box.OutboundIP)

	clear := ClearOutboundIPAffinity
	_, err = client.UpdateBox(context.Background(), "box-a", UpdateBoxRequest{OutboundIPAffinity: &clear})
	require.NoError(t, err)

	require.JSONEq(t, `{"outbound_ip_affinity":2}`, bodies[0])
	require.JSONEq(t, `{"outbound_ip_affinity":-1}`, bodies[1])
}

func TestClientReportsEveryFailureStatusAsAPIError(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusConflict, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"source is settling"}`))
		}))
		_, err := newProjectTestClient(t, server.URL, "default").CreateBox(context.Background(), CreateBoxRequest{})
		server.Close()

		var apiErr *Error
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, status, apiErr.StatusCode)
		require.Equal(t, "source is settling", apiErr.Message)
	}
}

func TestClientReportsTheErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"box_id \"b1\" already exists","code":"box_create_in_progress"}`))
	}))
	defer server.Close()
	_, err := newProjectTestClient(t, server.URL, "default").CreateBox(context.Background(), CreateBoxRequest{BoxID: "b1"})

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusConflict, apiErr.StatusCode)
	require.Equal(t, ErrorCodeBoxCreateInProgress, apiErr.Code)
	require.Equal(t, `box_id "b1" already exists`, apiErr.Message)
}

func TestClientReportsEverySourceSnapInError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"source snaps \"s1\", \"s2\" are in error","code":"snap_error","snap_ids":["s1","s2"]}`))
	}))
	defer server.Close()
	_, err := newProjectTestClient(t, server.URL, "default").CreateBox(context.Background(), CreateBoxRequest{SourceSnapID: "s1"})

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, ErrorCodeSnapError, apiErr.Code)
	require.Equal(t, []string{"s1", "s2"}, apiErr.SnapIDs)
}

func TestClientAsksForCheckpointRestore(t *testing.T) {
	savedAt := time.Date(2026, 11, 9, 7, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, true, body["restore_from_checkpoint"])
		switch r.URL.Path {
		case "/projects/default/workspace/boxes":
			writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "new-box", BoxSnapRestoredFromCheckpointAt: &savedAt})
		case "/projects/default/workspace/snaps/sroot/fork":
			writeJSONResponse(t, w, http.StatusCreated, SnapView{SnapID: "sfork", RestoredFromCheckpointAt: &savedAt})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	box, err := client.CreateBox(t.Context(), CreateBoxRequest{SourceSnapID: "sroot", RestoreFromCheckpoint: true})
	require.NoError(t, err)
	require.Equal(t, savedAt, *box.BoxSnapRestoredFromCheckpointAt)
	snap, err := client.ForkSnapWithOptions(t.Context(), "sroot", ForkSnapRequest{RestoreFromCheckpoint: true})
	require.NoError(t, err)
	require.Equal(t, savedAt, *snap.RestoredFromCheckpointAt)
}

func TestClientAsksToPreferTheSourceHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "/projects/default/workspace/boxes", r.URL.Path)
		require.JSONEq(t, `{"source_snap_id":"sroot","desired_shape":"4c8g","prefer_source_host":true}`, string(body))
		writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "fork"})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	box, err := client.CreateBox(t.Context(), CreateBoxRequest{SourceSnapID: "sroot", DesiredShape: "4c8g", PreferSourceHost: true})
	require.NoError(t, err)
	require.Equal(t, "fork", box.BoxID)
}

func TestClientCreatesAnInterruptibleBox(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "/projects/default/workspace/boxes", r.URL.Path)
		require.JSONEq(t, `{"desired_shape":"8c16g","interruptible":true}`, string(body))
		writeJSONResponse(t, w, http.StatusCreated, BoxView{BoxID: "spare"})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	box, err := client.CreateBox(t.Context(), CreateBoxRequest{DesiredShape: "8c16g", Interruptible: true})
	require.NoError(t, err)
	require.Equal(t, "spare", box.BoxID)
}

func TestClientMakesABoxNoLongerInterruptible(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "PATCH /projects/default/workspace/boxes/box-a", r.Method+" "+r.URL.Path)
		require.JSONEq(t, `{"interruptible":false}`, string(body))
		writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "box-a"})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	interruptible := false
	box, err := client.UpdateBox(t.Context(), "box-a", UpdateBoxRequest{Interruptible: &interruptible})
	require.NoError(t, err)
	require.False(t, box.Interruptible)
}

func TestClientReportsRestoredVolumesAndErrorSnaps(t *testing.T) {
	savedAt := time.Date(2026, 11, 9, 7, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/new-box":
			writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "new-box", Volumes: []VolumeView{{SnapID: "svolume01", MountPath: "/state", RestoredFromCheckpointAt: &savedAt}}})
		case "/projects/default/workspace/boxes/old-box":
			writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "old-box", State: "error", ErrorSnapIDs: []string{"sroot", "svolume00"}})
		case "/projects/default/workspace/snaps/svolume01":
			writeJSONResponse(t, w, http.StatusOK, SnapView{SnapID: "svolume01", RestoredFromCheckpointAt: &savedAt})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	restored, err := client.GetBox(t.Context(), "new-box")
	require.NoError(t, err)
	require.Equal(t, savedAt, *restored.Volumes[0].RestoredFromCheckpointAt)
	broken, err := client.GetBox(t.Context(), "old-box")
	require.NoError(t, err)
	require.Equal(t, []string{"sroot", "svolume00"}, broken.ErrorSnapIDs)
	snap, err := client.GetSnap(t.Context(), "svolume01")
	require.NoError(t, err)
	require.Equal(t, savedAt, *snap.RestoredFromCheckpointAt)
}

func TestExecViewErrorSnapIDs(t *testing.T) {
	var view ExecView
	require.NoError(t, json.Unmarshal([]byte(`{"state":"error","diagnostics":{"failure_code":"snap_error","snap_ids":["sroot","svolume00"]}}`), &view))
	require.Equal(t, []string{"sroot", "svolume00"}, view.ErrorSnapIDs())

	var other ExecView
	require.NoError(t, json.Unmarshal([]byte(`{"state":"error","diagnostics":{"failure_code":"PRECONDITION_FAILED"}}`), &other))
	require.Nil(t, other.ErrorSnapIDs())
}

func TestClientReportsAProxyFailurePageAsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>bad gateway</html>"))
	}))
	defer server.Close()
	_, err := newProjectTestClient(t, server.URL, "default").CreateBox(context.Background(), CreateBoxRequest{})

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
}

func TestClientSendsItsVersion(t *testing.T) {
	var userAgents []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgents = append(userAgents, r.UserAgent())
		writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "box-a"})
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	_, err := client.GetBox(t.Context(), "box-a")
	require.NoError(t, err)
	require.NoError(t, client.doWorkspace(t.Context(), http.MethodGet, "/boxes/box-a", requestOptions{}))

	require.Equal(t, []string{"run9-sdk-go/devel", "run9-sdk-go/devel"}, userAgents)
}
