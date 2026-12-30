package annual

// AddInvoice appends an invoice to the registry, or updates the existing
// invoice with the same reference number.
func (r *Registry) AddInvoice(invoice *Invoice) error {
	for index, existing := range r.invoices {
		if existing.RefNo == invoice.RefNo {
			if existing.Checksum != invoice.Checksum {
				delete(r.checksumIndex, existing.Checksum)
				r.checksumIndex[invoice.Checksum] = index
			}
			existing.Checksum = invoice.Checksum
			existing.GenerationTime = invoice.GenerationTime
			existing.Contents = invoice.Contents
			r.dirty = true
			return nil
		}
	}

	r.invoices = append(r.invoices, invoice)
	r.checksumIndex[invoice.Checksum] = len(r.invoices) - 1
	r.dirty = true
	return nil
}
