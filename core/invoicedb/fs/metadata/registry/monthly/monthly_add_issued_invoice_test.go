package monthly_test

import (
	"testing"
	"time"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/monthly"

	"github.com/stretchr/testify/require"
)

func openTestMonthlyRegistry(t *testing.T) *monthly.Registry {
	t.Helper()
	registry, err := monthly.Open(t.TempDir(), invoicedb.YearMonth{Year: 2026, Month: 3})
	require.NoError(t, err)
	return registry
}

func TestAddIssuedInvoiceReplace(t *testing.T) {
	t.Parallel()

	t.Run("same ref no without KSeF ref no replaces the entry in place", func(t *testing.T) {
		t.Parallel()

		registry := openTestMonthlyRegistry(t)
		issueDate := time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local)

		stored, created, err := registry.AddIssuedInvoice("1112223344", invoicedb.InvoiceMetadata{
			RefNo:     "FV/1",
			IssueDate: issueDate,
			Checksum:  "checksum-1",
		})
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, 1, stored.Invoice.OrdNum)

		stored, created, err = registry.AddIssuedInvoice("1112223344", invoicedb.InvoiceMetadata{
			RefNo:     "FV/1",
			IssueDate: issueDate,
			Checksum:  "checksum-2",
		})
		require.NoError(t, err)
		require.True(t, created)
		require.Equal(t, 1, stored.Invoice.OrdNum)
		require.Equal(t, "checksum-2", stored.Invoice.Checksum)

		// only one entry, indexed by the new checksum
		invoices := registry.Invoices()
		require.Len(t, invoices, 1)
		require.Equal(t, "checksum-2", invoices[0].Checksum)
		require.Nil(t, registry.GetInvoiceByChecksum("checksum-1"))
		require.NotNil(t, registry.GetInvoiceByChecksum("checksum-2"))
	})

	t.Run("same ref no with KSeF ref no cannot be overwritten", func(t *testing.T) {
		t.Parallel()

		registry := openTestMonthlyRegistry(t)
		issueDate := time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local)

		_, _, err := registry.AddIssuedInvoice("1112223344", invoicedb.InvoiceMetadata{
			RefNo:     "FV/1",
			IssueDate: issueDate,
			Checksum:  "checksum-1",
		})
		require.NoError(t, err)

		// simulate an upload result write-back
		require.NoError(t, registry.UpdateInvoiceByChecksum("checksum-1", func(stored *monthly.Invoice) error {
			stored.KSeFRefNo = "5261/0001/1/1"
			return nil
		}))

		_, _, err = registry.AddIssuedInvoice("1112223344", invoicedb.InvoiceMetadata{
			RefNo:     "FV/1",
			IssueDate: issueDate,
			Checksum:  "checksum-2",
		})
		require.Error(t, err)
	})
}
