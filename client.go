package run9

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-openapi/runtime"
	genclient "github.com/sys9-ai/run9-sdk-go/internal/generated/client"
	"github.com/sys9-ai/run9-sdk-go/internal/generated/client/boxes"
	"github.com/sys9-ai/run9-sdk-go/internal/generated/client/execs"
	"github.com/sys9-ai/run9-sdk-go/internal/generated/client/org_access"
	"github.com/sys9-ai/run9-sdk-go/internal/generated/client/snaps"
	genmodels "github.com/sys9-ai/run9-sdk-go/internal/generated/models"
)

type errorPayload struct {
	Error   string   `json:"error"`
	Code    string   `json:"code"`
	SnapIDs []string `json:"snap_ids"`
}

// Credentials are the org-scoped API key credentials used by run9 clients.
type Credentials struct {
	// AK is the access-key identifier.
	AK string
	// SK is the secret-key value paired with AK.
	SK string
}

// Error represents one run9 control-plane request failure.
type Error struct {
	// StatusCode is the HTTP status returned by the control plane.
	StatusCode int
	// Message is the structured control-plane error message when one is available.
	// It is meant for people; branch on Code instead of parsing it.
	Message string
	// Code is a stable name for a refusal callers need to tell apart from
	// others with the same StatusCode. It is empty for most errors.
	Code string
	// SnapIDs names every Snap the refusal is about; for ErrorCodeSnapError,
	// every source Snap in error.
	SnapIDs []string
}

// Codes reported in Error.Code.
const (
	// ErrorCodeBoxAlreadyExists means a Box with the requested box_id exists.
	// box_id is unique per org, so the Box may be in another project.
	ErrorCodeBoxAlreadyExists = "box_already_exists"
	// ErrorCodeBoxCreateInProgress means an earlier create of the requested
	// box_id has not settled yet; the same create may succeed later.
	ErrorCodeBoxCreateInProgress = "box_create_in_progress"
	// ErrorCodeBoxSecurityFrozen means Run9's operators locked the Box: its data
	// is kept, but it cannot start, be read or be forked. Retrying fails until
	// they unlock it. Such a Box is in BoxState "security-frozen" and can still
	// be deleted.
	ErrorCodeBoxSecurityFrozen = "box_security_frozen"
	// ErrorCodeSourceSnapUnavailable means a source Snap (a Box's root or
	// volume source, a fork or shared snap publish source) was deleted, so it
	// cannot be used; retrying will not succeed.
	ErrorCodeSourceSnapUnavailable = "source_snap_unavailable"
	// ErrorCodeSnapError means the storage of source Snaps ended in error;
	// Error.SnapIDs names every one. Retrying the same request fails. To copy
	// such a Snap's last durable checkpoint instead, the caller must ask for it
	// with CreateBoxRequest.RestoreFromCheckpoint or
	// ForkSnapRequest.RestoreFromCheckpoint. The runtime must verify the
	// source writer has lost ownership. The same code is an
	// ExecView failure code; see ExecView.ErrorSnapIDs.
	ErrorCodeSnapError = "snap_error"
	// ErrorCodePrivateNetworkGatewayNotConfigured means the deployment has no
	// private network gateway, so CreatePrivateNetwork cannot add a network.
	ErrorCodePrivateNetworkGatewayNotConfigured = "private_network_gateway_not_configured"
)

// Error returns the control-plane message when present.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("portal api request failed with status %d", e.StatusCode)
}

// Client is the public run9 control-plane HTTP client.
type Client struct {
	baseURL    string
	creds      Credentials
	http       *http.Client
	portal     *genclient.Run9Portal
	auth       runtime.ClientAuthInfoWriter
	projectCID string
}

type requestOptions struct {
	query   map[string]string
	headers map[string]string
	body    any
	result  any
}

// NewClient creates one authenticated run9 control-plane HTTP client rooted at the given endpoint.
func NewClient(endpoint string, creds Credentials) (*Client, error) {
	baseURL, err := normalizeEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(creds.AK) == "" {
		return nil, errors.New("missing run9 access key")
	}
	if strings.TrimSpace(creds.SK) == "" {
		return nil, errors.New("missing run9 secret key")
	}
	httpClient := &http.Client{Transport: versionTransport{next: http.DefaultTransport}}
	trimmedCreds := Credentials{
		AK: strings.TrimSpace(creds.AK),
		SK: strings.TrimSpace(creds.SK),
	}
	portal, auth, err := newGeneratedPortal(baseURL, trimmedCreds)
	if err != nil {
		return nil, err
	}
	return &Client{
		// Long-running control requests and streams must be bounded by caller contexts,
		// not by a shorter transport timeout inside the shared HTTP client.
		baseURL: baseURL,
		creds:   trimmedCreds,
		http:    httpClient,
		portal:  portal,
		auth:    auth,
	}, nil
}

