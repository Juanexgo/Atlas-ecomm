package domain_test

import (
	"testing"

	"github.com/atlas-commerce/api/internal/modules/promotions/domain"
	"github.com/stretchr/testify/require"
)

func usd() *string { s := "USD"; return &s }

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		c    domain.Coupon
		ok   bool
	}{
		{"valid percentage", domain.Coupon{Code: "SAVE10", Kind: domain.KindPercentage, Value: 10}, true},
		{"valid fixed", domain.Coupon{Code: "FIVE", Kind: domain.KindFixed, Value: 500, Currency: usd()}, true},
		{"percentage over 100", domain.Coupon{Code: "X", Kind: domain.KindPercentage, Value: 150}, false},
		{"percentage zero", domain.Coupon{Code: "X", Kind: domain.KindPercentage, Value: 0}, false},
		{"fixed without currency", domain.Coupon{Code: "X", Kind: domain.KindFixed, Value: 500}, false},
		{"empty code", domain.Coupon{Code: "", Kind: domain.KindPercentage, Value: 10}, false},
		{"unknown kind", domain.Coupon{Code: "X", Kind: "bogus", Value: 10}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.c.Validate()
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
