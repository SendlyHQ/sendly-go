// Package sendly provides a Go client for the Sendly SMS API.
package sendly

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const (
	// DefaultBaseURL is the default Sendly API base URL.
	DefaultBaseURL = "https://sendly.live/api/v1"
	// DefaultTimeout is the default HTTP client timeout.
	DefaultTimeout = 30 * time.Second
	// Version is the SDK version.
	Version = "4.9.0"
)

// Client is the Sendly API client.
type Client struct {
	// BaseURL is the API base URL.
	BaseURL string
	// APIKey is the authentication key.
	APIKey string
	// HTTPClient is the underlying HTTP client.
	HTTPClient *http.Client
	// MaxRetries is the maximum number of retry attempts.
	MaxRetries int
	// Timeout is the request timeout.
	Timeout time.Duration
	// Debug enables debug logging.
	Debug bool
	// OrganizationID is the organization ID for multi-workspace support.
	OrganizationID string

	// Messages provides access to message operations.
	Messages *MessagesService
	// Webhooks provides access to webhook management operations.
	Webhooks *WebhooksService
	// Account provides access to account operations.
	Account *AccountService
	// Verify provides access to OTP verification operations.
	Verify *VerifyService
	// Templates provides access to SMS template management.
	Templates *TemplatesService
	// Campaigns provides access to campaign operations.
	Campaigns *CampaignsService
	// Contacts provides access to contact management.
	Contacts *ContactsService
	// Numbers provides access to buying and managing phone numbers.
	Numbers *NumbersService
	// TenDlc provides access to local-number texting registration (brands, campaigns, number assignments).
	TenDlc *TenDlcService
	// Media provides access to media upload operations.
	Media *MediaService
	// Conversations provides access to conversation operations.
	Conversations *ConversationsService
	// Labels provides access to label operations.
	Labels *LabelsService
	// Drafts provides access to draft operations.
	Drafts *DraftsService
	// Rules provides access to rule operations.
	Rules *RulesService
	// Enterprise provides access to enterprise management operations.
	Enterprise *EnterpriseService
	// BusinessUpgrade provides access to the toll-free entity-upgrade flow.
	BusinessUpgrade *BusinessUpgradeService
	// Links provides access to branded URL-shortening operations.
	Links *LinksService
	// WhatsApp provides access to WhatsApp channel operations (signup, senders, templates, windows).
	WhatsApp *WhatsAppService
	// RCS provides access to RCS channel operations (registration, agents, capability checks).
	RCS *RCSService
	// Calls provides access to phone calls handled by your AI agents (place, list, inspect, end, recordings).
	Calls *CallsService
	// Voice configures voice: numbers, emergency addresses, AI agents and their voices.
	Voice *VoiceService
	// Embed creates short-lived sessions that show Sendly components inside your own app.
	Embed *EmbedService
	// ShortCodes lists the workspace's short codes and manages its short code application.
	ShortCodes *ShortCodesService

	rateLimiter *rate.Limiter
}

// ClientOption is a function that configures the client.
type ClientOption func(*Client)

// WithBaseURL sets a custom base URL.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		c.BaseURL = baseURL
	}
}

// WithTimeout sets the request timeout.
func WithTimeout(timeout time.Duration) ClientOption {
	return func(c *Client) {
		c.Timeout = timeout
		c.HTTPClient.Timeout = timeout
	}
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.HTTPClient = httpClient
	}
}

// WithMaxRetries sets the maximum number of retries.
func WithMaxRetries(maxRetries int) ClientOption {
	return func(c *Client) {
		c.MaxRetries = maxRetries
	}
}

// WithDebug enables debug mode.
func WithDebug(debug bool) ClientOption {
	return func(c *Client) {
		c.Debug = debug
	}
}

// WithOrganizationID sets the organization ID.
func WithOrganizationID(id string) ClientOption {
	return func(c *Client) {
		c.OrganizationID = id
	}
}

