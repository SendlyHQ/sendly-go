package sendly

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// EnterpriseAgentsService adds agents in one request. Reach it through
// client.Enterprise.Agents.
type EnterpriseAgentsService struct {
	client *Client
}

// AgentBusinessAddress is the business's street address.
type AgentBusinessAddress struct {
	Street   string `json:"street"`
	Address2 string `json:"address2,omitempty"`
	City     string `json:"city"`
	// State is a US state name or its two-letter code.
	State string `json:"state"`
	Zip   string `json:"zip"`
	// Country is an ISO country code. Defaults to US.
	Country string `json:"country,omitempty"`
}

// AgentBusinessContact is the person the carrier network can contact about
// the verification.
type AgentBusinessContact struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	// Phone is in E.164 format.
	Phone string `json:"phone"`
}

// AgentBusinessDetails fill the hosted opt-in page and the toll-free
// verification.
type AgentBusinessDetails struct {
	BusinessName    string               `json:"businessName"`
	DoingBusinessAs string               `json:"doingBusinessAs,omitempty"`
	Website         string               `json:"website"`
	Address         AgentBusinessAddress `json:"address"`
	Contact         AgentBusinessContact `json:"contact"`
	// BRN is, for a US business, an EIN as 12-3456789.
	BRN        string `json:"brn"`
	BRNType    string `json:"brnType,omitempty"`
	BRNCountry string `json:"brnCountry,omitempty"`
	EntityType string `json:"entityType,omitempty"`
	// UseCase is such as "Insurance Services".
	UseCase        string `json:"useCase"`
	UseCaseSummary string `json:"useCaseSummary"`
	SampleMessages string `json:"sampleMessages"`
	// OptInWorkflow, left out, describes the hosted opt-in page the
	// onboarding creates.
	OptInWorkflow         string `json:"optInWorkflow,omitempty"`
	MonthlyVolume         string `json:"monthlyVolume,omitempty"`
	AdditionalInformation string `json:"additionalInformation,omitempty"`
	AgeGatedContent       *bool  `json:"ageGatedContent,omitempty"`
}

// AgentInvite invites the agent to their workspace.
type AgentInvite struct {
	Email string `json:"email"`
	// Role is admin, member or viewer.
	Role      string `json:"role,omitempty"`
	SendEmail *bool  `json:"sendEmail,omitempty"`
}

// AgentAPIKeyOptions creates an API key for the agent's workspace.
type AgentAPIKeyOptions struct {
	Name string `json:"name,omitempty"`
	// Type is test or live.
	Type string `json:"type,omitempty"`
}

// OnboardAgentRequest is the body for EnterpriseAgentsService.Onboard.
type OnboardAgentRequest struct {
	// ExternalID is your id for the agent. The same id always returns the
	// same onboarding.
	ExternalID string               `json:"externalId"`
	Name       string               `json:"name"`
	Business   AgentBusinessDetails `json:"business"`
	// TollFreeNumber is a number already on the workspace's verification.
	// Left out, a toll-free number is bought, which costs money.
	TollFreeNumber string              `json:"tollFreeNumber,omitempty"`
	Invite         *AgentInvite        `json:"invite,omitempty"`
	APIKey         *AgentAPIKeyOptions `json:"apiKey,omitempty"`
}

// AgentOnboardingStepError says why a step failed.
type AgentOnboardingStepError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// AgentOnboardingStep is one step of an onboarding. Name is workspace,
// opt_in_page, phone_number, verification, invitation or api_key. Status is
// pending, running, completed, skipped or failed.
type AgentOnboardingStep struct {
	Name        string                    `json:"name"`
	Status      string                    `json:"status"`
	StartedAt   *string                   `json:"startedAt"`
	CompletedAt *string                   `json:"completedAt"`
	Error       *AgentOnboardingStepError `json:"error"`
}

// AgentOnboardingAPIKey is the key an onboarding created. Key, the secret,
// is set only on the first read after the api_key step completes.
type AgentOnboardingAPIKey struct {
	KeyID     string  `json:"keyId"`
	Name      *string `json:"name"`
	KeyPrefix *string `json:"keyPrefix"`
	Type      *string `json:"type"`
	Key       string  `json:"key,omitempty"`
}

// AgentOnboardingError is the step that stopped a failed onboarding, and why.
type AgentOnboardingError struct {
	Step    string `json:"step"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// AgentOnboarding is an onboarding's progress. Status is queued, running,
// completed or failed.
type AgentOnboarding struct {
	ID                 string                 `json:"id"`
	ExternalID         string                 `json:"externalId"`
	Status             string                 `json:"status"`
	WorkspaceID        *string                `json:"workspaceId"`
	OptInPageURL       *string                `json:"optInPageUrl"`
	TollFreeNumber     *string                `json:"tollFreeNumber"`
	VerificationID     *string                `json:"verificationId"`
	VerificationStatus *string                `json:"verificationStatus"`
	InvitationID       *string                `json:"invitationId"`
	InviteAcceptURL    *string                `json:"inviteAcceptUrl"`
	APIKey             *AgentOnboardingAPIKey `json:"apiKey"`
	Steps              []AgentOnboardingStep  `json:"steps"`
	Error              *AgentOnboardingError  `json:"error"`
	CreatedAt          string                 `json:"createdAt"`
	UpdatedAt          string                 `json:"updatedAt"`
	CompletedAt        *string                `json:"completedAt"`
}

// Onboard adds an agent in one request: their workspace, a hosted opt-in
// page, a toll-free number (bought, which costs money, unless the workspace
// already has one), the toll-free verification, and optionally an invitation
// and an API key. It runs in the background; read progress with Get. Sent
// again with the same ExternalID after a failure, it restarts from the failed
// step. Pass WithIdempotencyKey to supply your own key.
func (s *EnterpriseAgentsService) Onboard(ctx context.Context, req *OnboardAgentRequest, opts ...RequestOption) (*AgentOnboarding, error) {
	if req == nil || strings.TrimSpace(req.ExternalID) == "" {
		return nil, &ValidationError{APIError: APIError{Message: "externalId is required"}}
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, &ValidationError{APIError: APIError{Message: "name is required"}}
	}

	var resp AgentOnboarding
	if err := s.client.request(ctx, "POST", "/enterprise/agents", req, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Get reads an onboarding: each step's status and, for a failed step, the
// exact error.
func (s *EnterpriseAgentsService) Get(ctx context.Context, onboardingID string) (*AgentOnboarding, error) {
	if onboardingID == "" {
		return nil, &ValidationError{APIError: APIError{Message: "onboarding ID is required"}}
	}

	var resp AgentOnboarding
	if err := s.client.request(ctx, "GET", fmt.Sprintf("/enterprise/agents/%s", url.PathEscape(onboardingID)), nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
