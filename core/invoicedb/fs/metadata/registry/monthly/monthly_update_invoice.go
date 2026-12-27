package monthly

import "ksef/core/invoicedb"

// UpdateInvoiceByChecksum applies modify to the stored invoice with the given
// checksum and marks the registry dirty so the change is persisted on Close.
// If no invoice carries the checksum, returns invoicedb.ErrNotFound.
func (r *Registry) UpdateInvoiceByChecksum(checksum string, modify func(*Invoice) error) error {
	index, exists := r.checksumIndex[checksum]
	if !exists || index < 0 || index >= len(r.state.Invoices) {
		return invoicedb.ErrNotFound
	}

	if err := modify(r.state.Invoices[index]); err != nil {
		return err
	}

	r.dirty = true
	return nil
}
