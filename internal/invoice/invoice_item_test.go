package invoice

import (
	"testing"

	"ksef/internal/money"

	"github.com/stretchr/testify/require"
)

func TestIsEmpty(t *testing.T) {
	tests := []struct {
		name     string
		item     InvoiceItem
		expected bool
	}{
		{
			name: "zero-value item is empty",
			item: InvoiceItem{
				RowNo:      1,
				Before:     false,
				Attributes: make(map[string]string),
				UnitPrice: Price{
					Vat: VAT{Description: "0"},
				},
			},
			expected: true,
		},
		{
			name: "non-empty Attributes is not empty",
			item: InvoiceItem{
				RowNo:      1,
				Before:     false,
				Attributes: map[string]string{"foo": "bar"},
			},
			expected: false,
		},
		{
			name: "with data is not empty",
			item: InvoiceItem{
				RowNo:       1,
				Before:      false,
				Description: "Test item",
				Quantity: money.MonetaryValue{
					Amount:        10,
					DecimalPlaces: 0,
				},
				UnitPrice: Price{
					MonetaryValue: money.MonetaryValue{
						Amount: 100,
					},
					Vat: VAT{Rate: 23},
				},
				Attributes: make(map[string]string),
			},
			expected: false,
		},
		{
			name: "Vat rate=0 with Description=\"0\" is empty (auto-set default)",
			item: InvoiceItem{
				RowNo:  1,
				Before: false,
				UnitPrice: Price{
					Vat: VAT{Rate: 0, Description: "0"},
				},
				Attributes: make(map[string]string),
			},
			expected: true,
		},
		{
			name: "Before=true with no data is empty",
			item: InvoiceItem{
				RowNo:      1,
				Before:     true,
				Attributes: make(map[string]string),
				UnitPrice: Price{
					Vat: VAT{Description: "0"},
				},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isEmpty := tt.item.IsEmpty()
			require.Equal(t, tt.expected, isEmpty, "IsEmpty() = %v, want %v", isEmpty, tt.expected)
		})
	}
}

type Expected struct {
	Net   int
	Gross int
	Vat   int
}
type AmountCalculationTestCase struct {
	Quantity  money.MonetaryValue
	UnitPrice int
	IsGross   bool
	Expected  Expected
}

func TestCalculatingPricesOnInvoiceItem(t *testing.T) {
	for idx, testCase := range []AmountCalculationTestCase{
		{
			Quantity: money.MonetaryValue{
				Amount:        2,
				DecimalPlaces: 0,
			},
			UnitPrice: 100,
			IsGross:   false,
			Expected: Expected{
				Net:   20000,
				Gross: 24600,
				Vat:   4600,
			},
		},
		{
			Quantity: money.MonetaryValue{
				Amount:        2,
				DecimalPlaces: 0,
			},
			UnitPrice: 100,
			IsGross:   true,
			Expected: Expected{
				Net:   16260,
				Gross: 20000,
				Vat:   3740,
			},
		},
		{
			Quantity: money.MonetaryValue{
				Amount:        200,
				DecimalPlaces: 0,
			},
			UnitPrice: 100,
			IsGross:   true,
			Expected: Expected{
				Net:   1626016,
				Gross: 2000000,
				Vat:   373984,
			},
		},
	} {
		item := InvoiceItem{
			Quantity: testCase.Quantity,
			UnitPrice: Price{
				MonetaryValue: money.MonetaryValue{
					Amount: testCase.UnitPrice,
				},
				IsGross: testCase.IsGross,
				Vat: VAT{
					Rate: 23,
				},
			},
		}

		amount := item.Amount()
		if amount.Net != testCase.Expected.Net {
			t.Fatalf("unexpected net amount at %d: %d; expected %d", idx, amount.Net, testCase.Expected.Net)
		}
		if amount.Gross != testCase.Expected.Gross {
			t.Fatalf("unexpected gross amount at %d: %d; expected %d", idx, amount.Gross, testCase.Expected.Gross)
		}
		if amount.VAT != testCase.Expected.Vat {
			t.Fatalf("unexpected vat amount at %d: %d; expected %d", idx, amount.VAT, testCase.Expected.Vat)
		}
	}
}
