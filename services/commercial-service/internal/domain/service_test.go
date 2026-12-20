package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	reps      map[string]*Representative
	proposals map[string]*Proposal
	tariffs   map[string]*Tariff
	leads     map[string]*Lead
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		reps:      map[string]*Representative{},
		proposals: map[string]*Proposal{},
		tariffs:   map[string]*Tariff{},
		leads:     map[string]*Lead{},
	}
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreateRepresentative(_ context.Context, r *Representative) error {
	for _, e := range f.reps {
		if e.ProviderID == r.ProviderID && e.Code == r.Code {
			return ErrConflict
		}
	}
	cp := *r
	f.reps[r.ID] = &cp
	return nil
}

func (f *fakeStore) ListRepresentatives(_ context.Context, providerID string) ([]Representative, error) {
	var out []Representative
	for _, r := range f.reps {
		if r.ProviderID == providerID {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeStore) CreateProposal(_ context.Context, p *Proposal) error {
	cp := *p
	f.proposals[p.ID] = &cp
	return nil
}

func (f *fakeStore) ListProposals(_ context.Context, providerID, status string) ([]Proposal, error) {
	var out []Proposal
	for _, p := range f.proposals {
		if p.ProviderID == providerID && (status == "" || p.Status == status) {
			out = append(out, *p)
		}
	}
	return out, nil
}

// DecideProposal mirrors the atomic conditional update of the real
// adapter: succeeds only when the current status is in allowedFrom.
func (f *fakeStore) DecideProposal(_ context.Context, providerID, id, status string, allowedFrom []string, actorID, reason, at string) error {
	p, ok := f.proposals[id]
	if !ok || p.ProviderID != providerID {
		return ErrNotFound
	}
	for _, src := range allowedFrom {
		if p.Status == src {
			p.Status, p.DecidedBy, p.DecidedAt, p.UpdatedAt = status, actorID, at, at
			if reason != "" {
				p.Reason = reason
			}
			return nil
		}
	}
	return ErrInvalidTransition
}

func (f *fakeStore) CreateTariff(_ context.Context, t *Tariff) error {
	for _, e := range f.tariffs {
		if e.ProviderID == t.ProviderID && e.Name == t.Name && e.Level == t.Level && e.Version == t.Version {
			return ErrConflict
		}
	}
	cp := *t
	f.tariffs[t.ID] = &cp
	return nil
}

func (f *fakeStore) ListTariffs(_ context.Context, providerID string) ([]Tariff, error) {
	var out []Tariff
	for _, t := range f.tariffs {
		if t.ProviderID == providerID {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (f *fakeStore) CreateLead(_ context.Context, l *Lead) error {
	cp := *l
	f.leads[l.ID] = &cp
	return nil
}

func (f *fakeStore) ListLeads(_ context.Context, providerID, stage string) ([]Lead, error) {
	var out []Lead
	for _, l := range f.leads {
		if l.ProviderID == providerID && (stage == "" || l.Stage == stage) {
			out = append(out, *l)
		}
	}
	return out, nil
}

func (f *fakeStore) SetLeadStage(_ context.Context, providerID, id, stage, at string) error {
	l, ok := f.leads[id]
	if !ok || l.ProviderID != providerID {
		return ErrNotFound
	}
	l.Stage, l.UpdatedAt = stage, at
	return nil
}

// COM-R01
func TestCreateRepresentative(t *testing.T) {
	s := NewService(newFakeStore())
	r, err := s.CreateRepresentative(context.Background(), "prv1", "", "", "Ana", "REP-01")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if r.Status != "active" || r.Code != "REP-01" {
		t.Fatalf("unexpected rep: %+v", r)
	}
}

// COM-R02
func TestRepresentativeUniqueCodePerTenant(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()
	if _, err := s.CreateRepresentative(ctx, "prv1", "", "", "Ana", "REP-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRepresentative(ctx, "prv1", "", "", "Bia", "REP-01"); !errors.Is(err, ErrConflict) {
		t.Fatalf("dup code same tenant: want ErrConflict, got %v", err)
	}
	if _, err := s.CreateRepresentative(ctx, "prv2", "", "", "Bia", "REP-01"); err != nil {
		t.Fatalf("same code other tenant: %v", err)
	}
}

// COM-R03, COM-R04, COM-R05
func TestProposalDecisionFlow(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	p, err := s.CreateProposal(ctx, "prv1", "", "", "Tarifa especial", nil, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "submitted" {
		t.Fatalf("want submitted, got %s", p.Status)
	}

	if err := s.DecideProposal(ctx, "prv1", p.ID, "approved", "admin-1", "ok"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	// Second decision must fail (monolith rule: invalid transition -> 409).
	if err := s.DecideProposal(ctx, "prv1", p.ID, "rejected", "admin-1", ""); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("second decision: want ErrInvalidTransition, got %v", err)
	}
}

// COM-R04, COM-R05
func TestDecideProposalGuards(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	p, _ := s.CreateProposal(ctx, "prv1", "", "", "X", nil, "u")
	if err := s.DecideProposal(ctx, "prv1", p.ID, "bogus", "a", ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad status: want ErrInvalidInput, got %v", err)
	}
	if err := s.DecideProposal(ctx, "prv1", "nope", "approved", "a", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
	// Cross-tenant decision must not find the proposal.
	if err := s.DecideProposal(ctx, "prv2", p.ID, "approved", "a", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant: want ErrNotFound, got %v", err)
	}
}

// COM-R06, COM-R07
func TestCreateTariffValidation(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	tr, err := s.CreateTariff(ctx, "prv1", "", "padrao", 1, 250, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Version != 1 {
		t.Fatalf("version<=0 must default to 1, got %d", tr.Version)
	}
	for _, tc := range []struct {
		name                       string
		tname                      string
		level, bps, fixed, version int
	}{
		{"empty name", "", 0, 0, 0, 1},
		{"negative level", "x", -1, 0, 0, 1},
		{"bps over 100%", "x", 0, 10001, 0, 1},
		{"negative fixed", "x", 0, 0, -5, 1},
	} {
		if _, err := s.CreateTariff(ctx, "prv1", "", tc.tname, tc.level, tc.bps, tc.fixed, tc.version); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: want ErrInvalidInput, got %v", tc.name, err)
		}
	}
	// Same (name, level, version) in tenant -> conflict; new version OK.
	if _, err := s.CreateTariff(ctx, "prv1", "", "padrao", 1, 300, 0, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("dup tariff: want ErrConflict, got %v", err)
	}
	if _, err := s.CreateTariff(ctx, "prv1", "", "padrao", 1, 300, 0, 2); err != nil {
		t.Fatalf("new version: %v", err)
	}
}

// COM-R08, COM-R09
func TestLeadLifecycle(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	l, err := s.CreateLead(ctx, "prv1", "", "Lead A", "sul", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Stage != "prospect" {
		t.Fatalf("want prospect, got %s", l.Stage)
	}
	if err := s.SetLeadStage(ctx, "prv1", l.ID, "negotiation"); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := s.SetLeadStage(ctx, "prv1", l.ID, "bogus"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad stage: want ErrInvalidInput, got %v", err)
	}
	if err := s.SetLeadStage(ctx, "prv1", "nope", "won"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
}

// COM-R03
func TestProposalBuilderRejectsInvalidAggregate(t *testing.T) {
	if _, err := NewProposalBuilder("", "title").Build(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("empty provider: err = %v, want ErrInvalidInput", err)
	}
	if _, err := NewProposalBuilder("prov", "   ").Build(); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("blank title: err = %v, want ErrInvalidInput", err)
	}
	p, err := NewProposalBuilder("prov", "  Tariff exception  ").Build()
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Tariff exception" || p.Status != "submitted" || p.ID == "" {
		t.Errorf("built proposal = %+v", p)
	}
}
