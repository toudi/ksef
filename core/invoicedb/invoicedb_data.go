package invoicedb

import (
	"context"
	"io"

	"ksef/core/invoicedb/invoice"
)

// ReadInvoice returns the stored XML document of the invoice as bytes.
// Upload consumes the whole document at once (to parse it and hand it to
// the upload session), so unlike dataStorage.Open it does not stream.
func (i *InvoiceDB) ReadInvoice(
	ctx context.Context,
	stored *StoredInvoice,
) ([]byte, error) {
	reader, err := i.dataStorage.Open(
		ctx,
		stored.StorageId(invoice.InvoiceFileXML),
	)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}
