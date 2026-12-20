package domain

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeStore struct {
	settings map[string]*Setting
	history  []Setting
	refs     map[string]*Ref
	windows  map[string]*MaintenanceWindow
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		settings: map[string]*Setting{},
		refs:     map[string]*Ref{},
		windows:  map[string]*MaintenanceWindow{},
	}
}

func settingKey(ownerKind, ownerID, key string) string { return ownerKind + ":" + ownerID + ":" + key }

func (f *fakeStore) Ping(context.Context) error { return nil }

func (f *fakeStore) UpsertSetting(_ context.Context, s *Setting) error {
	cp := *s
	f.settings[settingKey(s.OwnerKind, s.OwnerID, s.Key)] = &cp
	f.history = append(f.history, cp)
	return nil
}

func (f *fakeStore) ListSettings(_ context.Context, ownerKind, ownerID string) ([]Setting, error) {
	var out []Setting
	for _, s := range f.settings {
		if s.OwnerKind == ownerKind && s.OwnerID == ownerID {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (f *fakeStore) SettingHistory(_ context.Context, ownerKind, ownerID, key string) ([]Setting, error) {
	var out []Setting
	for _, s := range f.history {
		if s.OwnerKind == ownerKind && s.OwnerID == ownerID && s.Key == key {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeStore) CurrentVersion(_ context.Context, ownerKind, ownerID, key string) (string, int, error) {
	if s, ok := f.settings[settingKey(ownerKind, ownerID, key)]; ok {
		return s.ID, s.Version, nil
	}
	return "", 0, nil
}

func (f *fakeStore) CreateRef(_ context.Context, providerID string, r *Ref) error {
	for key, existing := range f.refs {
		if strings.HasPrefix(key, providerID+":") && existing.Kind == r.Kind && existing.Code == r.Code {
			return ErrConflict
		}
	}
	cp := *r
	f.refs[providerID+":"+r.ID] = &cp
	return nil
}

func (f *fakeStore) ListRefs(_ context.Context, providerID, kind string) ([]Ref, error) {
	var out []Ref
	for key, r := range f.refs {
		if strings.HasPrefix(key, providerID+":") && (kind == "" || r.Kind == kind) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeStore) UpdateRef(_ context.Context, providerID, id string, name *string, active *bool) (*Ref, error) {
	r, ok := f.refs[providerID+":"+id]
	if !ok {
		return nil, ErrNotFound
	}
	if name != nil {
		r.Name = *name
	}
	if active != nil {
		r.Active = *active
	}
	return r, nil
}

func (f *fakeStore) CreateWindow(_ context.Context, w *MaintenanceWindow) error {
	cp := *w
	f.windows[w.ProviderID+":"+w.ID] = &cp
	return nil
}

func (f *fakeStore) ListWindows(_ context.Context, providerID string) ([]MaintenanceWindow, error) {
	var out []MaintenanceWindow
	for key, w := range f.windows {
		if strings.HasPrefix(key, providerID+":") {
			out = append(out, *w)
		}
	}
	return out, nil
}

func (f *fakeStore) CloseWindow(_ context.Context, providerID, id string) error {
	w, ok := f.windows[providerID+":"+id]
	if !ok {
		return ErrNotFound
	}
	w.Status = "closed"
	return nil
}

func TestSettingUpsertIncrementsVersionAndHistory(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	// WHL-R01/WHL-R02: closed key catalog, bounded value and monotonic history.
	first, err := svc.UpsertSetting(ctx, "provider", "prv1", "brand.name", "One", "op")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.UpsertSetting(ctx, "provider", "prv1", "brand.name", "Two", "op")
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || second.Version != 2 || first.ID != second.ID {
		t.Fatalf("versions not incremental on same row: %+v then %+v", first, second)
	}
	history, err := svc.SettingHistory(ctx, "provider", "prv1", "brand.name")
	if err != nil || len(history) != 2 {
		t.Fatalf("history len=%d err=%v", len(history), err)
	}
	if _, err := svc.UpsertSetting(ctx, "provider", "prv1", "unknown.key", "x", "op"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown key: want ErrInvalidInput, got %v", err)
	}
}

func TestReferenceCatalogValidationAndUpdate(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	// WHL-R03/WHL-R04: supported kinds start active and code is unique per tenant/kind.
	ref, err := svc.CreateRef(ctx, "prv1", "bank", "001", "Banco Um", "")
	if err != nil {
		t.Fatal(err)
	}
	if !ref.Active {
		t.Fatalf("reference should start active: %+v", ref)
	}
	if _, err := svc.CreateRef(ctx, "prv1", "bank", "001", "Again", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate ref: want ErrConflict, got %v", err)
	}
	if _, err := svc.CreateRef(ctx, "prv1", "unsupported", "x", "X", ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad kind: want ErrInvalidInput, got %v", err)
	}
	// WHL-R05: updates are limited to name and active flag in the tenant.
	active := false
	updated, err := svc.UpdateRef(ctx, "prv1", ref.ID, nil, &active)
	if err != nil || updated.Active {
		t.Fatalf("update: %+v err=%v", updated, err)
	}
	if _, err := svc.ListRefs(ctx, "prv1", "bad-kind"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("list bad kind: want ErrInvalidInput, got %v", err)
	}
}

func TestMaintenanceWindowLifecycle(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	// WHL-R06/WHL-R07: end must be after start and close preserves the row.
	w, err := svc.CreateWindow(ctx, "prv1", "deploy", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if w.Status != "scheduled" {
		t.Fatalf("unexpected status: %+v", w)
	}
	if _, err := svc.CreateWindow(ctx, "prv1", "bad", "2026-01-01T11:00:00Z", "2026-01-01T10:00:00Z"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid interval: want ErrInvalidInput, got %v", err)
	}
	if err := svc.CloseWindow(ctx, "prv1", w.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.CloseWindow(ctx, "other", w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant close: want ErrNotFound, got %v", err)
	}
}
