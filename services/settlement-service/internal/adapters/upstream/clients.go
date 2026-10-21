// Package upstream holds outbound REST clients to sibling services.
// Settlement credits wallet accounts and reads captured payments.
package upstream

import (
	"context"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/settlement-service/internal/domain"
)

// WalletClient implements domain.WalletCreditor via wallet-service's
// internal entry endpoint (which enforces tenant ownership). Retries
// are safe: the ledger deduplicates postings by payment_id.
type WalletClient struct {
	base   string
	client *platform.ResilientClient
}

func NewWalletClient(baseURL string) *WalletClient {
	return &WalletClient{base: baseURL, client: platform.NewResilientClient("wallet")}
}

func (c *WalletClient) PostEntry(ctx context.Context, providerID, accountID, direction string,
	amountCents int64, reference, paymentID string) error {
	return c.client.DoJSONIdempotent(ctx, http.MethodPost,
		c.base+"/internal/v1/entries", map[string]any{
			"providerId": providerID, "accountId": accountID, "direction": direction,
			"amountCents": amountCents, "reference": reference, "paymentId": paymentID,
		}, nil)
}

// ChargeClient implements domain.ChargeReader via charge-service's
// internal payments list.
type ChargeClient struct {
	base   string
	client *platform.ResilientClient
}

func NewChargeClient(baseURL string) *ChargeClient {
	return &ChargeClient{base: baseURL, client: platform.NewResilientClient("charge")}
}

func (c *ChargeClient) ListPayments(ctx context.Context, providerID, status string) ([]domain.ChargePayment, error) {
	var res struct {
		Payments []domain.ChargePayment `json:"payments"`
	}
	err := c.client.DoJSON(ctx, http.MethodGet,
		c.base+"/internal/v1/payments?providerId="+providerID+"&status="+status, nil, &res)
	return res.Payments, err
}
