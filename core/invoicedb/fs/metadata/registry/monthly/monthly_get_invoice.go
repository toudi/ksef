package monthly

import "ksef/core/invoicedb"

func (r *Registry) GetInvoice(filter func(i *Invoice) bool) (*Invoice, error) {
	for _, invoice := range r.state.Invoices {
		if filter(invoice) {
			return invoice, nil
		}
	}

	return nil, invoicedb.ErrNotFound
}

func (r *Registry) Invoices() []*Invoice {
	return r.state.Invoices
}

// GetUnsyncedIssuedInvoices returns the issued invoices that have not been
// uploaded yet: no KSeF ref no and no upload errors.
func (r *Registry) GetUnsyncedIssuedInvoices() []*Invoice {
	result := make([]*Invoice, 0, len(r.state.Invoices))
	for _, invoice := range r.state.Invoices {
		if invoice.Type != InvoiceTypeIssued {
			continue
		}
		if invoice.KSeFRefNo != "" || len(invoice.UploadErrors) > 0 {
			continue
		}
		result = append(result, invoice)
	}
	return result
}
