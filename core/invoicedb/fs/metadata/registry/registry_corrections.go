package registry

import (
	"time"

	"ksef/core/invoicedb"
)

// GenerateCorrectionNumber generates the next correction number for the
// given scheme, counting corrections recorded in the annual registry.
func (fs *FSInvoiceRegistry) GenerateCorrectionNumber(
	scheme string,
	issueDate time.Time,
) string {
	return fs.annualRegistry.GenerateCorrectionNumber(scheme, issueDate)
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
