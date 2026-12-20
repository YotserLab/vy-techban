package domain

// AcquirerRequest is the method-independent input sent to a sandbox
// acquirer family. It intentionally contains no PAN or network credential.
type AcquirerRequest struct {
	AmountCents int64
	Currency    string
}

// AcquirerResult is the deterministic sandbox outcome. MDR is calculated
// through the injected strategy but not persisted as a financial fact.
type AcquirerResult struct {
	Status string
	MDR    MDRCalculation
}

// PaymentMethodHandler is one product family created by an acquirer factory.
type PaymentMethodHandler interface {
	Method() string
	Authorize(req AcquirerRequest) (AcquirerResult, error)
	Capture(req AcquirerRequest) (AcquirerResult, error)
	Refund(req AcquirerRequest) (AcquirerResult, error)
}

// AcquirerFactory creates the payment-method family for a payment method.
type AcquirerFactory interface {
	Method(method string) (PaymentMethodHandler, error)
}

type sandboxMethodHandler struct {
	method string
	mdr    MDRStrategy
}

func (h sandboxMethodHandler) Method() string { return h.method }

func (h sandboxMethodHandler) Authorize(req AcquirerRequest) (AcquirerResult, error) {
	return AcquirerResult{Status: "authorized", MDR: h.mdr.Calculate(req.AmountCents)}, nil
}

func (h sandboxMethodHandler) Capture(req AcquirerRequest) (AcquirerResult, error) {
	return AcquirerResult{Status: "captured", MDR: h.mdr.Calculate(req.AmountCents)}, nil
}

func (h sandboxMethodHandler) Refund(req AcquirerRequest) (AcquirerResult, error) {
	return AcquirerResult{Status: "refunded", MDR: h.mdr.Calculate(req.AmountCents)}, nil
}

// CardMethodHandler is the sandbox card family.
type CardMethodHandler struct{ sandboxMethodHandler }

// PixMethodHandler is the sandbox Pix family.
type PixMethodHandler struct{ sandboxMethodHandler }

// BoletoMethodHandler is the sandbox boleto family.
type BoletoMethodHandler struct{ sandboxMethodHandler }

// SandboxAcquirerFactory creates the only acquirer family currently
// implemented. Real providers can introduce sibling factories without
// changing payment orchestration.
type SandboxAcquirerFactory struct {
	handlers map[string]PaymentMethodHandler
}

func NewSandboxAcquirerFactory(mdr MDRStrategy) *SandboxAcquirerFactory {
	if mdr == nil {
		mdr = ZeroSandboxMDRStrategy{}
	}
	return &SandboxAcquirerFactory{handlers: map[string]PaymentMethodHandler{
		"card":   CardMethodHandler{sandboxMethodHandler{method: "card", mdr: mdr}},
		"pix":    PixMethodHandler{sandboxMethodHandler{method: "pix", mdr: mdr}},
		"boleto": BoletoMethodHandler{sandboxMethodHandler{method: "boleto", mdr: mdr}},
	}}
}

func (f *SandboxAcquirerFactory) Method(method string) (PaymentMethodHandler, error) {
	if h, ok := f.handlers[method]; ok {
		return h, nil
	}
	return nil, ErrInvalidInput
}
