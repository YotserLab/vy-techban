package domain

// ProductFeeStrategy is the interchangeable algorithm for product quote
// fees. The production behavior adopted from the monolith is deterministic
// per product kind.
type ProductFeeStrategy interface {
	FeeBps(kind string, amountCents int64) (int64, bool)
}

// StaticProductFeeStrategy is the deterministic sandbox fee table.
type StaticProductFeeStrategy struct {
	fees map[string]int64
}

func NewStaticProductFeeStrategy(fees map[string]int64) StaticProductFeeStrategy {
	cp := make(map[string]int64, len(fees))
	for kind, fee := range fees {
		cp[kind] = fee
	}
	return StaticProductFeeStrategy{fees: cp}
}

func (s StaticProductFeeStrategy) FeeBps(kind string, _ int64) (int64, bool) {
	fee, ok := s.fees[kind]
	return fee, ok
}
