package run9

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientCreatePrivateNetworkSendsTailscaleConfigAndDecodesStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/private-networks", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"name":"corp","type":"tailscale","tailscale":{"oauth_client_secret":"tskey-client-k1","tags":["tag:run9"]},"box_label":{"key":"team","value":"web"},"priority":10}`, string(body))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, err = io.WriteString(w, `{"private_network_id":"pnet1","project_id":"p1","name":"corp","hostname":"corp","type":"tailscale","tailscale":{"tags":["tag:run9"]},"box_label":{"key":"team","value":"web"},"priority":10,"status":{"state":"connected","hostname":"corp.example.ts.net","dns_domains":["example.ts.net"],"routes":["100.64.0.0/10"],"updated_at":"2026-11-17T10:00:00Z"}}`)
		require.NoError(t, err)
	}))
	defer server.Close()

	view, err := newProjectTestClient(t, server.URL, "default").CreatePrivateNetwork(context.Background(), CreatePrivateNetworkRequest{
		Name: "corp",
		Type: PrivateNetworkTypeTailscale,
		Tailscale: CreatePrivateNetworkTailscaleRequest{
			OAuthClientSecret: "tskey-client-k1",
			Tags:              []string{"tag:run9"},
		},
		BoxLabel: &BoxLabel{Key: "team", Value: "web"},
		Priority: 10,
	})
	require.NoError(t, err)
	reportedAt := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	require.Equal(t, PrivateNetworkView{
		PrivateNetworkID: "pnet1",
		ProjectID:        "p1",
		Name:             "corp",
		Hostname:         "corp",
		Type:             PrivateNetworkTypeTailscale,
		Tailscale:        PrivateNetworkTailscaleView{Tags: []string{"tag:run9"}},
		BoxLabel:         &BoxLabel{Key: "team", Value: "web"},
		Priority:         10,
		Status: PrivateNetworkStatusView{
			State:      PrivateNetworkStateConnected,
			Hostname:   "corp.example.ts.net",
			DNSDomains: []string{"example.ts.net"},
			Routes:     []string{"100.64.0.0/10"},
			UpdatedAt:  &reportedAt,
		},
	}, view)
}

func TestClientCreatesAFeiLianNetworkAndRequestsItsSignIn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		switch r.URL.Path {
		case "/projects/default/private-networks":
			require.Equal(t, http.MethodPost, r.Method)
			require.JSONEq(t, `{"name":"example-corp","type":"feilian","tailscale":{"tags":null},"feilian":{"enterprise_code":"example-corp"}}`, string(body))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, err = io.WriteString(w, `{"private_network_id":"pnet1","name":"example-corp","type":"feilian","tailscale":{"tags":[]},"feilian":{"enterprise_code":"example-corp"},"status":{"state":"needs_sign_in","dns_domains":[],"routes":[]}}`)
			require.NoError(t, err)
		case "/projects/default/private-networks/pnet1/sign-in":
			require.Equal(t, http.MethodPost, r.Method)
			w.Header().Set("Content-Type", "application/json")
			_, err = io.WriteString(w, `{"private_network_id":"pnet1","type":"feilian","tailscale":{"tags":[]},"feilian":{"enterprise_code":"example-corp"},"status":{"state":"needs_sign_in","dns_domains":[],"routes":[],"sign_in":{"url":"https://applink.feishu.cn/x","expires_at":"2026-12-06T05:00:00Z"}}}`)
			require.NoError(t, err)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	created, err := client.CreatePrivateNetwork(context.Background(), CreatePrivateNetworkRequest{
		Name:    "example-corp",
		Type:    PrivateNetworkTypeFeiLian,
		FeiLian: &CreatePrivateNetworkFeiLianRequest{EnterpriseCode: "example-corp"},
	})
	require.NoError(t, err)
	require.Equal(t, &PrivateNetworkFeiLianView{EnterpriseCode: "example-corp"}, created.FeiLian)
	require.Equal(t, PrivateNetworkStateNeedsSignIn, created.Status.State)

	view, err := client.RequestPrivateNetworkSignIn(context.Background(), "pnet1")
	require.NoError(t, err)
	require.Equal(t, &PrivateNetworkSignIn{URL: "https://applink.feishu.cn/x", ExpiresAt: time.Date(2026, 12, 6, 5, 0, 0, 0, time.UTC)}, view.Status.SignIn)
}

