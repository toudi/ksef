package registry

import (
	"errors"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/annual"
	internalinvoice "ksef/internal/invoice"
	"ksef/internal/utils"
)

// AddIssuedInvoice stores the issued invoice in the monthly registry and
// mirrors it into the annual registry. When autoCorrectionEnabled is
// true, the invoice's contents are serialized into the annual registry
// so that automatic corrections can be generated against this invoice
// later.
func (fs *FSInvoiceRegistry) AddIssuedInvoice(
	meta invoicedb.InvoiceMetadata,
	invoice *internalinvoice.Invoice,
	autoCorrectionEnabled bool,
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

	// record the serialized contents when auto-correction is enabled, so
	// that corrections can be generated against this invoice later
	var contents string
	if autoCorrectionEnabled {
		var err error
		if contents, err = serializeInvoiceContents(invoice); err != nil {
			return nil, false, err
		}
	}

	if meta.CorrectionOf != "" {
		// a generated correction is stored in the monthly registry and
		// linked to the original invoice in the annual registry, rather
		// than mirrored as a standalone annual entry
		if err := fs.annualRegistry.AddCorrection(
			meta.CorrectionOf,
			meta.RefNo,
			contents,
			meta.Checksum,
			meta.IssueDate,
		); err != nil {
			return nil, false, err
		}
		return stored, true, nil
	}

	// mirror the invoice into the annual registry so that corrections can be
	// reported for it later
	generationTime := meta.GenerationTime
	if generationTime.IsZero() {
		generationTime = meta.IssueDate
	}
	if err := fs.annualRegistry.AddInvoice(&annual.Invoice{
		RefNo:          meta.RefNo,
		Checksum:       meta.Checksum,
		GenerationTime: generationTime,
		Contents:       contents,
	}); err != nil {
		return nil, false, err
	}

	// re-derive the corrections now that the annual registry is up to date
	stored.Corrections = fs.correctionsFor(stored)
	return stored, true, nil
}

// serializeInvoiceContents serializes the invoice for the annual registry
// (CBOR, gzip, base64). Callers must only call it when contents are to be
// recorded (auto-correction enabled) and must guard the call with a nil
// check on the invoice.
func serializeInvoiceContents(
	invoice *internalinvoice.Invoice,
) (string, error) {
	if invoice == nil {
		return "", errors.New("cannot serialize nil invoice contents")
	}
	return utils.Base64GZippedCBor(invoice, 80)
}
