package annual

// GetInvoiceByRefNo returns the invoice with the given reference number,
// or nil if it does not exist.
func (r *Registry) GetInvoiceByRefNo(refNo string) *Invoice {
	return r.getInvoiceByLookup(func(invoice *Invoice) bool {
		return invoice.RefNo == refNo
	})
}

// GetInvoiceByChecksum returns the invoice with the given checksum,
// or nil if it does not exist.
func (r *Registry) GetInvoiceByChecksum(checksum string) *Invoice {
	index, exists := r.checksumIndex[checksum]
	if !exists || index < 0 || index >= len(r.invoices) {
		return nil
	}
	return r.invoices[index]
}

func (r *Registry) ContainsHash(checksum string) bool {
	_, exists := r.checksumIndex[checksum]
	return exists
}

func (r *Registry) getInvoiceByLookup(lookup func(invoice *Invoice) bool) *Invoice {
	for _, invoice := range r.invoices {
		if lookup(invoice) {
			return invoice
		}
	}

	return nil
}