// WithProject returns a shallow client clone pinned to one project CID.
func (c *Client) WithProject(projectCID string) *Client {
	if c == nil {
		return nil
	}
	clone := *c
	clone.projectCID = strings.TrimSpace(projectCID)
	return &clone
}

// WhoAmI loads the current authenticated user and organization identity.
func (c *Client) WhoAmI(ctx context.Context) (CurrentOrgIdentityView, error) {
	return generatedResult[CurrentOrgIdentityView](c.portal.OrgAccess.WhoamiContext(ctx, &org_access.WhoamiParams{}, c.auth))
}

// CreateBox creates one project-scoped box with its own root Snap.
// A source Snap may belong to a healthy running Box; that Box pauses briefly
// for capture and continues while the new root Snap prepares.
func (c *Client) CreateBox(ctx context.Context, req CreateBoxRequest) (BoxView, error) {
	payload, err := remarshalJSON[*genmodels.CreateBoxPayload](req)
	if err != nil {
		return BoxView{}, err
	}

	return projectGeneratedResult[BoxView](c, func(projectCID string) (any, error) {
		return c.portal.Boxes.CreateBoxContext(ctx, &boxes.CreateBoxParams{
			ProjectCid: projectCID,
			Request:    payload,
		}, c.auth)
	})
}

// ListBoxes lists project-scoped boxes with optional creator, label, and state filters.
func (c *Client) ListBoxes(ctx context.Context, req ListBoxesRequest) ([]BoxView, error) {
	return projectGeneratedResult[[]BoxView](c, func(projectCID string) (any, error) {
		params := &boxes.ListBoxesParams{
			ProjectCid: projectCID,
		}
		if value := strings.TrimSpace(req.Creator); value != "" {
			params.Creator = &value
		}
		if value := strings.TrimSpace(req.Label); value != "" {
			params.Label = &value
		}
		if value := strings.TrimSpace(string(req.State)); value != "" {
			params.State = &value
		}
		return c.portal.Boxes.ListBoxesContext(ctx, params, c.auth)
	})
}

// GetBox loads one project-scoped box by ID.
func (c *Client) GetBox(ctx context.Context, boxID string) (BoxView, error) {
	return projectGeneratedResult[BoxView](c, func(projectCID string) (any, error) {
		return c.portal.Boxes.GetBoxContext(ctx, &boxes.GetBoxParams{
			ID:         strings.TrimSpace(boxID),
			ProjectCid: projectCID,
		}, c.auth)
	})
}

// CreateBoxFileAccessURL returns a file access URL that reads only the part of a
// box req names, whether the box runs or not. It can go to someone who may read
// that part and nothing else, who opens it with [OpenFileSystem]. Like every
// file access URL it lasts an hour and cannot be revoked before.
func (c *Client) CreateBoxFileAccessURL(ctx context.Context, boxID string, req BoxFileAccessRequest) (string, error) {
	view, err := projectGeneratedResult[genmodels.APIBoxFileAccessURLView](c, func(projectCID string) (any, error) {
		return c.portal.Boxes.CreateBoxFileAccessURLContext(ctx, &boxes.CreateBoxFileAccessURLParams{
			ID:         strings.TrimSpace(boxID),
			ProjectCid: projectCID,
			Request:    &genmodels.CreateBoxFileAccessURLPayload{Folder: req.Folder, Deny: req.Deny},
		}, c.auth)
	})
	return view.FileAccessURL, err
}

// StopBox requests a graceful stop for one box.
// It finalizes and retains the Attached Snap and all Volumes for subsequent execution.
func (c *Client) StopBox(ctx context.Context, boxID string) (BoxView, error) {
	return projectGeneratedResult[BoxView](c, func(projectCID string) (any, error) {
		return c.portal.Boxes.StopBoxContext(ctx, &boxes.StopBoxParams{
			ID:         strings.TrimSpace(boxID),
			ProjectCid: projectCID,
		}, c.auth)
	})
}

// DeleteBox deletes one box.
// It also deletes the Attached Snap and all Volumes. Detached Snaps previously
// forked from them survive. Use StopBox to retain data while releasing compute.
func (c *Client) DeleteBox(ctx context.Context, boxID string) (BoxView, error) {
	return projectGeneratedResult[BoxView](c, func(projectCID string) (any, error) {
		return c.portal.Boxes.DeleteBoxContext(ctx, &boxes.DeleteBoxParams{
			ID:         strings.TrimSpace(boxID),
			ProjectCid: projectCID,
		}, c.auth)
	})
}

