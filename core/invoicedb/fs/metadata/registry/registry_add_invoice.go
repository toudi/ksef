package registry

import (
	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/annual"
)

func (fs *FSInvoiceRegistry) AddIssuedInvoice(
	meta invoicedb.InvoiceMetadata,
) (*invoicedb.StoredInvoice, bool, error) {
	stored, created, err := fs.monthlyRegistry.AddIssuedInvoice(fs.nip, meta)
	if err != nil {
		return nil, false, err
	}
	if !created {
		// the invoice with this content already exists - re-read it so callers
		// see the full record (with corrections) instead of a partial one
		if existing, err := fs.GetInvoiceByChecksum(
			meta.Checksum,
		); err == nil && existing != nil {
			return existing, false, nil
		}
		return stored, false, nil
	}

	// mirror the invoice into the annual registry so that corrections can be
	// reported for it later
	if err := fs.annualRegistry.AddInvoice(&annual.Invoice{
		RefNo:          meta.RefNo,
		Checksum:       meta.Checksum,
		GenerationTime: meta.IssueDate,
	}); err != nil {
		return nil, false, err
	}

	// re-derive the corrections now that the annual registry is up to date
	stored.Corrections = fs.correctionsFor(stored)
	return stored, true, nil
}