// NewClient creates a new Sendly API client.
func NewClient(apiKey string, opts ...ClientOption) *Client {
	c := &Client{
		BaseURL: DefaultBaseURL,
		APIKey:  apiKey,
		HTTPClient: &http.Client{
			Timeout: DefaultTimeout,
		},
		MaxRetries:  3,
		Timeout:     DefaultTimeout,
		rateLimiter: rate.NewLimiter(rate.Every(time.Second), 10), // 10 requests per second
	}

	for _, opt := range opts {
		opt(c)
	}

	if c.OrganizationID == "" {
		c.OrganizationID = os.Getenv("SENDLY_ORG_ID")
	}

	c.Messages = &MessagesService{client: c}
	c.Webhooks = &WebhooksService{client: c}
	c.Account = &AccountService{client: c}
	c.Verify = &VerifyService{client: c, Sessions: &SessionsService{client: c}}
	c.Templates = &TemplatesService{client: c}
	c.Campaigns = &CampaignsService{client: c}
	c.Contacts = &ContactsService{client: c, Lists: &ContactListsService{client: c}}
	c.Numbers = &NumbersService{client: c}
	c.TenDlc = &TenDlcService{client: c}
	c.Conversations = &ConversationsService{client: c}
	c.Labels = &LabelsService{client: c}
	c.Drafts = &DraftsService{client: c}
	c.Rules = &RulesService{client: c}
	c.Media = &MediaService{client: c}
	c.Enterprise = &EnterpriseService{
		client:     c,
		Workspaces: &WorkspacesService{client: c},
		Webhooks:   &EnterpriseWebhooksService{client: c},
		Analytics:  &AnalyticsService{client: c},
		Settings:   &SettingsService{client: c},
		Billing:    &BillingService{client: c},
		Credits:    &CreditsService{client: c},
		Agents:     &EnterpriseAgentsService{client: c},
	}
	c.BusinessUpgrade = &BusinessUpgradeService{client: c}
	c.Links = &LinksService{client: c}
	c.WhatsApp = &WhatsAppService{
		client:    c,
		Signup:    &WhatsAppSignupService{client: c},
		Senders:   &WhatsAppSendersService{client: c},
		Templates: &WhatsAppTemplatesService{client: c},
	}
	c.RCS = &RCSService{
		client:       c,
		Agents:       &RCSAgentsService{client: c},
		Registration: &RCSRegistrationService{client: c},
		Dossier:      &RCSDossierService{client: c},
		Brands:       &RCSBrandsService{client: c},
	}
	c.Calls = &CallsService{client: c}
	c.Embed = &EmbedService{client: c}
	c.Voice = &VoiceService{
		client:        c,
		Numbers:       &VoiceNumbersService{client: c},
		Agents:        &VoiceAgentsService{client: c},
		Voices:        &VoicesService{client: c},
		CallSummaries: &VoiceCallSummariesService{client: c},
	}
	c.ShortCodes = &ShortCodesService{
		client:      c,
		Application: &ShortCodeApplicationService{client: c},
	}

	return c
}

// request performs an HTTP request against a versioned API path (relative to
// BaseURL) with retries and rate limiting.
func (c *Client) request(ctx context.Context, method, path string, body interface{}, result interface{}, opts ...RequestOption) error {
	if err := checkPathSegments(path); err != nil {
		return err
	}
	return c.requestURL(ctx, method, c.BaseURL+path, body, result, opts...)
}

func checkPathSegments(path string) error {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	for _, segment := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return &ValidationError{APIError: APIError{Message: `an ID cannot be empty, "." or ".."`}}
		}
	}
	return nil
}

// requestURL performs an HTTP request against a fully-qualified URL with
// retries and rate limiting. request builds the URL from the versioned base;
// unversioned endpoints (such as the URL shortener at /api/links) call this
// directly with an absolute URL.
func (c *Client) requestURL(ctx context.Context, method, fullURL string, body interface{}, result interface{}, opts ...RequestOption) error {
	cfg := newRequestConfig(opts)

	callerKey, err := normalizeIdempotencyKey(cfg.idempotencyKey)
	if err != nil {
		return err
	}

	idempotencyKey := callerKey
	if idempotencyKey == "" && method == "POST" && cfg.autoIdempotencyKey {
		idempotencyKey = generateIdempotencyKey()
	}

	// Wait for rate limiter
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return &NetworkError{Message: "rate limiter error", Err: err}
	}

	var lastErr error
	waitedOut := false
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		if attempt > 0 && !waitedOut {
			// Exponential backoff
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		waitedOut = false
		err := c.doRequestWithKey(ctx, method, fullURL, body, result, idempotencyKey, cfg.retryNetworkErrors)
		if err == nil {
			return nil
		}
		if decodeErr, ok := err.(*responseDecodeError); ok {
			return decodeErr.err
		}

		// Don't retry on certain errors
		if _, ok := err.(*AuthenticationError); ok {
			return err
		}
		if _, ok := err.(*ValidationError); ok {
			return err
		}
		if _, ok := err.(*NotFoundError); ok {
			return err
		}
		if _, ok := err.(*InsufficientCreditsError); ok {
			return err
		}
		if se, ok := err.(*SendlyError); ok && se.StatusCode >= 400 && se.StatusCode < 500 {
			return err
		}
		if rateErr, ok := err.(*RateLimitError); ok &&
			(!retryableRateLimit(rateErr.Code) || rateErr.RetryAfter > maxRetryWaitSeconds) {
			return err
		}
		if !cfg.retryServerErrors && isServerErrorResponse(err) {
			return err
		}
		if _, ok := err.(*NetworkError); ok && !cfg.retryNetworkErrors {
			return err
		}

		lastErr = err

		// Check for rate limit error with Retry-After
		if rateLimitErr, ok := err.(*RateLimitError); ok && attempt < c.MaxRetries {
			if rateLimitErr.RetryAfter > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(rateLimitErr.RetryAfter) * time.Second):
				}
				waitedOut = true
			}
		}
	}

	return lastErr
}

