package domain

import (
	"context"
	"errors"
	"testing"
)

type fakeStore struct {
	payments   map[string]*Payment
	captures   map[string]*Capture
	refunds    map[string]*Refund
	byIdem     map[string]*Payment
	idemCap    map[string]*Capture
	refundIdem map[string]*Refund
	statusSet  map[string]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		payments: map[string]*Payment{}, captures: map[string]*Capture{}, refunds: map[string]*Refund{},
		byIdem: map[string]*Payment{}, idemCap: map[string]*Capture{}, refundIdem: map[string]*Refund{},
		statusSet: map[string]string{},
	}
}

func (f *fakeStore) Ping(ctx context.Context) error { return nil }
func (f *fakeStore) CreatePayment(ctx context.Context, p *Payment) error {
	f.payments[p.ID] = p
	if p.IdempotencyKey != "" {
		f.byIdem[p.ProviderID+":"+p.IdempotencyKey] = p
	}
	return nil
}
func (f *fakeStore) FindByIdempotencyKey(ctx context.Context, providerID, key string) (*Payment, *Capture, error) {
	if c, ok := f.idemCap[providerID+":"+key]; ok {
		return f.payments[c.PaymentID], c, nil
	}
	if p, ok := f.byIdem[providerID+":"+key]; ok {
		return p, nil, nil
	}
	return nil, nil, ErrNotFound
}
func (f *fakeStore) GetPayment(ctx context.Context, providerID, id string) (*Payment, error) {
	if p, ok := f.payments[id]; ok && p.ProviderID == providerID {
		return p, nil
	}
	return nil, ErrNotFound
}
func (f *fakeStore) ListPayments(ctx context.Context, providerID, status string) ([]Payment, error) {
	return nil, nil
}
func (f *fakeStore) SetPaymentStatus(ctx context.Context, providerID, id, status string, allowedFrom []string, at string) error {
	if p, ok := f.payments[id]; ok && p.ProviderID == providerID {
		allowed := false
		for _, source := range allowedFrom {
			if p.Status == source {
				allowed = true
			}
		}
		if !allowed {
			return ErrInvalidTransition
		}
		p.Status = status
		f.statusSet[id] = status
		return nil
	}
	return ErrNotFound
}
func (f *fakeStore) CreateCapturedPayment(ctx context.Context, providerID string, p *Payment, c *Capture, idemKey string) error {
	if idemKey != "" {
		if _, ok := f.idemCap[providerID+":"+idemKey]; ok {
			return ErrConflict
		}
	}
	p.ProviderID = providerID
	f.payments[p.ID] = p
	f.captures[c.ID] = c
	if idemKey != "" {
		f.idemCap[providerID+":"+idemKey] = c
	}
	return nil
}

func (f *fakeStore) FindRefundByIdempotencyKey(ctx context.Context, providerID, key string) (*Refund, error) {
	if r, ok := f.refundIdem[providerID+":"+key]; ok {
		return r, nil
	}
	return nil, ErrNotFound
}

func (f *fakeStore) CreateRefundAndMarkPayment(ctx context.Context, refund *Refund) error {
	if _, ok := f.refundIdem[refund.ProviderID+":"+refund.IdempotencyKey]; ok {
		return ErrConflict
	}
	for _, existing := range f.refunds {
		if existing.ProviderID == refund.ProviderID && existing.PaymentID == refund.PaymentID {
			return ErrConflict
		}
	}
	p, ok := f.payments[refund.PaymentID]
	if !ok || p.ProviderID != refund.ProviderID || p.Status != "captured" {
		return ErrInvalidTransition
	}
	p.Status = "refunded"
	f.statusSet[p.ID] = "refunded"
	f.refunds[refund.ID] = refund
	f.refundIdem[refund.ProviderID+":"+refund.IdempotencyKey] = refund
	return nil
}

func (f *fakeStore) ListCaptures(ctx context.Context, providerID, personID string) ([]CaptureView, error) {
	return nil, nil
}

// PAY-R01
func TestCreatePaymentValidation(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	cases := []struct {
		name    string
		method  string
		amount  int64
		wantErr error
	}{
		{"pix ok", "pix", 1000, nil},
		{"card ok", "card", 1, nil},
		{"boleto ok", "boleto", 999, nil},
		{"bad method", "crypto", 100, ErrInvalidInput},
		{"zero amount", "pix", 0, ErrInvalidInput},
		{"negative", "pix", -5, ErrInvalidInput},
	}
	for _, c := range cases {
		p, _, err := svc.CreatePayment(ctx, "prov", "", "", c.method, c.amount, "", "", "")
		if !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
		}
		if c.wantErr == nil && p == nil {
			t.Errorf("%s: nil payment", c.name)
		}
	}
}

