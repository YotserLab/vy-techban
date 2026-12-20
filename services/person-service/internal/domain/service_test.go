package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	persons map[string]*Person
	rels    []Relationship
}

func newFakeStore() *fakeStore {
	return &fakeStore{persons: map[string]*Person{}}
}

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) CreatePerson(_ context.Context, p *Person) error {
	for _, e := range f.persons {
		if e.ProviderID == p.ProviderID && e.Document == p.Document {
			return ErrConflict
		}
	}
	cp := *p
	f.persons[p.ID] = &cp
	return nil
}

func (f *fakeStore) GetPerson(_ context.Context, providerID, id string) (*Person, error) {
	p, ok := f.persons[id]
	if !ok || p.ProviderID != providerID {
		return nil, ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) ListPersons(_ context.Context, providerID, _ string) ([]Person, error) {
	var out []Person
	for _, p := range f.persons {
		if p.ProviderID == providerID {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (f *fakeStore) CreateRelationship(_ context.Context, _ string, r *Relationship) error {
	f.rels = append(f.rels, *r)
	return nil
}

func (f *fakeStore) ListRelationships(_ context.Context, _, personID string) ([]Relationship, error) {
	var out []Relationship
	for _, r := range f.rels {
		if r.PersonID == personID || r.RelatedID == personID {
			out = append(out, r)
		}
	}
	return out, nil
}

// TEN-R05/TEN-R10: valid directory input creates an active tenant person with only minimised fields.
func TestCreatePerson(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	p, err := s.CreatePerson(ctx, "prv1", "", "pf", "Ada Lovelace", "12345678900", "ada@x.dev")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.Status != "active" || p.ID == "" || p.ProviderID != "prv1" {
		t.Fatalf("unexpected person: %+v", p)
	}
}

// TEN-R05: kind, name and document are mandatory and kind is closed.
func TestCreatePersonValidation(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	for _, tc := range []struct {
		name             string
		kind, pname, doc string
	}{
		{"empty kind", "", "Ada", "1"},
		{"bad kind", "xx", "Ada", "1"},
		{"empty name", "pf", "", "1"},
		{"empty document", "pf", "Ada", ""},
	} {
		if _, err := s.CreatePerson(ctx, "prv1", "", tc.kind, tc.pname, tc.doc, ""); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: want ErrInvalidInput, got %v", tc.name, err)
		}
	}
}

// TEN-R06/TEN-R07: document uniqueness is per provider and never crosses tenants.
func TestCreatePersonDuplicateDocument(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	if _, err := s.CreatePerson(ctx, "prv1", "", "pf", "Ada", "42", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePerson(ctx, "prv1", "", "pf", "Other", "42", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("same tenant+document: want ErrConflict, got %v", err)
	}
	// Same document under another tenant is allowed (tenant isolation).
	if _, err := s.CreatePerson(ctx, "prv2", "", "pf", "Other", "42", ""); err != nil {
		t.Fatalf("different tenant: %v", err)
	}
}

func TestAddRelationship(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	a, _ := s.CreatePerson(ctx, "prv1", "", "pf", "A", "1", "")
	b, _ := s.CreatePerson(ctx, "prv1", "", "pj", "B", "2", "")

	rel, err := s.AddRelationship(ctx, "prv1", a.ID, b.ID, "socio")
	if err != nil {
		t.Fatalf("add relationship: %v", err)
	}
	if rel.PersonID != a.ID || rel.RelatedID != b.ID {
		t.Fatalf("unexpected relationship: %+v", rel)
	}
}

// TEN-R08: self, empty-kind, missing-person and cross-tenant relationships are rejected.
func TestAddRelationshipGuards(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	a, _ := s.CreatePerson(ctx, "prv1", "", "pf", "A", "1", "")
	b, _ := s.CreatePerson(ctx, "prv1", "", "pj", "B", "2", "")

	if _, err := s.AddRelationship(ctx, "prv1", a.ID, a.ID, "socio"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("self relationship: want ErrInvalidInput, got %v", err)
	}
	if _, err := s.AddRelationship(ctx, "prv1", a.ID, b.ID, ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty kind: want ErrInvalidInput, got %v", err)
	}
	if _, err := s.AddRelationship(ctx, "prv1", a.ID, "nope", "socio"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing related: want ErrNotFound, got %v", err)
	}
	// Person from another tenant must not be linkable.
	c, _ := s.CreatePerson(ctx, "prv2", "", "pf", "C", "3", "")
	if _, err := s.AddRelationship(ctx, "prv1", a.ID, c.ID, "socio"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant link: want ErrNotFound, got %v", err)
	}
}

// TEN-R09: one relationship is visible from both endpoint persons.
func TestListRelationshipsBidirectional(t *testing.T) {
	s := NewService(newFakeStore())
	ctx := context.Background()

	a, _ := s.CreatePerson(ctx, "prv1", "", "pf", "A", "1", "")
	b, _ := s.CreatePerson(ctx, "prv1", "", "pj", "B", "2", "")
	if _, err := s.AddRelationship(ctx, "prv1", a.ID, b.ID, "socio"); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{a.ID, b.ID} {
		rels, err := s.ListRelationships(ctx, "prv1", id)
		if err != nil {
			t.Fatal(err)
		}
		if len(rels) != 1 {
			t.Fatalf("person %s: want 1 relationship, got %d", id, len(rels))
		}
	}
}
