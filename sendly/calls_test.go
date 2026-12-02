package sendly

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const callRingingJSON = `{
	"id": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"object": "call",
	"kind": "pstn",
	"direction": "outbound",
	"status": "ringing",
	"handledBy": "agent",
	"agentId": "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
	"from": "+15555550188",
	"to": "+15555550123",
	"callerName": "Front Desk",
	"calleeName": "+15555550123",
	"startedAt": "2026-09-12T14:03:11.000Z",
	"answeredAt": null,
	"endedAt": null,
	"durationSecs": 0,
	"creditsCharged": 0,
	"billing": "metered",
	"hangupClass": null,
	"recordingStatus": null,
	"metadata": {"crmId": "lead_8812"}
}`

const callCompletedJSON = `{
	"id": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"object": "call",
	"kind": "pstn",
	"direction": "outbound",
	"status": "completed",
	"handledBy": "agent",
	"agentId": "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
	"from": "+15555550188",
	"to": "+15555550123",
	"callerName": "Front Desk",
	"calleeName": "+15555550123",
	"startedAt": "2026-09-12T14:03:11.000Z",
	"answeredAt": "2026-09-12T14:03:19.000Z",
	"endedAt": "2026-09-12T14:05:02.000Z",
	"durationSecs": 103,
	"creditsCharged": 20,
	"billing": "settled",
	"hangupClass": "normal",
	"recordingStatus": "ready",
	"metadata": {},
	"transcript": [
		{"speaker": "agent", "text": "Hi Jordan, this is the front desk.", "atMs": 1200},
		{"speaker": "caller", "text": "Hi, yes, Tuesday works.", "atMs": 4800}
	]
}`

const callInboundDashboardJSON = `{
	"id": "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d",
	"object": "call",
	"kind": "pstn",
	"direction": "inbound",
	"status": "completed",
	"handledBy": "dashboard",
	"agentId": null,
	"from": "+15555550177",
	"to": "+15555550188",
	"callerName": null,
	"calleeName": "Front Desk",
	"startedAt": "2026-09-12T13:00:00.000Z",
	"answeredAt": "2026-09-12T13:00:06.000Z",
	"endedAt": "2026-09-12T13:01:00.000Z",
	"durationSecs": 54,
	"creditsCharged": 2,
	"billing": "settled",
	"hangupClass": "caller_hung_up",
	"recordingStatus": null,
	"metadata": {}
}`

