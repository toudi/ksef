package monthly

import (
	"errors"

	"ksef/core/invoicedb"
)

var errTryingToOverwritePushedInvoice = errors.New(
	"cannot overwrite invoice as it was already sent to KSeF",
)

func (r *Registry) AddIssuedInvoice(
	nip string,
	meta invoicedb.InvoiceMetadata,
) (*invoicedb.StoredInvoice, bool, error) {
	// dedup on the checksum: identical content was already imported
	if existingInvoice := r.GetInvoiceByChecksum(meta.Checksum); existingInvoice != nil {
		return &invoicedb.StoredInvoice{
			NIP:       nip,
			ID:        existingInvoice.ID(),
			Invoice:   ToCoreInvoice(existingInvoice),
			YearMonth: r.yearMonth,
		}, false, nil
	}

	// an invoice with the same ref no may be overwritten only if it was
	// not pushed to KSeF yet
	if existingInvoice, err := r.GetInvoice(func(i *Invoice) bool {
		return i.Type == InvoiceTypeIssued && i.RefNo == meta.RefNo
	}); err == nil && existingInvoice != nil {
		if existingInvoice.KSeFRefNo != "" {
			return nil, false, errTryingToOverwritePushedInvoice
		}
		if existingInvoice.Checksum != meta.Checksum {
			r.checksumIndex.reindex(
				existingInvoice.Checksum,
				meta.Checksum,
				existingInvoice,
			)
		}
		existingInvoice.Checksum = meta.Checksum
		existingInvoice.QRCodes = InvoiceQRCodes(meta.QRCodes)
		existingInvoice.Offline = meta.Offline
		r.dirty = true
		return &invoicedb.StoredInvoice{
			NIP:       nip,
			ID:        existingInvoice.ID(),
			Invoice:   ToCoreInvoice(existingInvoice),
			YearMonth: r.yearMonth,
		}, true, nil
	}

	invoiceType := InvoiceTypeIssued
	ordNum := r.ordNums.next(invoiceType)

	invoice := &Invoice{
		RefNo:    meta.RefNo,
		Checksum: meta.Checksum,
		Type:     invoiceType,
		OrdNum:   ordNum,
		QRCodes:  InvoiceQRCodes(meta.QRCodes),
		Offline:  meta.Offline,
	}

	r.state.Invoices = append(r.state.Invoices, invoice)
	r.checksumIndex.add(invoice)
	r.dirty = true

	return &invoicedb.StoredInvoice{
		NIP:       nip,
		ID:        invoice.ID(),
		Invoice:   ToCoreInvoice(invoice),
		YearMonth: r.yearMonth,
	}, true, nil
}
