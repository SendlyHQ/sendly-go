package sendly

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const callSummaryJSON = `{
	"object": "call_summary",
	"callId": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"status": "ready",
	"summary": "The caller asked to move their cleaning to Friday.",
	"callerIntent": "Reschedule a cleaning.",
	"outcome": "Request taken.",
	"nextSteps": ["Move the booking", "Text the caller"],
	"sentiment": "positive",
	"followUpAt": null,
	"failureReason": null,
	"completedAt": "2026-12-01T15:04:05.000Z"
}`

func TestCallsSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/summary" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(callSummaryJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	notes, err := client.Calls.Summary(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if notes.Status != "ready" || notes.CallerIntent == nil || *notes.CallerIntent != "Reschedule a cleaning." {
		t.Errorf("unexpected notes: %+v", notes)
	}
	if len(notes.NextSteps) != 2 {
		t.Errorf("expected 2 next steps, got %v", notes.NextSteps)
	}
}

func TestCallsSummary_RequiresID(t *testing.T) {
	client := NewClient("test-api-key")
	_, err := client.Calls.Summary(context.Background(), "")
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected *ValidationError, got %v", err)
	}
}

func TestCallsSummary_NotEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"call_summaries_not_enabled","message":"Call summaries aren't switched on for this workspace yet."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL), WithMaxRetries(0))
	_, err := client.Calls.Summary(context.Background(), "call_1")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Code != "call_summaries_not_enabled" {
		t.Fatalf("expected call_summaries_not_enabled, got %v", err)
	}
}

func TestCallsGet_ReadsSummaryAndHandover(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"call_1","object":"call","kind":"pstn","direction":"inbound","status":"completed","handledBy":"agent","startedAt":"2026-12-01T15:00:00.000Z","billing":"settled","metadata":{},
			"summary":` + callSummaryJSON + `,
			"handover":{"to":"+15555550142","status":"connected","reason":"Asked for a person","briefing":"Wants to reschedule","failureReason":null,"acceptedBy":"keypad","startedAt":"2026-12-01T15:00:00.000Z","connectedAt":"2026-12-01T15:00:20.000Z"}}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Get(context.Background(), "call_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.Summary == nil || call.Summary.Sentiment == nil || *call.Summary.Sentiment != "positive" {
		t.Errorf("expected a positive summary, got %+v", call.Summary)
	}
	if call.Handover == nil || call.Handover.AcceptedBy == nil || *call.Handover.AcceptedBy != "keypad" {
		t.Errorf("expected a keypad handover, got %+v", call.Handover)
	}
}

func TestVoiceCallSummaries_GetAndUpdate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/voice/call-summaries" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Method == "PATCH" {
			body := decodeRequestBody(t, r)
			if body["enabled"] != true || len(body) != 1 {
				t.Errorf("expected {enabled:true}, got %v", body)
			}
			w.Write([]byte(`{"object":"voice_call_summary_settings","enabled":true}`))
			return
		}
		w.Write([]byte(`{"object":"voice_call_summary_settings","enabled":false}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	current, err := client.Voice.CallSummaries.Get(context.Background())
	if err != nil || current.Enabled {
		t.Fatalf("expected disabled, got %+v %v", current, err)
	}
	saved, err := client.Voice.CallSummaries.Update(context.Background(), &UpdateVoiceCallSummarySettingsRequest{Enabled: true})
	if err != nil || !saved.Enabled {
		t.Fatalf("expected enabled, got %+v %v", saved, err)
	}
	if _, err := client.Voice.CallSummaries.Update(context.Background(), nil); err == nil {
		t.Error("expected an error for a nil request")
	}
}

func TestVoiceAgentsUpdate_SendsHandover(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := decodeRequestBody(t, r)
		handover, ok := body["handover"].(map[string]interface{})
		if !ok || handover["number"] != "+15555550142" || handover["whenToHandOver"] != "billing" || handover["enabled"] != true {
			t.Errorf("unexpected handover body: %v", body)
		}
		w.Write([]byte(`{"id":"agent_1","object":"voice_agent","name":"Front desk","enabled":true,"voice":"ashley","voiceLabel":"Ashley","language":"en-US","tools":{"sendSms":true,"transferTo":null},
			"handover":{"enabled":true,"number":"+15555550142","whenToHandOver":"billing"},"createdAt":"2026-12-01T15:00:00.000Z","updatedAt":"2026-12-01T15:00:00.000Z"}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	enabled, number, when := true, "+15555550142", "billing"
	agent, err := client.Voice.Agents.Update(context.Background(), "agent_1", &UpdateVoiceAgentRequest{
		Handover: &VoiceAgentHandoverRequest{Enabled: &enabled, Number: &number, WhenToHandOver: &when},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if agent.Handover == nil || !agent.Handover.Enabled || agent.Handover.WhenToHandOver != "billing" {
		t.Errorf("expected the handover back, got %+v", agent.Handover)
	}
}
