// Package upstream holds outbound REST clients to sibling services.
// Products validates contract persons via person-service's internal API.
package upstream

import (
	"context"
	"errors"
	"net/http"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

// PersonClient implements domain.PersonChecker via person-service's
// internal lookup.
type PersonClient struct {
	base   string
	client *http.Client
}

func NewPersonClient(baseURL string) *PersonClient {
	return &PersonClient{base: baseURL, client: platform.HTTPClient()}
}

func (c *PersonClient) PersonExists(ctx context.Context, providerID, personID string) (bool, error) {
	var res map[string]any
	err := platform.DoJSON(ctx, c.client, http.MethodGet,
		c.base+"/internal/v1/persons/"+personID+"?providerId="+providerID, nil, &res)
	if err != nil {
		var ue *platform.UpstreamError
		if errors.As(err, &ue) && ue.Status == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