// PAY-R01
func TestCreatePaymentDefaults(t *testing.T) {
	svc := NewService(newFakeStore())
	p, replayed, err := svc.CreatePayment(context.Background(), "prov", "", "", "PIX", 100, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if replayed {
		t.Error("new payment flagged as replay")
	}
	if p.Status != "authorized" {
		t.Errorf("status = %q, want authorized", p.Status)
	}
	if p.Currency != "BRL" {
		t.Errorf("currency = %q, want BRL", p.Currency)
	}
	if !p.Sandbox {
		t.Error("sandbox = false, want true")
	}
	if p.Method != "pix" {
		t.Errorf("method = %q, want normalized pix", p.Method)
	}
}

// PAY-R02
func TestCreatePaymentIdempotent(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p1, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 500, "", "", "key-1")
	p2, replayed, err := svc.CreatePayment(ctx, "prov", "", "", "pix", 500, "", "", "key-1")
	if err != nil || !replayed {
		t.Fatalf("replay err = %v replayed = %v", err, replayed)
	}
	if p1.ID != p2.ID {
		t.Error("idempotent replay created a different payment")
	}
}

// PAY-R03
func TestSetPaymentStatusTransitions(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 100, "", "", "")
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "captured"); err != nil {
		t.Errorf("authorized -> captured: %v", err)
	}
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "cancelled"); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("captured -> cancelled: err = %v, want ErrInvalidTransition", err)
	}
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "refunded"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("manual captured -> refunded: err = %v, want ErrInvalidInput", err)
	}
	if _, _, err := svc.RefundPayment(ctx, "prov", p.ID, "transition-refund"); err != nil {
		t.Fatalf("refund processing: %v", err)
	}
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "failed"); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("refunded -> failed: err = %v, want ErrInvalidTransition", err)
	}
	p2, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 100, "", "", "")
	if err := svc.SetPaymentStatus(ctx, "prov", p2.ID, "cancelled"); err != nil {
		t.Errorf("authorized -> cancelled: %v", err)
	}
	for _, bad := range []string{"authorized", "pending", "bogus", ""} {
		if err := svc.SetPaymentStatus(ctx, "prov", p2.ID, bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("status %q: err = %v, want ErrInvalidInput", bad, err)
		}
	}
	if err := svc.SetPaymentStatus(ctx, "other-tenant", p.ID, "captured"); !errors.Is(err, ErrNotFound) {
		t.Error("cross-tenant status change did not return not found")
	}
}

// PAY-R04, PAY-R05
func TestCapturePayment(t *testing.T) {
	svc := NewService(newFakeStore())
	ctx := context.Background()
	p, c, replayed, err := svc.CapturePayment(ctx, "prov", "term-1", "", "", "pix", 200, "", "physical", "cap-1")
	if err != nil {
		t.Fatal(err)
	}
	if replayed || c.Channel != "physical" || c.TerminalID != "term-1" || c.PaymentID != p.ID || p.Status != "captured" {
		t.Errorf("bad capture: %+v", c)
	}
	// replay same idempotency key
	_, c2, rep2, err := svc.CapturePayment(ctx, "prov", "term-1", "", "", "pix", 200, "", "physical", "cap-1")
	if err != nil || !rep2 {
		t.Fatalf("replay err = %v replayed = %v", err, rep2)
	}
	if c2.ID != c.ID {
		t.Error("idempotent capture replay created a different capture")
	}
	// channel default + invalid
	_, c3, _, err := svc.CapturePayment(ctx, "prov", "", "", "", "pix", 100, "", "", "")
	if err != nil || c3.Channel != "digital" {
		t.Errorf("default channel = %q err = %v, want digital", c3.Channel, err)
	}
	if _, _, _, err := svc.CapturePayment(ctx, "prov", "", "", "", "pix", 100, "", "carrier-pigeon", ""); !errors.Is(err, ErrInvalidInput) {
		t.Error("invalid channel accepted")
	}
}

