package registry

import (
	"ksef/core/invoicedb"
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

func (fs *FSInvoiceRegistry) GetInvoiceByChecksum(
	checksum string,
) (*invoicedb.StoredInvoice, error) {
	monthlyInvoice, err := fs.monthlyRegistry.GetInvoice(func(i *monthly.Invoice) bool {
		return i.Checksum == checksum
	})
	if err != nil {
		return nil, err
	}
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

// correctionsFor returns the corrections recorded in the annual registry for
// the given stored invoice. Returns nil when the invoice is unknown to the
// annual registry (e.g. received invoices).
func (fs *FSInvoiceRegistry) correctionsFor(stored *invoicedb.StoredInvoice) []invoicedb.Correction {
	if stored == nil || stored.Invoice == nil {
		return nil
	}

	annualInvoice := fs.annualRegistry.GetInvoiceByChecksum(stored.Invoice.Checksum)
	if annualInvoice == nil {
		annualInvoice = fs.annualRegistry.GetInvoiceByRefNo(stored.Invoice.RefNo)
	}
	if annualInvoice == nil || len(annualInvoice.Corrections) == 0 {
		return nil
	}

	corrections := make([]invoicedb.Correction, 0, len(annualInvoice.Corrections))
	for _, correction := range annualInvoice.Corrections {
		corrections = append(corrections, invoicedb.Correction{
			RefNo:          correction.RefNo,
			KSeFRefNo:      correction.KSeFRefNo,
			Checksum:       correction.Checksum,
			GenerationTime: correction.GenerationTime,
		})
	}
	return corrections
}
