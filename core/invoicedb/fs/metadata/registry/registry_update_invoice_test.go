package registry_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry"
	"ksef/core/invoicedb/invoice"
	"ksef/internal/utils"
)

var registryTestYearMonth = invoicedb.YearMonth{Year: 2026, Month: 4}

func openRegistryTestRegistry(t *testing.T) (*registry.FSInvoiceRegistry, string) {
	t.Helper()

	root := filepath.Join(t.TempDir(), "data")
	reg, err := registry.Open(root, registryTestYearMonth, "1234567890")
	require.NoError(t, err)
	return reg, root
}

func addRegistryTestInvoice(t *testing.T, reg *registry.FSInvoiceRegistry, refNo, content string) string {
	t.Helper()

	checksum := utils.Sha256Hex([]byte(content))
	_, created, err := reg.AddIssuedInvoice(invoicedb.InvoiceMetadata{
		RefNo:     refNo,
		IssueDate: time.Date(2026, 4, 15, 0, 0, 0, 0, time.Local),
		Checksum:  checksum,
		QRCodes:   invoice.InvoiceQRCodes{Invoice: "https://example.com/invoice"},
	}, nil, false)
	require.NoError(t, err)
	require.True(t, created)
	return checksum
}

func TestGetUnsyncedIssuedInvoicesAndUpdate(t *testing.T) {
	t.Run("newly added invoices are unsynced", func(t *testing.T) {
		t.Parallel()

		reg, _ := openRegistryTestRegistry(t)
		addRegistryTestInvoice(t, reg, "FV/2026/04/00001", "invoice-1")
		addRegistryTestInvoice(t, reg, "FV/2026/04/00002", "invoice-2")
		addRegistryTestInvoice(t, reg, "FV/2026/04/00003", "invoice-3")

		unsynced, err := reg.GetUnsyncedIssuedInvoices()
		require.NoError(t, err)
		require.Len(t, unsynced, 3)
	})

	t.Run("upload results remove invoices from the unsynced set and are visible through lookup", func(t *testing.T) {
		t.Parallel()

		reg, _ := openRegistryTestRegistry(t)
		pendingChecksum := addRegistryTestInvoice(t, reg, "FV/2026/04/00001", "invoice-1")
		uploadedChecksum := addRegistryTestInvoice(t, reg, "FV/2026/04/00002", "invoice-2")
		erroredChecksum := addRegistryTestInvoice(t, reg, "FV/2026/04/00003", "invoice-3")

		require.NoError(t, reg.SetUploadResult(uploadedChecksum, invoicedb.UploadResult{
			KSeFRefNo: "1234567890-20260415-010080615740-E4",
		}))
		require.NoError(t, reg.SetUploadResult(erroredChecksum, invoicedb.UploadResult{
			UploadErrors: []string{"validation failed"},
		}))

		unsynced, err := reg.GetUnsyncedIssuedInvoices()
		require.NoError(t, err)
		require.Len(t, unsynced, 1)
		require.Equal(t, pendingChecksum, unsynced[0].Invoice.Checksum)

		byChecksum, err := reg.GetInvoiceByChecksum(uploadedChecksum)
		require.NoError(t, err)
		require.Equal(t, "1234567890-20260415-010080615740-E4", byChecksum.Invoice.KSeFRefNo)

		byChecksum, err = reg.GetInvoiceByChecksum(erroredChecksum)
		require.NoError(t, err)
		require.Equal(t, []string{"validation failed"}, byChecksum.Invoice.UploadErrors)
	})

	t.Run("unknown checksum returns ErrNotFound", func(t *testing.T) {
		t.Parallel()

		reg, _ := openRegistryTestRegistry(t)
		require.ErrorIs(t, reg.SetUploadResult("deadbeef", invoicedb.UploadResult{
			KSeFRefNo: "1234567890-20260415-010080615799-E4",
		}), invoicedb.ErrNotFound)
	})

	t.Run("write-back persists on Close", func(t *testing.T) {
		t.Parallel()

		reg, root := openRegistryTestRegistry(t)
		uploadedChecksum := addRegistryTestInvoice(t, reg, "FV/2026/04/00002", "invoice-2")
		require.NoError(t, reg.SetUploadResult(uploadedChecksum, invoicedb.UploadResult{
			KSeFRefNo: "1234567890-20260415-010080615740-E4",
		}))
		require.NoError(t, reg.Close())

		monthlyContent, err := os.ReadFile(filepath.Join(root, "2026", "04", "registry.yaml"))
		require.NoError(t, err)
		require.True(t, strings.Contains(string(monthlyContent), "ksef-ref-no: 1234567890-20260415-010080615740-E4"),
			"monthly registry should persist the KSeF ref no")

		annualContent, err := os.ReadFile(filepath.Join(root, "2026", "invoices.yaml"))
		require.NoError(t, err)
		require.True(t, strings.Contains(string(annualContent), "ksef-ref-no: 1234567890-20260415-010080615740-E4"),
			"annual registry should persist the KSeF ref no")
	})
}