// PAY-R01, PAY-R04
func TestSandboxAcquirerFactoryFamilies(t *testing.T) {
	factory := NewSandboxAcquirerFactory(nil)
	for _, method := range []string{"card", "pix", "boleto"} {
		h, err := factory.Method(method)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if h.Method() != method {
			t.Errorf("handler method = %q, want %q", h.Method(), method)
		}
		auth, err := h.Authorize(AcquirerRequest{AmountCents: 1000, Currency: "BRL"})
		if err != nil || auth.Status != "authorized" {
			t.Errorf("%s authorize = %+v err = %v", method, auth, err)
		}
		capres, err := h.Capture(AcquirerRequest{AmountCents: 1000, Currency: "BRL"})
		if err != nil || capres.Status != "captured" {
			t.Errorf("%s capture = %+v err = %v", method, capres, err)
		}
		if auth.MDR.TotalCents != 0 {
			t.Errorf("%s sandbox MDR = %+v, want zero", method, auth.MDR)
		}
	}
	if _, err := factory.Method("crypto"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("unknown method: err = %v, want ErrInvalidInput", err)
	}
}

type fakeCommandBus struct {
	commands []CommandEnvelope
	err      error
}

func (f *fakeCommandBus) Enqueue(ctx context.Context, command CommandEnvelope) error {
	if f.err != nil {
		return f.err
	}
	f.commands = append(f.commands, command)
	return nil
}

// PAY-R15, PAY-R15a
func TestEnqueueTransactionCommand(t *testing.T) {
	store := newFakeStore()
	bus := &fakeCommandBus{}
	svc := NewServiceWithCommands(store, bus)
	ctx := context.Background()
	receipt, err := svc.EnqueueTransaction(ctx, "prov", "", "", "PIX", 1000, "", "", "tx-key")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "queued" || receipt.Type != CommandTypeTransaction || receipt.ID == "" {
		t.Errorf("receipt = %+v", receipt)
	}
	if len(bus.commands) != 1 || bus.commands[0].Subject() != "charge.command.transaction" {
		t.Fatalf("commands = %+v", bus.commands)
	}
	if bus.commands[0].Method != "pix" || bus.commands[0].Currency != "BRL" {
		t.Errorf("command not normalized: %+v", bus.commands[0])
	}
	if _, err := svc.EnqueueTransaction(ctx, "prov", "", "", "pix", 1000, "", "", ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("missing idempotency key: err = %v, want ErrInvalidInput", err)
	}
	if _, err := NewService(store).EnqueueTransaction(ctx, "prov", "", "", "pix", 1000, "", "", "tx-key"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without bus: err = %v, want ErrUnavailable", err)
	}
}

// PAY-R15a
func TestCommandDispatcherCreatesPaymentIdempotently(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	dispatcher := NewCommandDispatcher(svc)
	ctx := context.Background()
	command := CommandEnvelope{
		ID: "cmd-1", Type: CommandTypeTransaction, IdempotencyKey: "tx-key", ProviderID: "prov",
		Method: "pix", AmountCents: 500, Currency: "BRL",
	}
	if err := dispatcher.Dispatch(ctx, command); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.Dispatch(ctx, command); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	first := store.byIdem["prov:tx-key"]
	if first == nil || first.Status != "authorized" {
		t.Fatalf("payment not created once: %+v", first)
	}
	count := 0
	for _, p := range store.payments {
		if p.IdempotencyKey == "tx-key" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("payments with tx-key = %d, want 1", count)
	}
	if err := dispatcher.Dispatch(ctx, CommandEnvelope{Type: CommandTypeTransaction}); !IsPermanentCommandError(err) {
		t.Errorf("malformed command err = %v, want permanent", err)
	}
}

// PAY-R15b, PAY-R15c
func TestRefundCommandFullAndIdempotent(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store)
	ctx := context.Background()
	p, _, err := svc.CreatePayment(ctx, "prov", "", "", "pix", 700, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.RefundPayment(ctx, "prov", p.ID, "ref-key"); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("authorized refund: err = %v, want ErrInvalidTransition", err)
	}
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "captured"); err != nil {
		t.Fatal(err)
	}
	dispatcher := NewCommandDispatcher(svc)
	command := CommandEnvelope{ID: "cmd-refund", Type: CommandTypeRefund, IdempotencyKey: "ref-key", ProviderID: "prov", PaymentID: p.ID}
	if err := dispatcher.Dispatch(ctx, command); err != nil {
		t.Fatal(err)
	}
	if p.Status != "refunded" {
		t.Errorf("payment status = %q, want refunded", p.Status)
	}
	if len(store.refunds) != 1 {
		t.Fatalf("refunds = %d, want 1", len(store.refunds))
	}
	for _, refund := range store.refunds {
		if refund.AmountCents != 700 || refund.Status != "processed" {
			t.Errorf("refund = %+v", refund)
		}
	}
	if err := dispatcher.Dispatch(ctx, command); err != nil {
		t.Fatalf("redelivered refund: %v", err)
	}
	if len(store.refunds) != 1 {
		t.Errorf("redelivery created refunds = %d, want 1", len(store.refunds))
	}
}

