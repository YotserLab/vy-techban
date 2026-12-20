package domain

import (
	"strings"

	"github.com/yotserlab/vy-techban-ms/pkg/platform"
)

// ProposalBuilder builds a Proposal step by step while keeping the
// aggregate's construction invariants in one place.
type ProposalBuilder struct {
	providerID  string
	partnerID   string
	personID    string
	title       string
	amountCents *int64
	createdBy   string
}

func NewProposalBuilder(providerID, title string) *ProposalBuilder {
	return &ProposalBuilder{providerID: providerID, title: title}
}

func (b *ProposalBuilder) WithPartner(partnerID string) *ProposalBuilder {
	b.partnerID = partnerID
	return b
}

func (b *ProposalBuilder) WithPerson(personID string) *ProposalBuilder {
	b.personID = personID
	return b
}

func (b *ProposalBuilder) WithAmountCents(amountCents *int64) *ProposalBuilder {
	b.amountCents = amountCents
	return b
}

func (b *ProposalBuilder) CreatedBy(createdBy string) *ProposalBuilder {
	b.createdBy = createdBy
	return b
}

// Build validates the mandatory proposal invariant before assigning the
// generated identity and lifecycle timestamps.
func (b *ProposalBuilder) Build() (*Proposal, error) {
	title := strings.TrimSpace(b.title)
	// COM-R03
	if b.providerID == "" || title == "" {
		return nil, ErrInvalidInput
	}
	now := nowRFC3339()
	return &Proposal{
		ID: platform.NewID(), ProviderID: b.providerID, PartnerID: b.partnerID,
		PersonID: b.personID, Title: title, AmountCents: b.amountCents,
		Status: "submitted", CreatedBy: b.createdBy, CreatedAt: now, UpdatedAt: now,
	}, nil
}
