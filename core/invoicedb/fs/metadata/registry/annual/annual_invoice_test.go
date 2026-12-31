package annual

import (
	"testing"

	"ksef/internal/invoice"
	"ksef/internal/money"
	"ksef/internal/utils"

	"github.com/stretchr/testify/require"
)

func testItem(description string, rowNo int, before bool) *invoice.InvoiceItem {
	return &invoice.InvoiceItem{
		RowNo:       rowNo,
		Before:      before,
		Description: description,
		Quantity:    money.MonetaryValue{Amount: 1, DecimalPlaces: 2},
		UnitPrice: invoice.Price{
			MonetaryValue: money.MonetaryValue{Amount: 100, DecimalPlaces: 2},
			Vat:           invoice.VAT{Rate: 23},
		},
	}
}

func TestReconstructCurrentState(t *testing.T) {
	t.Parallel()

	t.Run("applies corrections in sequence", func(t *testing.T) {
		t.Parallel()

		original := &invoice.Invoice{
			Number: "FV/1",
			Items: []*invoice.InvoiceItem{
				testItem("A", 1, false),
				testItem("B", 2, false),
			},
		}
		originalContents, err := utils.Base64GZippedCBor(original, 80)
		require.NoError(t, err)

		// first correction: replace item 1 with A'
		correction1 := &invoice.Invoice{
			Number: "KOR/1/2026",
			Items: []*invoice.InvoiceItem{
				testItem("A", 1, true),
				testItem("A-prime", 1, false),
			},
		}
		correction1Contents, err := utils.Base64GZippedCBor(correction1, 80)
		require.NoError(t, err)

		// second correction: remove item 2
		correction2 := &invoice.Invoice{
			Number: "KOR/2/2026",
			Items: []*invoice.InvoiceItem{
				testItem("B", 2, true),
				{RowNo: 2},
			},
		}
		correction2Contents, err := utils.Base64GZippedCBor(correction2, 80)
		require.NoError(t, err)

		annualInvoice := &Invoice{
			RefNo:    "FV/1",
			Contents: originalContents,
			Corrections: []*Invoice{
				{RefNo: "KOR/1/2026", Contents: correction1Contents},
				{RefNo: "KOR/2/2026", Contents: correction2Contents},
			},
		}

		reconstructed, err := annualInvoice.ReconstructCurrentState()
		require.NoError(t, err)
		require.Len(t, reconstructed.Items, 1)
		require.Equal(t, "A-prime", reconstructed.Items[0].Description)
	})

	t.Run("no contents returns an error", func(t *testing.T) {
		t.Parallel()

		annualInvoice := &Invoice{RefNo: "FV/1"}
		_, err := annualInvoice.ReconstructCurrentState()
		require.Error(t, err)
	})
}