const maxRetryWaitSeconds = 60

func retryableRateLimit(code string) bool {
	switch strings.ToLower(code) {
	case "", "unknown_error", "rate_limit_exceeded", "provision_rate_limit", "too_many_concurrent_verifications":
		return true
	}
	return false
}

// doRequest performs a single HTTP request against a fully-qualified URL.
// POST requests that reach it outside the retrying pipeline still get a
// single-use auto-generated idempotency key.
func (c *Client) doRequest(ctx context.Context, method, fullURL string, body interface{}, result interface{}) error {
	idempotencyKey := ""
	if method == "POST" {
		idempotencyKey = generateIdempotencyKey()
	}
	err := c.doRequestWithKey(ctx, method, fullURL, body, result, idempotencyKey, true)
	if decodeErr, ok := err.(*responseDecodeError); ok {
		return decodeErr.err
	}
	return err
}

type responseDecodeError struct {
	err *NetworkError
}

func (e *responseDecodeError) Error() string {
	return e.err.Error()
}

// doRequestWithKey performs a single HTTP request against a fully-qualified
// URL, attaching the given idempotency key when non-empty.
func (c *Client) doRequestWithKey(ctx context.Context, method, fullURL string, body interface{}, result interface{}, idempotencyKey string, replayable bool) error {
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return &ValidationError{APIError: APIError{Message: "failed to marshal request body"}, Err: err}
		}
		bodyReader = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return &NetworkError{Message: "failed to create request", Err: err}
	}
	if !replayable {
		req.GetBody = nil
	}

	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sendly-go/"+Version)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if c.OrganizationID != "" {
		req.Header.Set("X-Organization-Id", c.OrganizationID)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return &NetworkError{Message: "request failed", Err: err}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return &NetworkError{Message: "failed to read response body", Err: err}
	}

	if resp.StatusCode >= 400 {
		return c.handleErrorResponse(resp, respBody)
	}

	if result != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, result); err != nil {
			return &responseDecodeError{err: &NetworkError{Message: "failed to unmarshal response", Err: err}}
		}
	}

	return nil
}

// handleErrorResponse converts HTTP error responses to typed errors.
func (c *Client) handleErrorResponse(resp *http.Response, body []byte) error {
	apiErr, decodeErr := decodeAPIError(body)
	if decodeErr != nil {
		apiErr = APIError{
			Code:    "UNKNOWN_ERROR",
			Message: string(body),
		}
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return &AuthenticationError{
			APIError: apiErr,
		}
	case http.StatusTooManyRequests:
		retryAfter := 0
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			retryAfter, _ = strconv.Atoi(ra)
		} else {
			for _, key := range []string{"retryAfter", "retry_after"} {
				if raw, ok := apiErr.Extra[key]; ok && json.Unmarshal(raw, &retryAfter) == nil {
					break
				}
			}
		}
		return &RateLimitError{
			APIError:   apiErr,
			RetryAfter: retryAfter,
		}
	case http.StatusPaymentRequired:
		return &InsufficientCreditsError{
			APIError: apiErr,
		}
	case http.StatusNotFound:
		return &NotFoundError{
			APIError: apiErr,
		}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return &ValidationError{
			APIError: apiErr,
		}
	default:
		return &SendlyError{
			APIError:   apiErr,
			StatusCode: resp.StatusCode,
		}
	}
}

// unversionedURL builds a fully-qualified URL at the un-versioned API root
// by stripping the trailing version segment from BaseURL, for the rare
// endpoint that does not live under /api/v1.
func (c *Client) unversionedURL(path string) string {
	base := strings.TrimSuffix(c.BaseURL, "/")
	base = strings.TrimSuffix(base, "/v1")
	return base + path
}

// buildQueryString builds a query string from parameters.
func buildQueryString(params map[string]string) string {
	if len(params) == 0 {
		return ""
	}

	values := url.Values{}
	for k, v := range params {
		if v != "" {
			values.Set(k, v)
		}
	}

	if len(values) == 0 {
		return ""
	}

	return "?" + values.Encode()
}
