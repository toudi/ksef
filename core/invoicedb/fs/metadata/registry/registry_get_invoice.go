package registry

import (
	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/annual"
	"ksef/core/invoicedb/fs/metadata/registry/monthly"
)

func (fs *FSInvoiceRegistry) GetInvoiceByRefNo(
	refNo string,
) (*invoicedb.StoredInvoice, error) {
	monthlyInvoice, err := fs.getInvoiceByRefNo(refNo)
	if err != nil {
		return nil, err
	}
	if monthlyInvoice == nil {
		return nil, invoicedb.ErrNotFound
	}

	return fs.toStoredInvoice(monthlyInvoice), nil
}

// GetAnnualRegistryInvoiceByRefNo returns the annual-registry record for the
// issued invoice with the given ref no, or nil when the invoice is
// unknown to the annual registry. (Distinct from GetInvoiceByRefNo,
// which returns the full stored invoice.)
func (fs *FSInvoiceRegistry) GetAnnualRegistryInvoiceByRefNo(
	refNo string,
) *annual.Invoice {
	return fs.annualRegistry.GetInvoiceByRefNo(refNo)
}

func (fs *FSInvoiceRegistry) GetInvoiceByChecksum(
	checksum string,
) (*invoicedb.StoredInvoice, error) {
	monthlyInvoice := fs.monthlyRegistry.GetInvoiceByChecksum(checksum)
	if monthlyInvoice == nil {
		return nil, invoicedb.ErrNotFound
	}

	return fs.toStoredInvoice(monthlyInvoice), nil
}

// toStoredInvoice converts a monthly registry invoice to its core representation.
func (fs *FSInvoiceRegistry) toStoredInvoice(monthlyInvoice *monthly.Invoice) *invoicedb.StoredInvoice {
	stored := &invoicedb.StoredInvoice{
		NIP:       fs.nip,
		ID:        monthlyInvoice.ID(),
		Invoice:   monthly.ToCoreInvoice(monthlyInvoice),
		YearMonth: fs.yearMonth,
	}
	stored.Corrections = fs.correctionsFor(stored)
	return stored
}

// getInvoiceByRefNo only matches issued invoices - that's where ref-no
// based lookups apply; received/payer invoices are looked up by checksum.
func (fs *FSInvoiceRegistry) getInvoiceByRefNo(refNo string) (*monthly.Invoice, error) {
	return fs.monthlyRegistry.GetInvoice(
		func(i *monthly.Invoice) bool {
			return i.Type == monthly.InvoiceTypeIssued && i.RefNo == refNo
		},
	)
}
