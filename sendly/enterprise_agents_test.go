package sendly

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testOnboardingID = "onb_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestEnterpriseAgentsOnboard_SendsBodyAndKey(t *testing.T) {
	var body map[string]any
	var key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/enterprise/agents" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		key = r.Header.Get("Idempotency-Key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"id":"` + testOnboardingID + `","externalId":"crm-42","status":"queued","apiKey":null,"steps":[],"error":null,"createdAt":"2026-12-01T10:00:00.000Z","updatedAt":"2026-12-01T10:00:00.000Z","completedAt":null}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	got, err := client.Enterprise.Agents.Onboard(context.Background(), &OnboardAgentRequest{
		ExternalID: "crm-42",
		Name:       "Ada",
		Business:   AgentBusinessDetails{BusinessName: "Ada LLC", Website: "https://ada.example"},
		APIKey:     &AgentAPIKeyOptions{Type: "test"},
	}, WithIdempotencyKey("onboard-42"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "onboard-42" {
		t.Errorf("expected Idempotency-Key onboard-42, got %q", key)
	}
	if body["externalId"] != "crm-42" || body["name"] != "Ada" {
		t.Errorf("unexpected body %v", body)
	}
	if _, ok := body["tollFreeNumber"]; ok {
		t.Errorf("tollFreeNumber should be left out, got %v", body)
	}
	if _, ok := body["invite"]; ok {
		t.Errorf("invite should be left out, got %v", body)
	}
	if body["apiKey"].(map[string]any)["type"] != "test" {
		t.Errorf("unexpected apiKey %v", body["apiKey"])
	}
	if got.Status != "queued" || got.APIKey != nil {
		t.Errorf("unexpected onboarding %+v", got)
	}
}

func TestEnterpriseAgentsOnboard_NeedsExternalID(t *testing.T) {
	client := NewClient("test-api-key")
	_, err := client.Enterprise.Agents.Onboard(context.Background(), &OnboardAgentRequest{Name: "Ada"})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected a ValidationError, got %v", err)
	}
}

func TestEnterpriseAgentsGet_ReadsStepsAndKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/enterprise/agents/"+testOnboardingID {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(`{"id":"` + testOnboardingID + `","externalId":"crm-42","status":"failed","workspaceId":"ws_9","apiKey":{"keyId":"key_9","name":"CRM","keyPrefix":"sk_test_v1_a","type":"test","key":"sk_test_v1_secret"},"steps":[{"name":"verification","status":"failed","startedAt":null,"completedAt":null,"error":{"code":"resubmit_required","message":"Fix it"}}],"error":{"step":"verification","code":"resubmit_required","message":"Fix it"},"createdAt":"2026-12-01T10:00:00.000Z","updatedAt":"2026-12-01T10:00:09.000Z","completedAt":null}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	got, err := client.Enterprise.Agents.Get(context.Background(), testOnboardingID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.WorkspaceID == nil || *got.WorkspaceID != "ws_9" {
		t.Errorf("unexpected workspace %v", got.WorkspaceID)
	}
	if got.APIKey == nil || got.APIKey.Key != "sk_test_v1_secret" {
		t.Errorf("unexpected key %+v", got.APIKey)
	}
	if got.Error == nil || got.Error.Code != "resubmit_required" || got.Steps[0].Error.Code != "resubmit_required" {
		t.Errorf("unexpected error %+v", got.Error)
	}
}
