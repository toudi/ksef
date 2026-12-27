package registry

import (
	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/monthly"
)

func (fs *FSInvoiceRegistry) Invoices() []*monthly.Invoice {
	return fs.monthlyRegistry.Invoices()
}

// GetUnsyncedIssuedInvoices returns the issued invoices of this registry's
// month that have not been uploaded yet: no KSeF ref no and no upload errors.
func (fs *FSInvoiceRegistry) GetUnsyncedIssuedInvoices() ([]*invoicedb.StoredInvoice, error) {
	monthlyInvoices := fs.monthlyRegistry.GetUnsyncedIssuedInvoices()
	result := make([]*invoicedb.StoredInvoice, 0, len(monthlyInvoices))
	for _, monthlyInvoice := range monthlyInvoices {
		result = append(result, fs.toStoredInvoice(monthlyInvoice))
	}
	return result, nil
}