func TestCallsCreate_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST request, got %s", r.Method)
		}
		if r.URL.Path != "/calls" {
			t.Errorf("expected path '/calls', got '%s'", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer test-api-key" {
			t.Errorf("expected Authorization header to be 'Bearer test-api-key', got '%s'", auth)
		}
		if key := r.Header.Get("Idempotency-Key"); !autoKeyPattern.MatchString(key) {
			t.Errorf("expected an auto-generated Idempotency-Key, got '%s'", key)
		}

		body := decodeRequestBody(t, r)
		if body["to"] != "+15555550123" {
			t.Errorf("expected to '+15555550123', got %v", body["to"])
		}
		if body["agentId"] != "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b" {
			t.Errorf("expected agentId, got %v", body["agentId"])
		}
		if body["from"] != "+15555550188" {
			t.Errorf("expected from '+15555550188', got %v", body["from"])
		}
		if body["context"] != "Confirm the 3pm appointment on Tuesday." {
			t.Errorf("unexpected context %v", body["context"])
		}
		consent, ok := body["consent"].(map[string]interface{})
		if !ok || consent["type"] != "prior_express_written" || consent["capturedAt"] != "2026-11-02T15:04:05Z" || consent["source"] != "Booking form" {
			t.Errorf("unexpected consent %v", body["consent"])
		}
		metadata, ok := body["metadata"].(map[string]interface{})
		if !ok || metadata["crmId"] != "lead_8812" {
			t.Errorf("expected metadata.crmId 'lead_8812', got %v", body["metadata"])
		}
		for _, key := range []string{"agent_id", "from_number", "toNumber"} {
			if _, present := body[key]; present {
				t.Errorf("unexpected wire key %q in body", key)
			}
		}

		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(callRingingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	ctx := context.Background()

	call, err := client.Calls.Create(ctx, &CreateCallRequest{
		To:       "+15555550123",
		AgentID:  "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent:  testConsent,
		From:     "+15555550188",
		Context:  "Confirm the 3pm appointment on Tuesday.",
		Metadata: map[string]string{"crmId": "lead_8812"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if call.ID != "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f" {
		t.Errorf("unexpected ID %q", call.ID)
	}
	if call.Object != "call" {
		t.Errorf("expected Object 'call', got %q", call.Object)
	}
	if call.Status != CallStatusRinging {
		t.Errorf("expected Status ringing, got %q", call.Status)
	}
	if call.HandledBy != CallHandledByAgent {
		t.Errorf("expected HandledBy agent, got %q", call.HandledBy)
	}
	if call.Kind != CallKindPstn || call.Direction != CallDirectionOutbound {
		t.Errorf("unexpected Kind/Direction %q/%q", call.Kind, call.Direction)
	}
	if call.Billing != CallBillingMetered {
		t.Errorf("expected Billing metered, got %q", call.Billing)
	}
	if call.CreditsCharged != 0 || call.DurationSecs != 0 {
		t.Errorf("expected zero charge and duration, got %d/%d", call.CreditsCharged, call.DurationSecs)
	}
	if call.AgentID == nil || *call.AgentID != "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b" {
		t.Errorf("unexpected AgentID %v", call.AgentID)
	}
	if call.From == nil || *call.From != "+15555550188" || call.To == nil || *call.To != "+15555550123" {
		t.Errorf("unexpected From/To %v/%v", call.From, call.To)
	}
	if call.AnsweredAt != nil || call.EndedAt != nil || call.HangupClass != nil || call.RecordingStatus != nil {
		t.Errorf("expected nil AnsweredAt/EndedAt/HangupClass/RecordingStatus on a ringing call")
	}
	if call.Metadata["crmId"] != "lead_8812" {
		t.Errorf("expected Metadata.crmId 'lead_8812', got %v", call.Metadata)
	}
	if call.Transcript != nil {
		t.Errorf("expected no Transcript on Create, got %v", call.Transcript)
	}
}

var testConsent = &CallConsent{
	Type:       CallConsentPriorExpressWritten,
	CapturedAt: "2026-11-02T15:04:05Z",
	Source:     "Booking form",
}

func TestCallsCreate_MinimalBodyOmitsOptionalKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := decodeRequestBody(t, r)
		if len(body) != 3 {
			t.Errorf("expected exactly to, agentId and consent, got %v", body)
		}
		consent, ok := body["consent"].(map[string]interface{})
		if !ok || len(consent) != 2 {
			t.Errorf("expected consent with type and capturedAt only, got %v", body["consent"])
		}
		for _, key := range []string{"from", "context", "metadata"} {
			if _, present := body[key]; present {
				t.Errorf("expected %q to be omitted when unset", key)
			}
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(callRingingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	if _, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: &CallConsent{Type: CallConsentPriorExpress, CapturedAt: "2026-11-02T15:04:05Z"},
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCallsCreate_CallerIdempotencyKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get("Idempotency-Key"); key != "call-lead-8812" {
			t.Errorf("expected caller-supplied Idempotency-Key, got '%s'", key)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(callRingingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	if _, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: testConsent,
	}, WithIdempotencyKey("call-lead-8812")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCallsCreate_Validation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should reach the server on a client-side validation failure")
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	ctx := context.Background()

	cases := map[string]*CreateCallRequest{
		"nil request":     nil,
		"missing to":      {AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b"},
		"missing agent":   {To: "+15555550123", Consent: testConsent},
		"missing consent": {To: "+15555550123", AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b"},
		"consent without capturedAt": {
			To:      "+15555550123",
			AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
			Consent: &CallConsent{Type: CallConsentPriorExpress},
		},
	}
	for name, req := range cases {
		_, err := client.Calls.Create(ctx, req)
		if err == nil {
			t.Errorf("%s: expected a validation error", name)
			continue
		}
		if !IsValidationError(err) {
			t.Errorf("%s: expected ValidationError, got %T", name, err)
		}
	}
}

func TestCallsCreate_InsufficientCredits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		w.Write([]byte(`{"error":"insufficient_credits","message":"Calls cost 10 credits a minute. Current balance: 4.","creditsNeeded":10,"currentBalance":4}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: testConsent,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !IsInsufficientCreditsError(err) {
		t.Fatalf("expected InsufficientCreditsError, got %T", err)
	}
	creditsErr := err.(*InsufficientCreditsError)
	if creditsErr.Code != CallErrorCodeInsufficientCredits {
		t.Errorf("expected Code insufficient_credits, got %q", creditsErr.Code)
	}
	if !strings.Contains(creditsErr.Message, "Current balance: 4") {
		t.Errorf("expected the API message, got %q", creditsErr.Message)
	}
}

func TestCallsCreate_E911RequiredIsSendlyErrorWithCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPreconditionRequired)
		w.Write([]byte(`{"error":"e911_required","message":"Register an emergency address for this number before placing calls. It's required by US law."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL), WithMaxRetries(0))
	_, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: testConsent,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	sendlyErr, ok := err.(*SendlyError)
	if !ok {
		t.Fatalf("expected *SendlyError, got %T", err)
	}
	if sendlyErr.StatusCode != http.StatusPreconditionRequired {
		t.Errorf("expected status 428, got %d", sendlyErr.StatusCode)
	}
	if sendlyErr.Code != CallErrorCodeE911Required {
		t.Errorf("expected Code e911_required, got %q", sendlyErr.Code)
	}
}

func TestCallsCreate_E911RequiredIsNotRetried(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.WriteHeader(http.StatusPreconditionRequired)
		w.Write([]byte(`{"error":"e911_required","message":"Register an emergency address for this number before placing calls."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	start := time.Now()
	_, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: testConsent,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	sendlyErr, ok := err.(*SendlyError)
	if !ok {
		t.Fatalf("expected *SendlyError, got %T", err)
	}
	if sendlyErr.StatusCode != http.StatusPreconditionRequired {
		t.Errorf("expected status 428, got %d", sendlyErr.StatusCode)
	}
	if sendlyErr.Code != CallErrorCodeE911Required {
		t.Errorf("expected Code e911_required, got %q", sendlyErr.Code)
	}
	if got := atomic.LoadInt32(&requests); got != 1 {
		t.Errorf("expected exactly 1 request (no retries on 428), got %d", got)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("expected an immediate return, took %s", elapsed)
	}
}

func TestCallsCreate_VoiceNotEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"voice_not_enabled","message":"Voice is not enabled for your account."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.Create(context.Background(), &CreateCallRequest{
		To:      "+15555550123",
		AgentID: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		Consent: testConsent,
	})
	if !IsNotFoundError(err) {
		t.Fatalf("expected NotFoundError, got %T (%v)", err, err)
	}
	if err.(*NotFoundError).Code != CallErrorCodeVoiceNotEnabled {
		t.Errorf("expected Code voice_not_enabled, got %q", err.(*NotFoundError).Code)
	}
}

func TestCallsList_NoFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET request, got %s", r.Method)
		}
		if r.URL.Path != "/calls" {
			t.Errorf("expected path '/calls', got '%s'", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("expected no query parameters, got '%s'", r.URL.RawQuery)
		}
		if key := r.Header.Get("Idempotency-Key"); key != "" {
			t.Errorf("expected no Idempotency-Key on GET, got '%s'", key)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data": [` + callRingingJSON + `, ` + callInboundDashboardJSON + `], "pagination": {"total": 132, "limit": 50, "offset": 0, "hasMore": true}}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	resp, err := client.Calls.List(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(resp.Data))
	}
	if resp.Pagination.Total != 132 || resp.Pagination.Limit != 50 || resp.Pagination.Offset != 0 {
		t.Errorf("unexpected pagination %+v", resp.Pagination)
	}
	if !resp.Pagination.HasMore {
		t.Error("expected HasMore to be true")
	}
	inbound := resp.Data[1]
	if inbound.Direction != CallDirectionInbound || inbound.HandledBy != CallHandledByDashboard {
		t.Errorf("unexpected inbound call %+v", inbound)
	}
	if inbound.AgentID != nil || inbound.CallerName != nil {
		t.Errorf("expected nil AgentID and CallerName, got %v %v", inbound.AgentID, inbound.CallerName)
	}
	if inbound.HangupClass == nil || *inbound.HangupClass != "caller_hung_up" {
		t.Errorf("unexpected HangupClass %v", inbound.HangupClass)
	}
	if inbound.Billing != CallBillingSettled || inbound.CreditsCharged != 2 || inbound.DurationSecs != 54 {
		t.Errorf("unexpected billing fields %+v", inbound)
	}
	if len(inbound.Metadata) != 0 {
		t.Errorf("expected empty Metadata, got %v", inbound.Metadata)
	}
}

func TestCallsList_Filters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		expected := map[string]string{
			"limit":     "20",
			"offset":    "40",
			"status":    "completed",
			"direction": "outbound",
			"kind":      "pstn",
			"agentId":   "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
			"agentKind": "custom_llm",
			"to":        "+15555550123",
			"from":      "+15555550188",
		}
		for key, want := range expected {
			if got := q.Get(key); got != want {
				t.Errorf("expected %s=%q, got %q", key, want, got)
			}
		}
		if len(q) != len(expected) {
			t.Errorf("unexpected query keys: %v", q)
		}
		if !strings.Contains(r.URL.RawQuery, "to=%2B15555550123") {
			t.Errorf("expected the leading + to be percent-encoded, got %q", r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data": [], "pagination": {"total": 0, "limit": 20, "offset": 40, "hasMore": false}}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	resp, err := client.Calls.List(context.Background(), &ListCallsRequest{
		Limit:     20,
		Offset:    40,
		Status:    CallStatusCompleted,
		Direction: CallDirectionOutbound,
		Kind:      CallKindPstn,
		AgentID:   "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
		AgentKind: VoiceAgentKindCustomLLM,
		To:        "+15555550123",
		From:      "+15555550188",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Data) != 0 || resp.Pagination.HasMore {
		t.Errorf("unexpected response %+v", resp)
	}
}

func TestCallsList_PartialFiltersOmitEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "status=ringing" {
			t.Errorf("expected only status=ringing, got %q", r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data": [], "pagination": {"total": 0, "limit": 50, "offset": 0, "hasMore": false}}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	if _, err := client.Calls.List(context.Background(), &ListCallsRequest{Status: CallStatusRinging}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCallsGet_AgentCallHasTranscript(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET request, got %s", r.Method)
		}
		if r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f" {
			t.Errorf("unexpected path '%s'", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(callCompletedJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Get(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.Status != CallStatusCompleted || call.Billing != CallBillingSettled {
		t.Errorf("unexpected Status/Billing %q/%q", call.Status, call.Billing)
	}
	if call.DurationSecs != 103 || call.CreditsCharged != 20 {
		t.Errorf("unexpected DurationSecs/CreditsCharged %d/%d", call.DurationSecs, call.CreditsCharged)
	}
	if call.AnsweredAt == nil || *call.AnsweredAt != "2026-09-12T14:03:19.000Z" {
		t.Errorf("unexpected AnsweredAt %v", call.AnsweredAt)
	}
	if call.HangupClass == nil || *call.HangupClass != "normal" {
		t.Errorf("unexpected HangupClass %v", call.HangupClass)
	}
	if call.RecordingStatus == nil || *call.RecordingStatus != CallRecordingStatusReady {
		t.Errorf("unexpected RecordingStatus %v", call.RecordingStatus)
	}
	if len(call.Transcript) != 2 {
		t.Fatalf("expected 2 transcript lines, got %d", len(call.Transcript))
	}
	if call.Transcript[0].Speaker != "agent" || call.Transcript[0].AtMs != 1200 {
		t.Errorf("unexpected first line %+v", call.Transcript[0])
	}
	if call.Transcript[1].Speaker != "caller" || call.Transcript[1].Text != "Hi, yes, Tuesday works." {
		t.Errorf("unexpected second line %+v", call.Transcript[1])
	}
}

func TestCallsGet_DashboardCallHasNoTranscript(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(callInboundDashboardJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Get(context.Background(), "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.Transcript != nil {
		t.Errorf("expected nil Transcript on a dashboard-handled call, got %v", call.Transcript)
	}
}

func TestCallsGet_EscapesID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/calls/call%2Fwith%20space" {
			t.Errorf("expected escaped path, got '%s'", r.URL.EscapedPath())
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(callRingingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	if _, err := client.Calls.Get(context.Background(), "call/with space"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCallsGet_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"call_not_found","message":"No call with that id is in this workspace."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.Get(context.Background(), "missing")
	if !IsNotFoundError(err) {
		t.Fatalf("expected NotFoundError, got %T", err)
	}
	if err.(*NotFoundError).Code != CallErrorCodeCallNotFound {
		t.Errorf("expected Code call_not_found, got %q", err.(*NotFoundError).Code)
	}
}

func TestCallsIDMethods_RequireID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should reach the server on a client-side validation failure")
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	ctx := context.Background()

	if _, err := client.Calls.Get(ctx, ""); !IsValidationError(err) {
		t.Errorf("Get: expected ValidationError, got %T", err)
	}
	if _, err := client.Calls.Hangup(ctx, ""); !IsValidationError(err) {
		t.Errorf("Hangup: expected ValidationError, got %T", err)
	}
	if _, err := client.Calls.Transfer(ctx, "", nil); !IsValidationError(err) {
		t.Errorf("Transfer: expected ValidationError, got %T", err)
	}
	if _, err := client.Calls.Recording(ctx, ""); !IsValidationError(err) {
		t.Errorf("Recording: expected ValidationError, got %T", err)
	}
}

func TestCallsHangup_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST request, got %s", r.Method)
		}
		if r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/hangup" {
			t.Errorf("unexpected path '%s'", r.URL.Path)
		}
		if key := r.Header.Get("Idempotency-Key"); !autoKeyPattern.MatchString(key) {
			t.Errorf("expected an auto-generated Idempotency-Key, got '%s'", key)
		}
		body := decodeRequestBody(t, r)
		if len(body) != 0 {
			t.Errorf("expected an empty JSON object body, got %v", body)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(strings.Replace(strings.Replace(callRingingJSON, `"status": "ringing"`, `"status": "cancelled"`, 1), `"hangupClass": null`, `"hangupClass": "caller_cancelled"`, 1)))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Hangup(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.Status != CallStatusCancelled {
		t.Errorf("expected Status cancelled, got %q", call.Status)
	}
	if call.HangupClass == nil || *call.HangupClass != "caller_cancelled" {
		t.Errorf("unexpected HangupClass %v", call.HangupClass)
	}
}

func TestCallsRecording_Ready(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("expected GET request, got %s", r.Method)
		}
		if r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/recording" {
			t.Errorf("unexpected path '%s'", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"callId":"6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f","status":"ready","url":"https://example.com/recordings/abc?sig=xyz","expiresAt":"2026-09-12T14:10:00.000Z","contentType":"audio/ogg"}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	rec, err := client.Calls.Recording(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.CallID != "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f" {
		t.Errorf("unexpected CallID %q", rec.CallID)
	}
	if rec.Status != CallRecordingStatusReady {
		t.Errorf("expected Status ready, got %q", rec.Status)
	}
	if rec.URL == nil || *rec.URL != "https://example.com/recordings/abc?sig=xyz" {
		t.Errorf("unexpected URL %v", rec.URL)
	}
	if rec.ExpiresAt == nil || *rec.ExpiresAt != "2026-09-12T14:10:00.000Z" {
		t.Errorf("unexpected ExpiresAt %v", rec.ExpiresAt)
	}
	if rec.ContentType == nil || *rec.ContentType != "audio/ogg" {
		t.Errorf("unexpected ContentType %v", rec.ContentType)
	}
}

func TestCallsRecording_NoneHasNilURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"callId":"9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d","status":"none","url":null,"expiresAt":null,"contentType":null}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	rec, err := client.Calls.Recording(context.Background(), "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Status != CallRecordingStatusNone {
		t.Errorf("expected Status none, got %q", rec.Status)
	}
	if rec.URL != nil || rec.ExpiresAt != nil || rec.ContentType != nil {
		t.Errorf("expected nil URL/ExpiresAt/ContentType, got %v %v %v", rec.URL, rec.ExpiresAt, rec.ContentType)
	}
}

func TestWebhookCallDataRoundTrips(t *testing.T) {
	payload := `{"id":"evt_9","type":"call.completed","api_version":"2024-01","created":1757000000,"livemode":true,"data":{"object":{` +
		`"id":"6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f","object":"call","kind":"pstn","direction":"outbound","status":"completed",` +
		`"handled_by":"agent","agent_id":"3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b","from":"+15555550188","to":"+15555550123",` +
		`"caller_name":"Front Desk","callee_name":"+15555550123","started_at":"2026-09-12T14:03:11.000Z",` +
		`"answered_at":"2026-09-12T14:03:19.000Z","ended_at":"2026-09-12T14:05:02.000Z","duration_secs":103,"credits_charged":20,` +
		`"billing":"settled","hangup_class":"normal","recording_status":"ready","metadata":{"crmId":"lead_8812"},"organization_id":"org_1"}}}`
	sig, ts := signed(t, payload)
	event, err := Webhooks{}.ParseEvent(payload, sig, testSecret, ts)
	if err != nil {
		t.Fatalf("ParseEvent: %v", err)
	}
	if event.Type != WebhookEventCallCompleted {
		t.Fatalf("type = %q", event.Type)
	}

	var call WebhookCallData
	if err := event.DecodeObject(&call); err != nil {
		t.Fatalf("DecodeObject: %v", err)
	}
	if call.Billing != CallBillingSettled {
		t.Errorf("expected Billing settled, got %q", call.Billing)
	}
	if call.Metadata["crmId"] != "lead_8812" {
		t.Errorf("expected Metadata.crmId 'lead_8812', got %v", call.Metadata)
	}
	if call.HandledBy != CallHandledByAgent || call.DurationSecs != 103 || call.CreditsCharged != 20 {
		t.Errorf("unexpected call %+v", call)
	}
	if call.HangupClass == nil || *call.HangupClass != "normal" {
		t.Errorf("unexpected HangupClass %v", call.HangupClass)
	}
	if call.RecordingStatus == nil || *call.RecordingStatus != CallRecordingStatusReady {
		t.Errorf("unexpected RecordingStatus %v", call.RecordingStatus)
	}
	if call.OrganizationID == nil || *call.OrganizationID != "org_1" {
		t.Errorf("unexpected OrganizationID %v", call.OrganizationID)
	}

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(event.RawObject, &keys); err != nil {
		t.Fatalf("raw object: %v", err)
	}
	if len(keys) != 21 {
		t.Errorf("expected the 21-key call object, got %d keys", len(keys))
	}
}

func TestNumbersList_VoiceFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"numbers":[` +
			`{"id":"num_1","phoneNumber":"+15555550188","status":"active","source":"purchased","pendingCancellation":false,"voiceEnabled":true,"voiceMode":"agent"},` +
			`{"id":"num_2","phoneNumber":"+15555550199","status":"active","source":"purchased","pendingCancellation":false,"voiceEnabled":false,"voiceMode":"none"}` +
			`]}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	resp, err := client.Numbers.List(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Numbers) != 2 {
		t.Fatalf("expected 2 numbers, got %d", len(resp.Numbers))
	}
	first := resp.Numbers[0]
	if first.VoiceEnabled == nil || !*first.VoiceEnabled || first.VoiceMode == nil || *first.VoiceMode != "agent" {
		t.Errorf("unexpected voice fields on num_1: %v %v", first.VoiceEnabled, first.VoiceMode)
	}
	second := resp.Numbers[1]
	if second.VoiceEnabled == nil || *second.VoiceEnabled || second.VoiceMode == nil || *second.VoiceMode != "none" {
		t.Errorf("unexpected voice fields on num_2: %v %v", second.VoiceEnabled, second.VoiceMode)
	}
}

func TestCallsCreate_FromNumberNotSupported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"from_number_not_supported","message":"Calls can only be placed from numbers in the US or Canada right now."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))

	_, err := client.Calls.Create(context.Background(), &CreateCallRequest{To: "+15551230001", AgentID: "agt_1", Consent: testConsent, From: "+447700900000"})
	validationErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
	if validationErr.Code != CallErrorCodeFromNumberNotSupported {
		t.Errorf("expected code %q, got %q", CallErrorCodeFromNumberNotSupported, validationErr.Code)
	}
}

const callTransferPendingJSON = `{
	"id": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"object": "call",
	"kind": "pstn",
	"channel": "phone",
	"direction": "inbound",
	"status": "active",
	"handledBy": "agent",
	"agentId": "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b",
	"from": "+15555550101",
	"to": "+15555550100",
	"callerName": "+15555550101",
	"calleeName": "Front Desk",
	"startedAt": "2026-11-13T00:00:00.000Z",
	"answeredAt": "2026-11-13T00:00:05.000Z",
	"endedAt": null,
	"durationSecs": 0,
	"creditsCharged": 10,
	"billing": "metered",
	"hangupClass": null,
	"agentKind": "websocket",
	"agentFallback": false,
	"transfer": {"to": "+15555550102", "status": "pending", "failureReason": null},
	"recordingStatus": null,
	"metadata": {}
}`

func TestCallsTransfer_WithTo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST request, got %s", r.Method)
		}
		if r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/transfer" {
			t.Errorf("unexpected path '%s'", r.URL.Path)
		}
		if key := r.Header.Get("Idempotency-Key"); !autoKeyPattern.MatchString(key) {
			t.Errorf("expected an auto-generated Idempotency-Key, got '%s'", key)
		}
		body := decodeRequestBody(t, r)
		if len(body) != 1 || body["to"] != "+15555550102" {
			t.Errorf("expected only to, got %v", body)
		}
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(callTransferPendingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Transfer(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f", &TransferCallRequest{To: "+15555550102"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.AgentKind == nil || *call.AgentKind != VoiceAgentKindWebsocket || call.AgentFallback {
		t.Errorf("unexpected AgentKind/AgentFallback %v/%v", call.AgentKind, call.AgentFallback)
	}
	if call.Transfer == nil || call.Transfer.To != "+15555550102" || call.Transfer.Status != CallTransferStatusPending || call.Transfer.FailureReason != nil {
		t.Errorf("unexpected Transfer %+v", call.Transfer)
	}
}

func TestCallsTransfer_WithoutToSendsEmptyObject(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		if r.RequestURI != "/calls/call%2F1/transfer" {
			t.Errorf("expected escaped path, got '%s'", r.RequestURI)
		}
		if key := r.Header.Get("Idempotency-Key"); key != "transfer-once" {
			t.Errorf("expected the caller's Idempotency-Key, got '%s'", key)
		}
		body := decodeRequestBody(t, r)
		if len(body) != 0 {
			t.Errorf("expected an empty JSON object body, got %v", body)
		}
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(callTransferPendingJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	ctx := context.Background()
	if _, err := client.Calls.Transfer(ctx, "call/1", nil, WithIdempotencyKey("transfer-once")); err != nil {
		t.Fatalf("nil request: %v", err)
	}
	if _, err := client.Calls.Transfer(ctx, "call/1", &TransferCallRequest{}, WithIdempotencyKey("transfer-once")); err != nil {
		t.Fatalf("empty request: %v", err)
	}
	if got := atomic.LoadInt32(&requests); got != 2 {
		t.Errorf("expected 2 requests, got %d", got)
	}
}

func TestCallsTransfer_Errors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		code   string
		check  func(error) bool
	}{
		{http.StatusBadRequest, `{"error":"transfer_to_required","message":"Give a number to transfer to."}`, CallErrorCodeTransferToRequired, IsValidationError},
		{http.StatusForbidden, `{"error":"outbound_not_enabled","message":"Calling out isn't switched on."}`, CallErrorCodeTransferOutboundNotEnabled, nil},
		{http.StatusConflict, `{"error":"call_not_active","message":"The call is not in progress."}`, CallErrorCodeCallNotActive, nil},
		{http.StatusConflict, `{"error":"call_not_transferable","message":"Not an incoming phone call."}`, CallErrorCodeCallNotTransferable, nil},
		{http.StatusConflict, `{"error":"transfer_in_progress","message":"A transfer is already under way."}`, CallErrorCodeTransferInProgress, nil},
	}
	for _, tc := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		}))
		client := NewClient("test-api-key", WithBaseURL(server.URL))
		_, err := client.Calls.Transfer(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f", nil)
		server.Close()
		if tc.check != nil && !tc.check(err) {
			t.Errorf("%s: unexpected error type %T", tc.code, err)
			continue
		}
		var code string
		var status int
		switch e := err.(type) {
		case *ValidationError:
			code, status = e.Code, http.StatusBadRequest
		case *SendlyError:
			code, status = e.Code, e.StatusCode
		default:
			t.Errorf("%s: unexpected error %T", tc.code, err)
			continue
		}
		if code != tc.code || status != tc.status {
			t.Errorf("expected %d/%q, got %d/%q", tc.status, tc.code, status, code)
		}
	}
}

const humanBrowserCallJSON = `{
	"id": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"object": "call",
	"kind": "pstn",
	"direction": "outbound",
	"status": "ringing",
	"handledBy": "dashboard",
	"agentId": null,
	"from": "+15555550188",
	"to": "+15555550123",
	"callerName": "Dana",
	"calleeName": "+15555550123",
	"startedAt": "2026-09-12T14:03:11.000Z",
	"answeredAt": null,
	"endedAt": null,
	"durationSecs": 0,
	"creditsCharged": 0,
	"billing": "metered",
	"hangupClass": null,
	"recordingStatus": null,
	"metadata": {"leadId": "lead_8812"},
	"connect": {"type": "browser", "number": null, "answeredAt": null},
	"join": {"token": "join-token-placeholder", "url": "wss://voice.example.com", "expiresAt": "2026-09-12T14:13:11.000Z"}
}`

func TestCallsClickToCall_Browser(t *testing.T) {
	var body map[string]interface{}
	var key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/calls" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		key = r.Header.Get("Idempotency-Key")
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(humanBrowserCallJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.ClickToCall(context.Background(), &ClickToCallRequest{
		To:       "+15555550123",
		Connect:  &CallConnectTarget{Type: CallConnectTypeBrowser, Name: "Dana"},
		Metadata: map[string]string{"leadId": "lead_8812"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key == "" {
		t.Error("expected an Idempotency-Key")
	}
	want := `{"connect":{"name":"Dana","type":"browser"},"metadata":{"leadId":"lead_8812"},"to":"+15555550123"}`
	if got, _ := json.Marshal(body); string(got) != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if call.Join == nil || call.Join.Token != "join-token-placeholder" || call.Join.ExpiresAt != "2026-09-12T14:13:11.000Z" {
		t.Errorf("unexpected join: %+v", call.Join)
	}
	if call.Connect == nil || call.Connect.Type != CallConnectTypeBrowser || call.Connect.Number != nil {
		t.Errorf("unexpected connect: %+v", call.Connect)
	}
	if call.HandledBy != "dashboard" || call.ID == "" {
		t.Errorf("unexpected call: %+v", call.Call)
	}
}

func TestCallsClickToCall_PhoneSendsEveryOption(t *testing.T) {
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		payload := strings.Replace(humanBrowserCallJSON,
			`"connect": {"type": "browser", "number": null, "answeredAt": null},`,
			`"connect": {"type": "phone", "number": "+15555550142", "answeredAt": null},`, 1)
		payload = strings.Replace(payload,
			`"join": {"token": "join-token-placeholder", "url": "wss://voice.example.com", "expiresAt": "2026-09-12T14:13:11.000Z"}`,
			`"join": null`, 1)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(payload))
	}))
	defer server.Close()

	record := true
	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.ClickToCall(context.Background(), &ClickToCallRequest{
		To:              "+15555550123",
		Connect:         &CallConnectTarget{Type: CallConnectTypePhone, Number: "+15555550142"},
		From:            "+15555550188",
		Record:          &record,
		MaxDurationSecs: 900,
		Consent:         testConsent,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	connect := body["connect"].(map[string]interface{})
	if connect["type"] != "phone" || connect["number"] != "+15555550142" {
		t.Errorf("unexpected connect body: %v", connect)
	}
	if body["record"] != true || body["maxDurationSecs"] != float64(900) || body["from"] != "+15555550188" || body["consent"] == nil {
		t.Errorf("unexpected body: %v", body)
	}
	if call.Join != nil {
		t.Errorf("expected no join for a phone call, got %+v", call.Join)
	}
	if call.Connect == nil || call.Connect.Number == nil || *call.Connect.Number != "+15555550142" {
		t.Errorf("unexpected connect: %+v", call.Connect)
	}
}

func TestCallsClickToCall_Validation(t *testing.T) {
	client := NewClient("test-api-key", WithBaseURL("http://127.0.0.1:1"))
	cases := []*ClickToCallRequest{
		nil,
		{Connect: &CallConnectTarget{Type: CallConnectTypeBrowser}},
		{To: "+15555550123"},
		{To: "+15555550123", Connect: &CallConnectTarget{Type: "sip"}},
		{To: "+15555550123", Connect: &CallConnectTarget{Type: CallConnectTypePhone}},
	}
	for i, req := range cases {
		if _, err := client.Calls.ClickToCall(context.Background(), req); !IsValidationError(err) {
			t.Errorf("case %d: expected ValidationError, got %T", i, err)
		}
	}
	if _, err := client.Calls.JoinToken(context.Background(), ""); !IsValidationError(err) {
		t.Errorf("expected ValidationError for an empty id, got %T", err)
	}
}

func TestCallsClickToCall_NotEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"human_calls_not_enabled","message":"Calls you take yourself over the API aren't enabled for this workspace yet."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.ClickToCall(context.Background(), &ClickToCallRequest{
		To:      "+15555550123",
		Connect: &CallConnectTarget{Type: CallConnectTypeBrowser},
	})
	if !IsNotFoundError(err) {
		t.Fatalf("expected NotFoundError, got %T (%v)", err, err)
	}
	if err.(*NotFoundError).Code != CallErrorCodeHumanCallsNotEnabled {
		t.Errorf("expected Code human_calls_not_enabled, got %q", err.(*NotFoundError).Code)
	}
}

func TestCallsJoinToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/token" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(humanBrowserCallJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.JoinToken(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call.Join == nil || call.Join.URL != "wss://voice.example.com" {
		t.Errorf("unexpected join: %+v", call.Join)
	}
}

func TestCallsJoinToken_Errors(t *testing.T) {
	for _, code := range []string{CallErrorCodeCallNotJoinable, CallErrorCodeCallEnded} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"error":"` + code + `","message":"No."}`))
		}))
		client := NewClient("test-api-key", WithBaseURL(server.URL))
		_, err := client.Calls.JoinToken(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
		server.Close()
		sendlyErr, ok := err.(*SendlyError)
		if !ok || sendlyErr.Code != code || sendlyErr.StatusCode != http.StatusConflict {
			t.Errorf("%s: unexpected error %T (%v)", code, err, err)
		}
	}
}

const scheduledCallJSON = `{
	"id": "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
	"object": "call",
	"kind": "pstn",
	"direction": "outbound",
	"status": "scheduled",
	"handledBy": "dashboard",
	"agentId": null,
	"from": "+15555550188",
	"to": "+15555550123",
	"callerName": "Dana",
	"calleeName": "+15555550123",
	"startedAt": "2026-12-01T18:00:00.000Z",
	"answeredAt": null,
	"endedAt": null,
	"durationSecs": 0,
	"creditsCharged": 0,
	"billing": "metered",
	"hangupClass": null,
	"recordingStatus": null,
	"metadata": {"leadId": "lead_8812"},
	"connect": {"type": "phone", "number": "+15555550142", "answeredAt": null},
	"scheduledAt": "2026-12-02T15:00:00.000Z",
	"join": null
}`

func TestCallsSchedule(t *testing.T) {
	var body map[string]interface{}
	var key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/calls" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		key = r.Header.Get("Idempotency-Key")
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(scheduledCallJSON))
	}))
	defer server.Close()

	remind := true
	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Schedule(context.Background(), &ScheduleCallRequest{
		To:          "+15555550123",
		Connect:     &CallConnectTarget{Type: CallConnectTypePhone, Number: "+15555550142", Name: "Dana"},
		ScheduledAt: "2026-12-02T15:00:00Z",
		RemindBySms: &remind,
		From:        "+15555550188",
		Metadata:    map[string]string{"leadId": "lead_8812"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key == "" {
		t.Error("expected an Idempotency-Key")
	}
	want := `{"connect":{"name":"Dana","number":"+15555550142","type":"phone"},"from":"+15555550188","metadata":{"leadId":"lead_8812"},"remindBySms":true,"scheduledAt":"2026-12-02T15:00:00Z","to":"+15555550123"}`
	if got, _ := json.Marshal(body); string(got) != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if call.Status != CallStatusScheduled {
		t.Errorf("status = %q, want scheduled", call.Status)
	}
	if call.ScheduledAt == nil || *call.ScheduledAt != "2026-12-02T15:00:00.000Z" {
		t.Errorf("unexpected scheduledAt: %v", call.ScheduledAt)
	}
	if call.Join != nil {
		t.Errorf("expected no join, got %+v", call.Join)
	}
}

func TestCallsSchedule_OmitsUnsetOptionsAndSendsCallerKey(t *testing.T) {
	var body map[string]interface{}
	var key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("Idempotency-Key")
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(scheduledCallJSON))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	if _, err := client.Calls.Schedule(context.Background(), &ScheduleCallRequest{
		To:          "+15555550123",
		Connect:     &CallConnectTarget{Type: CallConnectTypePhone, Number: "+15555550142"},
		ScheduledAt: "2026-12-02T15:00:00Z",
	}, WithIdempotencyKey("sched-1")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `{"connect":{"number":"+15555550142","type":"phone"},"scheduledAt":"2026-12-02T15:00:00Z","to":"+15555550123"}`
	if got, _ := json.Marshal(body); string(got) != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if key != "sched-1" {
		t.Errorf("Idempotency-Key = %q, want sched-1", key)
	}
}

func TestCallsSchedule_Validation(t *testing.T) {
	client := NewClient("test-api-key", WithBaseURL("http://127.0.0.1:1"))
	phone := &CallConnectTarget{Type: CallConnectTypePhone, Number: "+15555550142"}
	cases := []*ScheduleCallRequest{
		nil,
		{Connect: phone, ScheduledAt: "2026-12-02T15:00:00Z"},
		{To: "+15555550123", ScheduledAt: "2026-12-02T15:00:00Z"},
		{To: "+15555550123", Connect: &CallConnectTarget{Type: CallConnectTypeBrowser}, ScheduledAt: "2026-12-02T15:00:00Z"},
		{To: "+15555550123", Connect: &CallConnectTarget{Type: CallConnectTypePhone}, ScheduledAt: "2026-12-02T15:00:00Z"},
		{To: "+15555550123", Connect: phone},
		{To: "+15555550123", Connect: phone, ScheduledAt: "  "},
	}
	for i, req := range cases {
		if _, err := client.Calls.Schedule(context.Background(), req); !IsValidationError(err) {
			t.Errorf("case %d: expected ValidationError, got %T", i, err)
		}
	}
	if _, err := client.Calls.Cancel(context.Background(), ""); !IsValidationError(err) {
		t.Errorf("expected ValidationError for an empty id, got %T", err)
	}
	if _, err := client.Calls.Reschedule(context.Background(), "", "2026-12-03T16:30:00Z"); !IsValidationError(err) {
		t.Errorf("expected ValidationError for an empty id, got %T", err)
	}
	if _, err := client.Calls.Reschedule(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f", ""); !IsValidationError(err) {
		t.Errorf("expected ValidationError for an empty scheduledAt, got %T", err)
	}
}

func TestCallsSchedule_OutsideCallingHours(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		w.Write([]byte(`{"error":"outside_calling_hours","message":"That time is outside calling hours for one of the numbers."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.Schedule(context.Background(), &ScheduleCallRequest{
		To:          "+15555550123",
		Connect:     &CallConnectTarget{Type: CallConnectTypePhone, Number: "+15555550142"},
		ScheduledAt: "2026-12-02T03:00:00Z",
	})
	if !IsValidationError(err) {
		t.Fatalf("expected ValidationError, got %T (%v)", err, err)
	}
	if err.(*ValidationError).Code != CallErrorCodeOutsideCallingHours {
		t.Errorf("expected Code outside_calling_hours, got %q", err.(*ValidationError).Code)
	}
}

func TestCallsCancel(t *testing.T) {
	var key, rawBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f/cancel" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		key = r.Header.Get("Idempotency-Key")
		b, _ := io.ReadAll(r.Body)
		rawBody = string(b)
		payload := strings.Replace(scheduledCallJSON, `"status": "scheduled"`, `"status": "cancelled"`, 1)
		payload = strings.Replace(payload, `"hangupClass": null`, `"hangupClass": "schedule_cancelled"`, 1)
		w.Write([]byte(payload))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Cancel(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key == "" {
		t.Error("expected an Idempotency-Key")
	}
	if rawBody != "{}" {
		t.Errorf("body = %q, want {}", rawBody)
	}
	if call.Status != CallStatusCancelled || call.HangupClass == nil || *call.HangupClass != "schedule_cancelled" {
		t.Errorf("unexpected call: status %q, hangupClass %v", call.Status, call.HangupClass)
	}
	if call.ScheduledAt == nil || *call.ScheduledAt != "2026-12-02T15:00:00.000Z" {
		t.Errorf("unexpected scheduledAt: %v", call.ScheduledAt)
	}
}

func TestCallsReschedule(t *testing.T) {
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.Path != "/calls/6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(strings.Replace(scheduledCallJSON, "2026-12-02T15:00:00.000Z", "2026-12-03T16:30:00.000Z", 1)))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	call, err := client.Calls.Reschedule(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f", "2026-12-03T16:30:00Z")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, _ := json.Marshal(body); string(got) != `{"scheduledAt":"2026-12-03T16:30:00Z"}` {
		t.Errorf("body = %s", got)
	}
	if call.Status != CallStatusScheduled || call.ScheduledAt == nil || *call.ScheduledAt != "2026-12-03T16:30:00.000Z" {
		t.Errorf("unexpected call: status %q, scheduledAt %v", call.Status, call.ScheduledAt)
	}
}

func TestCallsCancelAndReschedule_NotScheduled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":"call_not_scheduled","message":"This call has already rung or ended."}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	id := "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f"
	_, cancelErr := client.Calls.Cancel(context.Background(), id)
	_, rescheduleErr := client.Calls.Reschedule(context.Background(), id, "2026-12-03T16:30:00Z")
	for name, err := range map[string]error{"cancel": cancelErr, "reschedule": rescheduleErr} {
		sendlyErr, ok := err.(*SendlyError)
		if !ok || sendlyErr.Code != CallErrorCodeCallNotScheduled || sendlyErr.StatusCode != http.StatusConflict {
			t.Errorf("%s: unexpected error %T (%v)", name, err, err)
		}
	}
}

func TestCallsList_Scheduled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") != "scheduled" {
			t.Errorf("status = %q, want scheduled", r.URL.Query().Get("status"))
		}
		w.Write([]byte(`{"data":[` + scheduledCallJSON + `],"pagination":{"total":1,"limit":50,"offset":0,"hasMore":false}}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	page, err := client.Calls.List(context.Background(), &ListCallsRequest{Status: CallStatusScheduled})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Data) != 1 || page.Data[0].ScheduledAt == nil {
		t.Errorf("unexpected page: %+v", page)
	}
}

func TestWebhookCallData_ScheduledAt(t *testing.T) {
	if WebhookEventCallScheduled != "call.scheduled" || WebhookEventCallScheduleCancelled != "call.schedule_cancelled" {
		t.Errorf("unexpected event types %q, %q", WebhookEventCallScheduled, WebhookEventCallScheduleCancelled)
	}
	var data WebhookCallData
	if err := json.Unmarshal([]byte(`{"id":"call_1","status":"cancelled","hangup_class":"key_revoked","scheduled_at":"2026-12-02T15:00:00.000Z"}`), &data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.ScheduledAt == nil || *data.ScheduledAt != "2026-12-02T15:00:00.000Z" || *data.HangupClass != "key_revoked" {
		t.Errorf("unexpected data: %+v", data)
	}
}

func TestCallsTransfer_InsufficientCredits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		w.Write([]byte(`{"error":"insufficient_credits","message":"Transfers need credits on the workspace. Current balance: 0.","creditsNeeded":1,"currentBalance":0}`))
	}))
	defer server.Close()

	client := NewClient("test-api-key", WithBaseURL(server.URL))
	_, err := client.Calls.Transfer(context.Background(), "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f", nil)
	if !IsInsufficientCreditsError(err) {
		t.Fatalf("expected InsufficientCreditsError, got %T", err)
	}
}

func TestCall_DecodesFailedTransferAndFallback(t *testing.T) {
	var call Call
	payload := strings.Replace(strings.Replace(callTransferPendingJSON,
		`"transfer": {"to": "+15555550102", "status": "pending", "failureReason": null}`,
		`"transfer": {"to": "+15555550102", "status": "failed", "failureReason": "no_answer"}`, 1),
		`"agentFallback": false`, `"agentFallback": true`, 1)
	if err := json.Unmarshal([]byte(payload), &call); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !call.AgentFallback {
		t.Errorf("expected AgentFallback true")
	}
	if call.Transfer == nil || call.Transfer.Status != CallTransferStatusFailed ||
		call.Transfer.FailureReason == nil || *call.Transfer.FailureReason != CallTransferFailureReasonNoAnswer {
		t.Errorf("unexpected Transfer %+v", call.Transfer)
	}

	var plain Call
	if err := json.Unmarshal([]byte(callRingingJSON), &plain); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if plain.AgentKind != nil || plain.AgentFallback || plain.Transfer != nil {
		t.Errorf("expected no AgentKind, AgentFallback or Transfer, got %+v", plain)
	}
}

func TestWebhookCallData_DecodesAgentKindAndTransfer(t *testing.T) {
	var call WebhookCallData
	if err := json.Unmarshal([]byte(`{"id":"c","object":"call","agent_kind":"sip","agent_fallback":true,`+
		`"transfer":{"to":"+15555550102","status":"completed","failure_reason":null}}`), &call); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if call.AgentKind == nil || *call.AgentKind != VoiceAgentKindSip || !call.AgentFallback {
		t.Errorf("unexpected AgentKind/AgentFallback %v/%v", call.AgentKind, call.AgentFallback)
	}
	if call.Transfer == nil || call.Transfer.To != "+15555550102" || call.Transfer.Status != CallTransferStatusCompleted || call.Transfer.FailureReason != nil {
		t.Errorf("unexpected Transfer %+v", call.Transfer)
	}
}