func TestClientUpdatePrivateNetworkSendsOnlyTheSetFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/private-networks/pnet1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"tailscale":{"oauth_client_secret":"tskey-client-k2"}}`, string(body))

		writeJSONResponse(t, w, http.StatusOK, PrivateNetworkView{PrivateNetworkID: "pnet1"})
	}))
	defer server.Close()

	secret := "tskey-client-k2"
	view, err := newProjectTestClient(t, server.URL, "default").UpdatePrivateNetwork(context.Background(), "pnet1", UpdatePrivateNetworkRequest{
		Tailscale: &UpdatePrivateNetworkTailscaleRequest{OAuthClientSecret: &secret},
	})
	require.NoError(t, err)
	require.Equal(t, "pnet1", view.PrivateNetworkID)
}

func TestClientListGetAndDeletePrivateNetworks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /projects/default/private-networks":
			writeJSONResponse(t, w, http.StatusOK, []PrivateNetworkView{{PrivateNetworkID: "pnet1"}, {PrivateNetworkID: "pnet2"}})
		case "GET /projects/default/private-networks/pnet1":
			writeJSONResponse(t, w, http.StatusOK, PrivateNetworkView{PrivateNetworkID: "pnet1", Name: "corp"})
		case "DELETE /projects/default/private-networks/pnet1":
			writeJSONResponse(t, w, http.StatusOK, map[string]string{"status": "removed"})
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	networks, err := client.ListPrivateNetworks(context.Background())
	require.NoError(t, err)
	require.Len(t, networks, 2)

	network, err := client.GetPrivateNetwork(context.Background(), "pnet1")
	require.NoError(t, err)
	require.Equal(t, "corp", network.Name)

	require.NoError(t, client.DeletePrivateNetwork(context.Background(), "pnet1"))
}

func TestClientReportsAMissingPrivateNetworkGateway(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"this deployment has no private network gateway","code":"private_network_gateway_not_configured"}`))
	}))
	defer server.Close()

	_, err := newProjectTestClient(t, server.URL, "default").CreatePrivateNetwork(context.Background(), CreatePrivateNetworkRequest{Name: "corp"})
	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, ErrorCodePrivateNetworkGatewayNotConfigured, apiErr.Code)
}

func TestClientDecodesTheBoxPrivateNetwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/workspace/boxes/box-a", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `{"box_id":"box-a","private_network":"pnet1"}`)
		require.NoError(t, err)
	}))
	defer server.Close()

	box, err := newProjectTestClient(t, server.URL, "default").GetBox(context.Background(), "box-a")
	require.NoError(t, err)
	require.Equal(t, "pnet1", box.PrivateNetwork)
}

func TestClientChoosesAFeiLianNode(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/projects/default/private-networks/pnet1", r.URL.Path)
		require.Equal(t, http.MethodPatch, r.Method)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, err = io.WriteString(w, `{"private_network_id":"pnet1","type":"feilian","tailscale":{"tags":[]},"feilian":{"enterprise_code":"example-corp","node":"CN2-KS"},"status":{"state":"connected","dns_domains":[],"routes":[],"nodes":["JP1-UC","CN2-KS"],"node":"JP1-UC"}}`)
		require.NoError(t, err)
	}))
	defer server.Close()
	client := newProjectTestClient(t, server.URL, "default")

	node := "CN2-KS"
	view, err := client.UpdatePrivateNetwork(context.Background(), "pnet1", UpdatePrivateNetworkRequest{FeiLian: &UpdatePrivateNetworkFeiLianRequest{Node: &node}})
	require.NoError(t, err)
	require.Equal(t, &PrivateNetworkFeiLianView{EnterpriseCode: "example-corp", Node: "CN2-KS"}, view.FeiLian)
	require.Equal(t, []string{"JP1-UC", "CN2-KS"}, view.Status.Nodes)
	require.Equal(t, "JP1-UC", view.Status.Node)

	automatic := ""
	_, err = client.UpdatePrivateNetwork(context.Background(), "pnet1", UpdatePrivateNetworkRequest{FeiLian: &UpdatePrivateNetworkFeiLianRequest{Node: &automatic}})
	require.NoError(t, err)
	require.Equal(t, []string{`{"feilian":{"node":"CN2-KS"}}`, `{"feilian":{"node":""}}`}, bodies, "an empty node is sent to let FeiLian choose")
}
