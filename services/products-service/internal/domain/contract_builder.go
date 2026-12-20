package domain

import "github.com/yotserlab/vy-techban-ms/pkg/platform"

// ContractBuilder builds a Contract step by step while keeping product
// construction invariants out of the HTTP adapter and persistence port.
type ContractBuilder struct {
	providerID   string
	kind         string
	personID     string
	externalRef  string
	premiumCents *int64
}

func NewContractBuilder(providerID, kind string) *ContractBuilder {
	return &ContractBuilder{providerID: providerID, kind: kind}
}

func (b *ContractBuilder) WithPerson(personID string) *ContractBuilder {
	b.personID = personID
	return b
}

func (b *ContractBuilder) WithExternalRef(externalRef string) *ContractBuilder {
	b.externalRef = externalRef
	return b
}

func (b *ContractBuilder) WithPremiumCents(premiumCents *int64) *ContractBuilder {
	b.premiumCents = premiumCents
	return b
}

// Build validates product kind, tenant ownership and premium bounds before
// assigning identity, initial status and timestamp.
func (b *ContractBuilder) Build() (*Contract, error) {
	// PRD-R01, PRD-R05
	if b.providerID == "" || !contractKinds[b.kind] {
		return nil, ErrInvalidInput
	}
	if b.premiumCents != nil && *b.premiumCents < 0 {
		return nil, ErrInvalidInput
	}
	return &Contract{
		ID: platform.NewID(), ProviderID: b.providerID, Kind: b.kind,
		PersonID: b.personID, ExternalRef: b.externalRef, Status: "quoted",
		PremiumCents: b.premiumCents, CreatedAt: nowRFC3339(),
	}, nil
}
