package invoicedb

import (
	"bytes"
	"context"
)

// ImportInvoiceFromBuffer acts exactly like `ImportInvoiceFromFile` but you've got to
// specify the format by yourself
func (i *InvoiceDB) ImportInvoiceFromBuffer(
	ctx context.Context,
	buffer *bytes.Buffer,
	format InvoiceFormat,
) (*StoredInvoice, bool, error) {
	return nil, false, nil
}