// ImportSnap imports a snap from an image reference into the current project.
func (c *Client) ImportSnap(ctx context.Context, req ImportSnapRequest) (SnapView, error) {
	payload, err := remarshalJSON[*genmodels.ImportSnapPayload](req)
	if err != nil {
		return SnapView{}, err
	}

	return projectGeneratedResult[SnapView](c, func(projectCID string) (any, error) {
		return c.portal.Snaps.ImportSnapContext(ctx, &snaps.ImportSnapParams{
			ProjectCid: projectCID,
			Request:    payload,
		}, c.auth)
	})
}

// ListSnaps lists project-scoped snaps with optional attachment and label filters.
func (c *Client) ListSnaps(ctx context.Context, req ListSnapsRequest) ([]SnapView, error) {
	return projectGeneratedResult[[]SnapView](c, func(projectCID string) (any, error) {
		params := &snaps.ListSnapsParams{ProjectCid: projectCID, Attached: req.Attached}
		for key, value := range req.Labels {
			params.Label = append(params.Label, key+"="+value)
		}
		return c.portal.Snaps.ListSnapsContext(ctx, params, c.auth)
	})
}

// GetSnap loads one project-scoped snap by ID.
func (c *Client) GetSnap(ctx context.Context, snapID string) (SnapView, error) {
	return projectGeneratedResult[SnapView](c, func(projectCID string) (any, error) {
		return c.portal.Snaps.GetSnapContext(ctx, &snaps.GetSnapParams{
			ProjectCid: projectCID,
			ID:         strings.TrimSpace(snapID),
		}, c.auth)
	})
}

// ForkSnap creates an independent detached Snap from the selected Snap's contents.
// Source labels are not inherited; use ForkSnapWithOptions to assign new labels.
// A healthy running source Box pauses briefly, then resumes its existing processes.
// The call waits until the new Snap is ready; ctx bounds the entire request.
// Only the selected filesystem is captured, excluding other mounts, mount
// configuration, VM memory, and application-private buffers. Application-level
// transactions are not guaranteed, and the parent's lifecycle hooks do not run.
func (c *Client) ForkSnap(ctx context.Context, snapID string) (SnapView, error) {
	return c.ForkSnapWithOptions(ctx, snapID, ForkSnapRequest{})
}

// DeleteSnap deletes one snap.
func (c *Client) DeleteSnap(ctx context.Context, snapID string) (SnapView, error) {
	return projectGeneratedResult[SnapView](c, func(projectCID string) (any, error) {
		return c.portal.Snaps.DeleteSnapContext(ctx, &snaps.DeleteSnapParams{
			ProjectCid: projectCID,
			ID:         strings.TrimSpace(snapID),
		}, c.auth)
	})
}

var errForegroundExecIdleLease = errors.New("idle lease is only supported for background exec")

// StartExecStream starts a streaming exec and returns one event reader.
func (c *Client) StartExecStream(ctx context.Context, boxID string, req ExecRequest) (*ExecStream, error) {
	if req.IdleLease != 0 {
		return nil, errForegroundExecIdleLease
	}
	cleanBoxID := strings.TrimSpace(boxID)
	resp, err := c.doWorkspaceRaw(ctx, http.MethodPost, "/boxes/"+url.PathEscape(cleanBoxID)+"/execs/stream", requestOptions{
		body: req,
		headers: map[string]string{
			"Accept": "application/x-ndjson",
		},
	})
	if err != nil {
		return nil, err
	}
	return newExecStream(strings.TrimSpace(resp.Header.Get("X-Run9-Exec-ID")), resp.Body), nil
}

// RunExec starts one foreground exec, pumps its output, and returns the terminal result.
func (c *Client) RunExec(ctx context.Context, boxID string, req ExecRequest, writers ExecOutputWriters) (ExecTerminalResult, error) {
	stream, err := c.StartExecStream(ctx, boxID, req)
	if err != nil {
		return ExecTerminalResult{}, err
	}
	defer stream.Close()

	return stream.Pump(ctx, writers)
}

// StartExec starts one foreground exec and returns its initial view.
func (c *Client) StartExec(ctx context.Context, boxID string, req ExecRequest) (ExecView, error) {
	if req.IdleLease != 0 {
		return ExecView{}, errForegroundExecIdleLease
	}
	payload, err := remarshalJSON[*genmodels.ExecBoxPayload](req)
	if err != nil {
		return ExecView{}, err
	}

	return projectGeneratedResult[ExecView](c, func(projectCID string) (any, error) {
		return c.portal.Execs.ExecBoxContext(ctx, &execs.ExecBoxParams{
			ID:         strings.TrimSpace(boxID),
			ProjectCid: projectCID,
			Request:    payload,
		}, c.auth)
	})
}

