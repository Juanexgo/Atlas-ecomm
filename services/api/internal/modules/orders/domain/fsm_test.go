package domain_test

import (
	"testing"

	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/stretchr/testify/require"
)

func TestFSM_LegalTransitions(t *testing.T) {
	legal := []struct{ from, to domain.Status }{
		{domain.StatusCreated, domain.StatusProcessing},
		{domain.StatusProcessing, domain.StatusPacked},
		{domain.StatusPacked, domain.StatusShipped},
		{domain.StatusShipped, domain.StatusDelivered},
		{domain.StatusDelivered, domain.StatusReturned},
		{domain.StatusCreated, domain.StatusCancelled},
		{domain.StatusPacked, domain.StatusCancelled},
	}
	for _, tc := range legal {
		require.Truef(t, domain.CanTransition(tc.from, tc.to), "%s→%s should be legal", tc.from, tc.to)
	}
}

func TestFSM_IllegalTransitions(t *testing.T) {
	illegal := []struct{ from, to domain.Status }{
		{domain.StatusCreated, domain.StatusShipped},   // can't skip
		{domain.StatusDelivered, domain.StatusShipped},  // no going back
		{domain.StatusShipped, domain.StatusCancelled},  // too late to cancel
		{domain.StatusCancelled, domain.StatusProcessing}, // terminal
		{domain.StatusDelivered, domain.StatusProcessing},
	}
	for _, tc := range illegal {
		require.Falsef(t, domain.CanTransition(tc.from, tc.to), "%s→%s should be illegal", tc.from, tc.to)
	}
}
