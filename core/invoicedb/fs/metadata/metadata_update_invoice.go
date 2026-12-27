package metadata

import (
	"context"

	"ksef/core/invoicedb"
)

func (fs *FSInvoiceMetadataStorage) GetUnsyncedIssuedInvoices(
	ctx context.Context,
	yearMonth invoicedb.YearMonth,
) ([]*invoicedb.StoredInvoice, error) {
	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return nil, err
	}

	return invoiceRegistry.GetUnsyncedIssuedInvoices()
}

func (fs *FSInvoiceMetadataStorage) SetUploadResult(
	ctx context.Context,
	yearMonth invoicedb.YearMonth,
	checksum string,
	result invoicedb.UploadResult,
) error {
	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return err
	}

	return invoiceRegistry.SetUploadResult(checksum, result)
}
