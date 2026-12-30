package monthly

import "ksef/core/invoicedb"

// UpdateInvoiceByChecksum applies modify to the stored invoice with the given
// checksum and marks the registry dirty so the change is persisted on Close.
// If no invoice carries the checksum, returns invoicedb.ErrNotFound.
func (r *Registry) UpdateInvoiceByChecksum(checksum string, modify func(*Invoice) error) error {
	invoice, ok := r.checksumIndex.lookup(checksum)
	if !ok {
		return invoicedb.ErrNotFound
	}

	if err := modify(invoice); err != nil {
		return err
	}

	r.dirty = true
	return nil
}
