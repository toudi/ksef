package registry_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry"
	"ksef/core/invoicedb/invoice"
	"ksef/internal/utils"
)

func TestAddIssuedInvoiceLookup(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	nip := "1234567890"
	yearMonth := invoicedb.YearMonth{Year: 2026, Month: 4}
	checksum := utils.Sha256Hex([]byte("invoice-xml-content"))

	reg, err := registry.Open(root, yearMonth, nip)
	require.NoError(t, err)

	meta := invoicedb.InvoiceMetadata{
		RefNo:     "FV/2026/04/00042",
		IssueDate: time.Date(2026, 4, 15, 0, 0, 0, 0, time.Local),
		Checksum:  checksum,
		QRCodes:   invoice.InvoiceQRCodes{Invoice: "https://demo.example.com/invoice/1234567890/15-04-2026/abc"},
	}
	stored, created, err := reg.AddIssuedInvoice(meta, nil, false)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "FV/2026/04/00042", stored.Invoice.RefNo)
	require.Equal(t, checksum, stored.Invoice.Checksum)
	require.Equal(t, meta.QRCodes, stored.Invoice.QRCodes)
	require.Nil(t, stored.Corrections)

	// lookup by ref-no
	byRefNo, err := reg.GetInvoiceByRefNo("FV/2026/04/00042")
	require.NoError(t, err)
	require.Equal(t, stored.ID, byRefNo.ID)
	require.Equal(t, checksum, byRefNo.Invoice.Checksum)

	// lookup by checksum
	byChecksum, err := reg.GetInvoiceByChecksum(checksum)
	require.NoError(t, err)
	require.Equal(t, stored.ID, byChecksum.ID)

	// adding the same content again must be a no-op
	_, created, err = reg.AddIssuedInvoice(meta, nil, false)
	require.NoError(t, err)
	require.False(t, created)

	// unrelated lookups report a miss
	_, err = reg.GetInvoiceByRefNo("nope")
	require.ErrorIs(t, err, invoicedb.ErrNotFound)
	_, err = reg.GetInvoiceByChecksum("deadbeef")
	require.ErrorIs(t, err, invoicedb.ErrNotFound)
}
