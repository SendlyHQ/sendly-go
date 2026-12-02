package sendly

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const voiceForwardingJSON = `{
	"object": "voice_forwarding",
	"numberId": "5f0c1c2e-2a44-4d4b-9d51-0a9b0f6f4a11",
	"phoneNumber": "+15555550188",
	"active": true,
	"forwardTo": "+15555550199",
	"ringTimeoutSecs": 20,
	"callerId": "caller",
	"voicemail": {"enabled": true, "greeting": null},
	"missedCallText": {"enabled": true, "body": null},
	"createdAt": "2026-12-01T10:00:00.000Z",
	"updatedAt": "2026-12-01T10:00:00.000Z"
}`

func TestVoiceNumbersGetForwarding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/voice/numbers/%2B15555550188/forwarding" {
			t.Errorf("unexpected %s %s", r.Method, r.RequestURI)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(voiceForwardingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	fwd, err := client.Voice.Numbers.GetForwarding(context.Background(), "+15555550188")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fwd.ForwardTo != "+15555550199" || !fwd.Active || fwd.CallerID != VoiceForwardingCallerIDCaller {
		t.Errorf("unexpected forwarding %+v", fwd)
	}
	if !fwd.MissedCallText.Enabled || fwd.Voicemail.Greeting != nil {
		t.Errorf("unexpected nested settings %+v", fwd)
	}
}

func TestVoiceNumbersSetForwarding_WireBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" || r.RequestURI != "/voice/numbers/num_1/forwarding" {
			t.Errorf("unexpected %s %s", r.Method, r.RequestURI)
		}
		if key := r.Header.Get("Idempotency-Key"); key != "fwd-1" {
			t.Errorf("expected the caller's Idempotency-Key, got %q", key)
		}
		body := decodeRequestBody(t, r)
		raw, _ := json.Marshal(body)
		if string(raw) != `{"forwardTo":"+15555550199","missedCallText":{"enabled":true},"ringTimeoutSecs":20}` {
			t.Errorf("unexpected body %s", raw)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(voiceForwardingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	ring := 20
	on := true
	_, err := client.Voice.Numbers.SetForwarding(context.Background(), "num_1", &SetVoiceForwardingRequest{
		ForwardTo:       "+15555550199",
		RingTimeoutSecs: &ring,
		MissedCallText:  &VoiceForwardingMissedCallTextRequest{Enabled: &on},
	}, WithIdempotencyKey("fwd-1"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVoiceNumbersSetForwarding_RequiresForwardTo(t *testing.T) {
	client := NewClient("test-api-key", WithBaseURL("http://127.0.0.1:1"))
	var validation *ValidationError
	if _, err := client.Voice.Numbers.SetForwarding(context.Background(), "num_1", &SetVoiceForwardingRequest{}); !errors.As(err, &validation) {
		t.Errorf("expected a ValidationError, got %v", err)
	}
	if _, err := client.Voice.Numbers.SetForwarding(context.Background(), "", &SetVoiceForwardingRequest{ForwardTo: "+15555550199"}); !errors.As(err, &validation) {
		t.Errorf("expected a ValidationError, got %v", err)
	}
}

func TestVoiceNumbersDeleteForwarding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" || r.RequestURI != "/voice/numbers/num_1/forwarding" {
			t.Errorf("unexpected %s %s", r.Method, r.RequestURI)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(voiceNumberAgentJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	number, err := client.Voice.Numbers.DeleteForwarding(context.Background(), "num_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if number.PhoneNumber != "+15555550188" {
		t.Errorf("unexpected number %+v", number)
	}
}

func TestVoiceNumbersForwarding_NotEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"forwarding_not_enabled","message":"Call forwarding isn't switched on for this workspace."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL), WithMaxRetries(0))
	_, err := client.Voice.Numbers.GetForwarding(context.Background(), "num_1")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Code != VoiceErrorCodeForwardingNotEnabled {
		t.Errorf("expected forwarding_not_enabled, got %v", err)
	}
}

func TestCallForwardingDecodes(t *testing.T) {
	var call Call
	raw := `{"id":"c1","forwarding":{"to":"+15555550199","outcome":"no_answer","voicemailTaken":true,"missedCallText":{"status":"skipped","reason":"opted_out","messageId":null}}}`
	if err := json.Unmarshal([]byte(raw), &call); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if call.Forwarding == nil || !call.Forwarding.VoicemailTaken || *call.Forwarding.MissedCallText.Reason != "opted_out" {
		t.Errorf("unexpected forwarding %+v", call.Forwarding)
	}
}
