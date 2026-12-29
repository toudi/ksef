package invoice

import (
	"ksef/internal/money"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateCorrectionInvoice(t *testing.T) {
	tests := []struct {
		name string
		inv  *Invoice
		err  string
	}{
		{
			name: "valid correction invoice",
			inv: &Invoice{
				Type: "KOR",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: true},
					{RowNo: 2, Before: true},
					{RowNo: 1, Before: false},
					{RowNo: 2, Before: false},
				},
			},
		},
		{
			name: "non-correction invoice passes through",
			inv: &Invoice{
				Type: "VAT",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: false},
				},
			},
		},
		{
			name: "missing after row",
			inv: &Invoice{
				Type: "KOR",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: true},
					{RowNo: 2, Before: false},
				},
			},
			err: "row 1: expected 1 StanPrzed=false, got 0",
		},
		{
			name: "missing before row",
			inv: &Invoice{
				Type: "KOR",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: false},
					{RowNo: 2, Before: false},
				},
			},
			err: "row 1: expected 1 StanPrzed=1, got 0",
		},
		{
			name: "triple row",
			inv: &Invoice{
				Type: "KOR",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: true},
					{RowNo: 1, Before: false},
					{RowNo: 1, Before: false},
				},
			},
			err: "row 1: expected 1 StanPrzed=false, got 2",
		},
		{
			name: "double before",
			inv: &Invoice{
				Type: "KOR",
				Items: []*InvoiceItem{
					{RowNo: 1, Before: true},
					{RowNo: 1, Before: true},
					{RowNo: 1, Before: false},
				},
			},
			err: "row 1: expected 1 StanPrzed=1, got 2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCorrectionInvoice(tt.inv)
			if tt.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tt.err)
			}
		})
	}
}

func TestValidateCorrectionInvoiceReversal(t *testing.T) {
	// A reversal invoice has a "before" row with data and an empty "after" row
	inv := &Invoice{
		Type: "KOR",
		Items: []*InvoiceItem{
			{
				RowNo:       1,
				Before:      true,
				Description: "Test item",
				Quantity: money.MonetaryValue{
					Amount:        15,
					DecimalPlaces: 0,
				},
				UnitPrice: Price{
					MonetaryValue: money.MonetaryValue{
						Amount:        238,
						DecimalPlaces: 0,
					},
					Vat: VAT{Rate: 23},
				},
				Attributes: make(map[string]string),
			},
			{
				RowNo:      1,
				Before:     false,
				Attributes: make(map[string]string),
			},
		},
	}

	require.NoError(t, ValidateCorrectionInvoice(inv))
}