// PAY-R15a, PAY-R15b
func TestEnqueueRefundValidatesCapturedPayment(t *testing.T) {
	store := newFakeStore()
	bus := &fakeCommandBus{}
	svc := NewServiceWithCommands(store, bus)
	ctx := context.Background()
	p, _, _ := svc.CreatePayment(ctx, "prov", "", "", "pix", 700, "", "", "")
	if _, err := svc.EnqueueRefund(ctx, "prov", p.ID, "ref-key"); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("authorized payment refund enqueue: err = %v, want ErrInvalidTransition", err)
	}
	if err := svc.SetPaymentStatus(ctx, "prov", p.ID, "captured"); err != nil {
		t.Fatal(err)
	}
	receipt, err := svc.EnqueueRefund(ctx, "prov", p.ID, "ref-key")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "queued" || len(bus.commands) != 1 || bus.commands[0].Subject() != "charge.command.refund" {
		t.Errorf("receipt = %+v commands = %+v", receipt, bus.commands)
	}
	dispatcher := NewCommandDispatcher(svc)
	if err := dispatcher.Dispatch(ctx, bus.commands[0]); err != nil {
		t.Fatalf("process queued refund: %v", err)
	}
	if _, err := svc.EnqueueRefund(ctx, "prov", p.ID, "ref-key"); err != nil {
		t.Errorf("idempotent refund API retry after processing: %v", err)
	}
	if _, err := svc.EnqueueRefund(ctx, "prov", "other-payment", "ref-key"); !errors.Is(err, ErrConflict) {
		t.Errorf("refund key reused for another payment: err = %v, want ErrConflict", err)
	}
}

// PAY-R03, PAY-R15b
func TestPaymentStateObjectsOwnTransitionGuards(t *testing.T) {
	if got := manualPaymentSourcesByTarget["captured"]; len(got) != 1 || got[0] != "authorized" {
		t.Errorf("manual captured sources = %v, want [authorized]", got)
	}
	if _, ok := manualPaymentSourcesByTarget["refunded"]; ok {
		t.Error("refunded must not be a manual target")
	}
	state, ok := paymentStateFor("captured")
	if !ok {
		t.Fatal("captured state not registered")
	}
	if target, refundable := state.RefundTransition(); !refundable || target != "refunded" {
		t.Errorf("captured refund transition = %q/%v, want refunded/true", target, refundable)
	}
	for _, terminal := range []string{"cancelled", "failed", "refunded"} {
		state, ok := paymentStateFor(terminal)
		if !ok {
			t.Fatalf("%s state not registered", terminal)
		}
		if got := state.ManualTransitions(); len(got) != 0 {
			t.Errorf("%s manual transitions = %v, want terminal", terminal, got)
		}
		if canRefundPayment(terminal) {
			t.Errorf("%s must not be refundable", terminal)
		}
	}
}

type recordingCommandValidator struct {
	name  string
	calls *[]string
	err   error
}

func (v recordingCommandValidator) Validate(CommandEnvelope) error {
	*v.calls = append(*v.calls, v.name)
	return v.err
}

// PAY-R15, PAY-R15a
func TestCommandValidationChainOrderAndShortCircuit(t *testing.T) {
	command := CommandEnvelope{ID: "cmd", Type: CommandTypeRefund, IdempotencyKey: "key", ProviderID: "prov", PaymentID: "pay"}
	calls := []string{}
	chain := newCommandValidationChain(
		recordingCommandValidator{name: "required", calls: &calls},
		recordingCommandValidator{name: "transaction", calls: &calls},
		recordingCommandValidator{name: "refund", calls: &calls},
	)
	if err := chain.Validate(command); err != nil {
		t.Fatal(err)
	}
	want := []string{"required", "transaction", "refund"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("calls = %v, want %v", calls, want)
		}
	}

	calls = []string{}
	chain = newCommandValidationChain(
		recordingCommandValidator{name: "first", calls: &calls, err: ErrInvalidInput},
		recordingCommandValidator{name: "second", calls: &calls},
	)
	if err := chain.Validate(command); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("chain error = %v, want ErrInvalidInput", err)
	}
	if len(calls) != 1 || calls[0] != "first" {
		t.Errorf("short-circuit calls = %v, want [first]", calls)
	}
}
