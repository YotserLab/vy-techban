package domain

// AnticipationFeeStrategy is the interchangeable algorithm for simulation
// net amounts.
type AnticipationFeeStrategy interface {
	NetCents(requestedCents, feeBps int64) int64
}

// LinearAnticipationFeeStrategy implements the adopted integer-cents rule:
// net = requested - requested*feeBps/10000.
type LinearAnticipationFeeStrategy struct{}

func (LinearAnticipationFeeStrategy) NetCents(requestedCents, feeBps int64) int64 {
	// SET-R08
	return requestedCents - requestedCents*feeBps/10000
}
