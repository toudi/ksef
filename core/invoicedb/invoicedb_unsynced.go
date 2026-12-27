package invoicedb

import (
	"context"
	"time"
)

// GetUnsyncedIssuedInvoices returns the issued invoices from the current and
// previous month that have not been uploaded yet: no KSeF ref no and no
// upload errors. The month window is decided here, mirroring the legacy
// MonthsRangePreviousMonthGenerator used by the upload command (the 31st/1st
// day problem: invoices issued on the 31st but uploaded on the 1st).
func (i *InvoiceDB) GetUnsyncedIssuedInvoices(ctx context.Context) ([]*StoredInvoice, error) {
	now := time.Now()
	previous := now.AddDate(0, -1, 0)

	var result []*StoredInvoice
	for _, yearMonth := range []YearMonth{
		{Year: previous.Year(), Month: int(previous.Month())},
		{Year: now.Year(), Month: int(now.Month())},
	} {
		unsynced, err := i.metadataStorage.GetUnsyncedIssuedInvoices(ctx, yearMonth)
		if err != nil {
			return nil, err
		}
		result = append(result, unsynced...)
	}
	return result, nil
}

// SetUploadResult records the upload outcome for the stored
// issued invoice (monthly registry) and its annual-registry mirror, by
// checksum. Only the non-empty fields of result are written. If the
// checksum is unknown, returns ErrNotFound.
func (i *InvoiceDB) SetUploadResult(
	ctx context.Context,
	yearMonth YearMonth,
	checksum string,
	result UploadResult,
) error {
	return i.metadataStorage.SetUploadResult(ctx, yearMonth, checksum, result)
}
