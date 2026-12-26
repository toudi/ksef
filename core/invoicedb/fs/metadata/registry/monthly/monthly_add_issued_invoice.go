package monthly

import (
	"ksef/core/invoicedb"
)

func (r *Registry) AddIssuedInvoice(
	nip string,
	meta invoicedb.InvoiceMetadata,
) (*invoicedb.StoredInvoice, bool, error) {
	// dedup on the checksum: identical content was already imported
	existingInvoice, err := r.GetInvoice(func(i *Invoice) bool {
		return i.Checksum == meta.Checksum
	})
	if err == nil && existingInvoice != nil {
		return &invoicedb.StoredInvoice{
			NIP:       nip,
			ID:        existingInvoice.ID(),
			Invoice:   ToCoreInvoice(existingInvoice),
			YearMonth: r.yearMonth,
		}, false, nil
	}

	invoiceType := InvoiceTypeIssued
	ordNum := r.ordNum[invoiceType] + 1

	invoice := &Invoice{
		RefNo:    meta.RefNo,
		Checksum: meta.Checksum,
		Type:     invoiceType,
		OrdNum:   ordNum,
		QRCodes:  InvoiceQRCodes(meta.QRCodes),
	}

	r.state.Invoices = append(r.state.Invoices, invoice)
	r.ordNum[invoiceType] = ordNum
	r.checksumIndex[invoice.Checksum] = len(r.state.Invoices) - 1
	r.dirty = true

	return &invoicedb.StoredInvoice{
		NIP:       nip,
		ID:        invoice.ID(),
		Invoice:   ToCoreInvoice(invoice),
		YearMonth: r.yearMonth,
	}, true, nil
}
