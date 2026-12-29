package uploader

import (
	"errors"
	"os"
	"path"

	sessionTypes "ksef/internal/client/v2/session/types"
	monthlyregistry "ksef/internal/invoicesdb/monthly-registry"
)

var errUnableToReadInvoiceFile = errors.New("unable to read invoice file")

func (u *Uploader) AddToQueue(invoiceWithMeta *monthlyregistry.InvoiceMetadata) error {
	content, err := os.ReadFile(invoiceWithMeta.Filename)
	if err != nil {
		return errors.Join(errUnableToReadInvoiceFile, err)
	}
	if _, exists := u.Queue[invoiceWithMeta.FormCode]; !exists {
		u.Queue[invoiceWithMeta.FormCode] = make([]sessionTypes.Invoice, 0)
	}
	u.Queue[invoiceWithMeta.FormCode] = append(
		u.Queue[invoiceWithMeta.FormCode],
		sessionTypes.Invoice{
			Name:     path.Base(invoiceWithMeta.Filename),
			Content:  content,
			Checksum: invoiceWithMeta.Invoice.Checksum,
			Offline:  invoiceWithMeta.Invoice.Offline,
		},
	)
	return nil
}
