package annual

// AddInvoice appends an invoice to the registry, or updates the existing
// invoice with the same reference number.
func (r *Registry) AddInvoice(invoice *Invoice) error {
	existing := r.GetInvoiceByRefNo(invoice.RefNo)
	if existing != nil {
		existing.Checksum = invoice.Checksum
		existing.GenerationTime = invoice.GenerationTime
		r.dirty = true
		return nil
	}

	r.invoices = append(r.invoices, invoice)
	r.dirty = true
	return nil
}
