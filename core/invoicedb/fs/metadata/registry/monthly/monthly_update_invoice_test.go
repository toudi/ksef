package monthly_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/monthly"
	"ksef/core/invoicedb/invoice"
	"ksef/internal/utils"
)

var monthlyTestYearMonth = invoicedb.YearMonth{Year: 2026, Month: 4}

func openMonthlyTestRegistry(t *testing.T) *monthly.Registry {
	t.Helper()

	reg, err := monthly.Open(filepath.Join(t.TempDir(), "data"), monthlyTestYearMonth)
	require.NoError(t, err)
	return reg
}

func addMonthlyTestInvoice(t *testing.T, reg *monthly.Registry, refNo, content string) string {
	t.Helper()

	checksum := utils.Sha256Hex([]byte(content))
	_, created, err := reg.AddIssuedInvoice("1234567890", invoicedb.InvoiceMetadata{
		RefNo:     refNo,
		IssueDate: time.Date(2026, 4, 15, 0, 0, 0, 0, time.Local),
		Checksum:  checksum,
		QRCodes:   invoice.InvoiceQRCodes{Invoice: "https://example.com/invoice"},
	})
	require.NoError(t, err)
	require.True(t, created)
	return checksum
}

func TestGetUnsyncedIssuedInvoices(t *testing.T) {
	t.Run("newly added invoices are unsynced", func(t *testing.T) {
		t.Parallel()

		reg := openMonthlyTestRegistry(t)
		addMonthlyTestInvoice(t, reg, "FV/2026/04/00001", "invoice-1")
		addMonthlyTestInvoice(t, reg, "FV/2026/04/00002", "invoice-2")
		addMonthlyTestInvoice(t, reg, "FV/2026/04/00003", "invoice-3")

		require.Len(t, reg.GetUnsyncedIssuedInvoices(), 3)
	})

	t.Run("uploaded and errored invoices drop out of the unsynced set", func(t *testing.T) {
		t.Parallel()

		reg := openMonthlyTestRegistry(t)
		unsyncedChecksum := addMonthlyTestInvoice(t, reg, "FV/2026/04/00001", "invoice-1")
		uploadedChecksum := addMonthlyTestInvoice(t, reg, "FV/2026/04/00002", "invoice-2")
		erroredChecksum := addMonthlyTestInvoice(t, reg, "FV/2026/04/00003", "invoice-3")

		require.NoError(t, reg.UpdateInvoiceByChecksum(uploadedChecksum, func(inv *monthly.Invoice) error {
			inv.KSeFRefNo = "1234567890-20260415-010080615701-E4"
			return nil
		}))
		require.NoError(t, reg.UpdateInvoiceByChecksum(erroredChecksum, func(inv *monthly.Invoice) error {
			inv.UploadErrors = []string{"validation failed"}
			return nil
		}))

		unsynced := reg.GetUnsyncedIssuedInvoices()
		require.Len(t, unsynced, 1)
		require.Equal(t, unsyncedChecksum, unsynced[0].Checksum)
	})
}

func TestUpdateInvoiceByChecksum(t *testing.T) {
	t.Run("update is visible through lookup", func(t *testing.T) {
		t.Parallel()

		reg := openMonthlyTestRegistry(t)
		checksum := addMonthlyTestInvoice(t, reg, "FV/2026/04/00042", "invoice-xml")

		require.NoError(t, reg.UpdateInvoiceByChecksum(checksum, func(inv *monthly.Invoice) error {
			inv.KSeFRefNo = "1234567890-20260415-010080615742-E4"
			return nil
		}))

		stored, err := reg.GetInvoice(func(i *monthly.Invoice) bool {
			return i.Checksum == checksum
		})
		require.NoError(t, err)
		require.Equal(t, "1234567890-20260415-010080615742-E4", stored.KSeFRefNo)
	})

	t.Run("unknown checksum returns ErrNotFound", func(t *testing.T) {
		t.Parallel()

		reg := openMonthlyTestRegistry(t)
		require.ErrorIs(t, reg.UpdateInvoiceByChecksum("deadbeef", func(*monthly.Invoice) error {
			return nil
		}), invoicedb.ErrNotFound)
	})

	t.Run("callback error propagates and leaves the invoice unchanged", func(t *testing.T) {
		t.Parallel()

		reg := openMonthlyTestRegistry(t)
		checksum := addMonthlyTestInvoice(t, reg, "FV/2026/04/00042", "invoice-xml")
		require.NoError(t, reg.UpdateInvoiceByChecksum(checksum, func(inv *monthly.Invoice) error {
			inv.KSeFRefNo = "1234567890-20260415-010080615742-E4"
			return nil
		}))

		errBoom := errors.New("boom")
		require.ErrorIs(t, reg.UpdateInvoiceByChecksum(checksum, func(*monthly.Invoice) error {
			return errBoom
		}), errBoom)

		stored, err := reg.GetInvoice(func(i *monthly.Invoice) bool {
			return i.Checksum == checksum
		})
		require.NoError(t, err)
		require.Equal(t, "1234567890-20260415-010080615742-E4", stored.KSeFRefNo)
	})
}
