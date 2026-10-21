// Package upstream holds outbound REST clients to sibling services.
// Link orchestrates charge-service's internal API to create payments.
package upstream

import (
	"context"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
	"github.com/yotserlab/vy-techban-ms/services/link-service/internal/domain"
)

// ChargeClient implements domain.PaymentCreator against charge-service's
// internal endpoint. Retries are safe: charge deduplicates on the
// idempotency key this service supplies.
type ChargeClient struct {
	base   string
	client *platform.ResilientClient
}

func NewChargeClient(baseURL string) *ChargeClient {
	return &ChargeClient{base: baseURL, client: platform.NewResilientClient("charge")}
}

func (c *ChargeClient) CreatePayment(ctx context.Context, req domain.PaymentRequest) (domain.PaymentResult, error) {
	var res struct {
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
		Replayed bool `json:"replayed"`
	}
	err := c.client.DoJSONIdempotent(ctx, http.MethodPost,
		c.base+"/internal/v1/payments", req, &res)
	return domain.PaymentResult{
		ID: res.Payment.ID, Status: res.Payment.Status, Replayed: res.Replayed,
	}, err
}
