// Package upstream implements driven ports backed by sibling services
// (provider-service, authz-service) over internal REST.
package upstream

import (
	"context"
	"fmt"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/authn-service/internal/domain"
)

// ProviderDirectory resolves provider slugs via provider-service.
type ProviderDirectory struct {
	baseURL string
	client  *platform.ResilientClient
}

func NewProviderDirectory(baseURL string) *ProviderDirectory {
	return &ProviderDirectory{baseURL: baseURL, client: platform.NewResilientClient("provider")}
}

func (d *ProviderDirectory) ResolveSlug(ctx context.Context, slug string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := d.client.DoJSON(ctx, http.MethodGet,
		fmt.Sprintf("%s/internal/v1/providers/by-slug/%s", d.baseURL, slug), nil, &out)
	if err != nil {
		return "", err
	}
	return out.ID, nil
}

// TokenMinter mints access tokens via authz-service.
type TokenMinter struct {
	baseURL string
	client  *platform.ResilientClient
}

func NewTokenMinter(baseURL string) *TokenMinter {
	return &TokenMinter{baseURL: baseURL, client: platform.NewResilientClient("authz")}
}

func (m *TokenMinter) Mint(ctx context.Context, req domain.MintRequest) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := m.client.DoJSON(ctx, http.MethodPost,
		m.baseURL+"/internal/v1/tokens", map[string]string{
			"userId":     req.UserID,
			"providerId": req.ProviderID,
			"partnerId":  req.PartnerID,
			"role":       req.Role,
			"sessionId":  req.SessionID,
		}, &out)
	if err != nil {
		return "", err
	}
	return out.Token, nil
}
