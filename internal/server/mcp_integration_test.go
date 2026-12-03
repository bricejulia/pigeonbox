package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bricejulia/pigeonbox/internal/store"
)

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

// TestMCPWaitForSMTPMessage drives the MCP endpoint like an agent: wait for
// a mail, send it over SMTP, then read its links.
func TestMCPWaitForSMTPMessage(t *testing.T) {
	s := start(t)
	staging, creds := s.inbox("Staging")
	admin := s.user("admin@x.test", store.RoleAdmin, nil)
	code, out := s.do("POST", "/api/v1/tokens", `{"name":"agent","readOnly":true}`, admin)
	if code != http.StatusCreated {
		t.Fatalf("create token: %d %s", code, out)
	}
	var tk struct{ Token string }
	_ = json.Unmarshal([]byte(out), &tk)

	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   s.base + "/mcp",
		HTTPClient: &http.Client{Transport: bearerTransport{tk.Token, s.client.Transport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	type result struct {
		res *sdk.CallToolResult
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "wait_for_message", Arguments: map[string]any{
			"inbox_id": staging.ID, "subject_contains": "verify", "timeout_seconds": 10,
		}})
		done <- result{res, err}
	}()
	time.Sleep(300 * time.Millisecond)
	s.send(creds, "Please verify https://app.test/v?t=42")

	var r result
	select {
	case r = <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("wait_for_message did not return")
	}
	if r.err != nil || r.res.IsError {
		t.Fatalf("wait: %v %+v", r.err, r.res)
	}
	var waited struct{ Message struct{ ID, Subject string } }
	b, _ := json.Marshal(r.res.StructuredContent)
	_ = json.Unmarshal(b, &waited)
	if !strings.Contains(waited.Message.Subject, "verify") {
		t.Fatalf("waited: %s", b)
	}

	res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_message", Arguments: map[string]any{"id": waited.Message.ID}})
	if err != nil || res.IsError {
		t.Fatalf("get: %v %+v", err, res)
	}
	var msg struct{ Links []string }
	b, _ = json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &msg)
	if len(msg.Links) != 1 || msg.Links[0] != "https://app.test/v?t=42" {
		t.Fatalf("links: %s", b)
	}
}
