package annual

import (
	"errors"
	"time"
)

var errOriginalInvoiceNotFound = errors.New("original invoice not found in annual registry")

// AddCorrection records a generated correction against the stored issued
// invoice with the given ref no. correctionRefNo is the generated
// correction number, contents is the serialized correction invoice
// (CBOR, gzip, base64) and checksum is the checksum of the rendered
// correction XML document.
func (r *Registry) AddCorrection(
	originalRefNo, correctionRefNo, contents, checksum string,
	generationTime time.Time,
) error {
	for _, invoice := range r.invoices {
		if invoice.RefNo == originalRefNo {
			invoice.Corrections = append(invoice.Corrections, &Invoice{
				Correction:     true,
				RefNo:          correctionRefNo,
				Contents:       contents,
				Checksum:       checksum,
				GenerationTime: generationTime,
			})
			r.dirty = true
			return nil
		}
	}
	return errors.Join(errOriginalInvoiceNotFound, errors.New("ref no: "+originalRefNo))
}
