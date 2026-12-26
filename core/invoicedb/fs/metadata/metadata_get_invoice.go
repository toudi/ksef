package metadata

import (
	"context"

	"ksef/core/invoicedb"
)

func (fs *FSInvoiceMetadataStorage) GetInvoiceByRefNo(
	ctx context.Context,
	yearMonth invoicedb.YearMonth,
	refNo string,
) (*invoicedb.StoredInvoice, error) {
	// retrieve metadata database by storage id
	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return nil, err
	}

	return invoiceRegistry.GetInvoiceByRefNo(refNo)
}

func (fs *FSInvoiceMetadataStorage) GetInvoiceByChecksum(
	ctx context.Context,
	yearMonth invoicedb.YearMonth,
	checksum string,
) (*invoicedb.StoredInvoice, error) {
	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return nil, err
	}

	return invoiceRegistry.GetInvoiceByChecksum(checksum)
}