// UploadArchive uploads one tar archive into a box path.
func (c *Client) UploadArchive(ctx context.Context, boxID string, boxAbsPath string, source io.Reader) (RuntimeRequestView, error) {
	var view RuntimeRequestView
	err := c.doWorkspace(ctx, http.MethodPost, "/boxes/"+url.PathEscape(strings.TrimSpace(boxID))+"/files/upload", requestOptions{
		query:   map[string]string{"box_abs_path": strings.TrimSpace(boxAbsPath)},
		headers: map[string]string{"Content-Type": "application/x-tar"},
		body:    source,
		result:  &view,
	})
	return view, err
}

// DownloadArchive downloads one box path as a tar archive. Read the returned
// reader through EOF to verify completion, then close it.
func (c *Client) DownloadArchive(ctx context.Context, boxID string, boxAbsPath string) (*ArchiveReader, error) {
	resp, err := c.doWorkspaceRaw(ctx, http.MethodGet, "/boxes/"+url.PathEscape(strings.TrimSpace(boxID))+"/files/download", requestOptions{
		query: map[string]string{
			"archive":      "tar",
			"box_abs_path": strings.TrimSpace(boxAbsPath),
		},
	})
	if err != nil {
		return nil, err
	}
	return &ArchiveReader{response: resp}, nil
}

func (c *Client) do(ctx context.Context, method string, path string, options requestOptions) error {
	resp, err := c.doRaw(ctx, method, path, options)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if options.result == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return errEmptyResponseBody
	}
	return json.Unmarshal(data, options.result)
}

func (c *Client) doRaw(ctx context.Context, method string, path string, options requestOptions) (*http.Response, error) {
	req, err := c.newRequest(ctx, method, path, options)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, responseError(resp)
	}
	return resp, nil
}

func (c *Client) newRequest(ctx context.Context, method string, path string, options requestOptions) (*http.Request, error) {
	targetURL, err := requestURL(c.baseURL, path, options.query)
	if err != nil {
		return nil, err
	}
	body, err := requestBody(options.body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.creds.AK, c.creds.SK)
	req.Header.Set("Accept", "application/json")
	for key, value := range options.headers {
		req.Header.Set(key, value)
	}
	if strings.TrimSpace(req.Header.Get("Content-Type")) == "" && options.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (c *Client) doWorkspace(ctx context.Context, method string, path string, options requestOptions) error {
	workspacePath, err := c.workspacePath(path)
	if err != nil {
		return err
	}
	return c.do(ctx, method, workspacePath, options)
}

func (c *Client) doWorkspaceRaw(ctx context.Context, method string, path string, options requestOptions) (*http.Response, error) {
	workspacePath, err := c.workspacePath(path)
	if err != nil {
		return nil, err
	}
	return c.doRaw(ctx, method, workspacePath, options)
}

func requestURL(baseURL string, path string, query map[string]string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + path
	values := parsed.Query()
	for key, value := range query {
		values.Set(key, value)
	}
	parsed.RawQuery = values.Encode()
	parsed.Fragment = ""
	return parsed.String(), nil
}

func (c *Client) workspacePath(path string) (string, error) {
	cleanPath := "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
	projectCID, err := c.requireProjectCID()
	if err != nil {
		return "", err
	}
	return "/projects/" + url.PathEscape(projectCID) + "/workspace" + cleanPath, nil
}

func requestBody(body any) (io.Reader, error) {
	switch value := body.(type) {
	case nil:
		return nil, nil
	case io.Reader:
		return value, nil
	case []byte:
		return bytes.NewReader(value), nil
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(payload), nil
}

// maxErrorBodyBytes bounds a failure body, which may be a proxy's page.
const maxErrorBodyBytes = 64 << 10

func responseError(resp *http.Response) error {
	if resp == nil {
		return &Error{Message: "request failed"}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	if err != nil {
		return &Error{StatusCode: resp.StatusCode, Message: err.Error()}
	}
	return responseBodyError(resp.StatusCode, resp.Status, data)
}

func responseBodyError(statusCode int, status string, body []byte) error {
	var payload errorPayload
	if len(body) > 0 && json.Unmarshal(body, &payload) == nil && strings.TrimSpace(payload.Error) != "" {
		return &Error{StatusCode: statusCode, Message: strings.TrimSpace(payload.Error), Code: payload.Code, SnapIDs: payload.SnapIDs}
	}

	message := strings.TrimSpace(string(body))
	if message == "" {
		message = strings.TrimSpace(status)
	}
	return &Error{StatusCode: statusCode, Message: message}
}

func normalizeEndpoint(endpoint string) (string, error) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return "", errors.New("missing run9 endpoint")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("parse endpoint: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid endpoint: %q", endpoint)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("invalid endpoint: must not contain query or fragment: %q", endpoint)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}
