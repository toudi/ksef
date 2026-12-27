package annual

import "ksef/core/invoicedb"

// UpdateInvoiceByChecksum applies handler to the stored invoice with the given
// checksum and marks the registry dirty so the change is persisted on Close.
// If no invoice carries the checksum, returns invoicedb.ErrNotFound.
func (r *Registry) UpdateInvoiceByChecksum(checksum string, handler func(*Invoice) error) error {
	invoice := r.GetInvoiceByChecksum(checksum)
	if invoice == nil {
		return invoicedb.ErrNotFound
	}

	if err := handler(invoice); err != nil {
		return err
	}

	r.dirty = true
	return nil
}
