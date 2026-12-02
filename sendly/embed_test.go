package sendly

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const embedSessionJSON = `{
	"object": "embed_session",
	"id": "embs_0123456789abcdef0123456789abcdef",
	"token": "emb_payload.signature",
	"workspaceId": "ws_1",
	"components": ["conversation"],
	"allowedOrigins": ["https://crm.example.com"],
	"contactPhone": "+15555550123",
	"readOnly": false,
	"theme": {"accentColor": "#2563eb", "appearance": "system", "radius": "md"},
	"urls": {"conversation": "https://sendly.live/embed/conversation?token=emb_payload.signature"},
	"testMode": false,
	"expiresAt": "2026-12-01T18:15:00.000Z",
	"createdAt": "2026-12-01T18:00:00.000Z"
}`

func TestEmbedCreateSession(t *testing.T) {
	var got map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/embed/sessions" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(embedSessionJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	session, err := client.Embed.CreateSession(context.Background(), &CreateEmbedSessionRequest{
		Components:       []EmbedComponent{EmbedComponentConversation},
		AllowedOrigins:   []string{"https://crm.example.com"},
		ContactPhone:     "+15555550123",
		ExpiresInMinutes: 30,
		Theme:            &EmbedThemeInput{AccentColor: "#2563eb"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["contactPhone"] != "+15555550123" || got["expiresInMinutes"].(float64) != 30 {
		t.Errorf("unexpected body: %v", got)
	}
	if _, ok := got["workspaceId"]; ok {
		t.Errorf("workspaceId should be omitted: %v", got)
	}
	if _, ok := got["readOnly"]; ok {
		t.Errorf("readOnly should be omitted: %v", got)
	}
	theme := got["theme"].(map[string]interface{})
	if theme["accentColor"] != "#2563eb" || len(theme) != 1 {
		t.Errorf("unexpected theme: %v", theme)
	}
	if session.Token != "emb_payload.signature" || session.WorkspaceID != "ws_1" {
		t.Errorf("unexpected session: %+v", session)
	}
	if session.Theme.AccentColor == nil || *session.Theme.AccentColor != "#2563eb" {
		t.Errorf("unexpected theme: %+v", session.Theme)
	}
	if session.URLs["conversation"] == "" || session.ReadOnly || session.TestMode {
		t.Errorf("unexpected session: %+v", session)
	}
}

func TestEmbedCreateSessionValidates(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	cases := []*CreateEmbedSessionRequest{
		nil,
		{AllowedOrigins: []string{"https://crm.example.com"}},
		{Components: []EmbedComponent{EmbedComponentInbox}},
		{Components: []EmbedComponent{EmbedComponentConversation}, AllowedOrigins: []string{"https://crm.example.com"}},
	}
	for i, req := range cases {
		_, err := client.Embed.CreateSession(context.Background(), req)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("case %d: expected ValidationError, got %v", i, err)
		}
	}
	if calls != 0 {
		t.Errorf("expected no API calls, got %d", calls)
	}
}

func TestEmbedCreateSessionNotEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"embed_not_enabled","message":"Embedded components are not enabled for your account."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL), WithMaxRetries(0))
	_, err := client.Embed.CreateSession(context.Background(), &CreateEmbedSessionRequest{
		Components:     []EmbedComponent{EmbedComponentInbox},
		AllowedOrigins: []string{"https://crm.example.com"},
		ReadOnly:       true,
	})
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("expected NotFoundError, got %v", err)
	}
	if nf.Code != "embed_not_enabled" {
		t.Errorf("unexpected code: %q", nf.Code)
	}
}
