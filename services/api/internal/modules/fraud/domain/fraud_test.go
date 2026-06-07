package domain_test

import (
	"testing"

	"github.com/atlas-commerce/api/internal/modules/fraud/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCompute_LowRiskSmallAuthedOrder(t *testing.T) {
	s := domain.Compute(domain.Assessment{OrderID: uuid.New(), Total: 4999, IsGuest: false})
	require.Equal(t, domain.LevelLow, s.Level)
	require.Empty(t, s.Signals)
	require.Equal(t, 0.0, s.Score)
}

func TestCompute_HighValueGuestIsRisky(t *testing.T) {
	// > $2,000 (0.45) + guest (0.20) + round amount (0.10) = 0.75 → high
	s := domain.Compute(domain.Assessment{OrderID: uuid.New(), Total: 250_000, IsGuest: true})
	require.Equal(t, domain.LevelHigh, s.Level)
	require.GreaterOrEqual(t, s.Score, 0.7)
	codes := map[string]bool{}
	for _, sig := range s.Signals {
		codes[sig.Code] = true
	}
	require.True(t, codes["very_high_value"])
	require.True(t, codes["guest_checkout"])
}

func TestCompute_VelocityTriggersMedium(t *testing.T) {
	s := domain.Compute(domain.Assessment{OrderID: uuid.New(), Total: 4999, RecentOrders: 4})
	require.Equal(t, domain.LevelMedium, s.Level) // 0.35 only
}

func TestCompute_ScoreClampedToOne(t *testing.T) {
	s := domain.Compute(domain.Assessment{OrderID: uuid.New(), Total: 250_000, IsGuest: true, RecentOrders: 5})
	require.LessOrEqual(t, s.Score, 1.0)
}
