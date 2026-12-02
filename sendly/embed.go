package sendly

import "context"

// EmbedComponent is a component an embed session may show.
// EmbedComponentCallButton is shown disabled until calling from an embed is
// available.
type EmbedComponent string

const (
	EmbedComponentConversation       EmbedComponent = "conversation"
	EmbedComponentInbox              EmbedComponent = "inbox"
	EmbedComponentVerificationStatus EmbedComponent = "verification-status"
	EmbedComponentCallButton         EmbedComponent = "call-button"
)

// EmbedThemeInput sets how embedded components look. Leave a field empty for
// its default: Sendly's accent, "system" appearance and "md" radius.
type EmbedThemeInput struct {
	AccentColor string `json:"accentColor,omitempty"`
	Appearance  string `json:"appearance,omitempty"`
	Radius      string `json:"radius,omitempty"`
}

// EmbedTheme is the theme a session resolved. AccentColor is nil for the
// default accent.
type EmbedTheme struct {
	AccentColor *string `json:"accentColor"`
	Appearance  string  `json:"appearance"`
	Radius      string  `json:"radius"`
}

// CreateEmbedSessionRequest is the request for EmbedService.CreateSession.
// ContactPhone is required when Components includes
// EmbedComponentConversation. AllowedOrigins takes 1 to 5 https origins,
// scheme and host only. ExpiresInMinutes is 15 when zero and 60 at most.
// WorkspaceID, with an enterprise master key, targets a workspace the
// enterprise owns.
type CreateEmbedSessionRequest struct {
	Components       []EmbedComponent `json:"components"`
	AllowedOrigins   []string         `json:"allowedOrigins"`
	ContactPhone     string           `json:"contactPhone,omitempty"`
	WorkspaceID      string           `json:"workspaceId,omitempty"`
	ExpiresInMinutes int              `json:"expiresInMinutes,omitempty"`
	ReadOnly         bool             `json:"readOnly,omitempty"`
	Theme            *EmbedThemeInput `json:"theme,omitempty"`
}

// EmbedSession is a short-lived session for showing Sendly components inside
// your own app. Hand Token or a URL from URLs to the browser, never your API
// key. URLs maps each component to a ready-to-frame page.
type EmbedSession struct {
	Object         string            `json:"object"`
	ID             string            `json:"id"`
	Token          string            `json:"token"`
	WorkspaceID    string            `json:"workspaceId"`
	Components     []EmbedComponent  `json:"components"`
	AllowedOrigins []string          `json:"allowedOrigins"`
	ContactPhone   *string           `json:"contactPhone"`
	ReadOnly       bool              `json:"readOnly"`
	Theme          EmbedTheme        `json:"theme"`
	URLs           map[string]string `json:"urls"`
	TestMode       bool              `json:"testMode"`
	ExpiresAt      string            `json:"expiresAt"`
	CreatedAt      string            `json:"createdAt"`
}

// EmbedService creates sessions that show Sendly components (a conversation,
// an inbox, the verification status) inside your own app. Needs the sms:read
// and sms:send scopes. While embedded components are off for the account,
// CreateSession fails with a *NotFoundError (Code "embed_not_enabled").
type EmbedService struct {
	client *Client
}

// CreateSession creates an embed session.
func (s *EmbedService) CreateSession(ctx context.Context, req *CreateEmbedSessionRequest) (*EmbedSession, error) {
	if req == nil || len(req.Components) == 0 {
		return nil, &ValidationError{APIError: APIError{Message: "at least one component is required"}}
	}
	if len(req.AllowedOrigins) == 0 {
		return nil, &ValidationError{APIError: APIError{Message: "at least one allowed origin is required"}}
	}
	for _, c := range req.Components {
		if c == EmbedComponentConversation && req.ContactPhone == "" {
			return nil, &ValidationError{APIError: APIError{Message: "contactPhone is required for the conversation component"}}
		}
	}

	var resp EmbedSession
	if err := s.client.request(ctx, "POST", "/embed/sessions", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
