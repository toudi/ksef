package invoicedb

import (
	"context"
	"time"

	"ksef/internal/utils"
)

// GetUnsyncedIssuedInvoices returns the issued invoices from the current and
// previous month that have not been uploaded yet: no KSeF ref no, no upload
// errors, and not part of a pending (not yet processed) upload session. The
// month window is decided here, mirroring the legacy
// MonthsRangePreviousMonthGenerator used by the upload command (the 31st/1st
// day problem: invoices issued on the 31st but uploaded on the 1st).
func (i *InvoiceDB) GetUnsyncedIssuedInvoices(ctx context.Context) ([]*StoredInvoice, error) {
	now := time.Now()
	previous := utils.TimeAtPreviousMonth(now)
	// current + previous month: catches invoices issued on the 31st but uploaded on the 1st.
	months := []YearMonth{
		{Year: previous.Year(), Month: int(previous.Month())},
		{Year: now.Year(), Month: int(now.Month())},
	}

	// fetch the checksums of invoices that are already being uploaded (so we don't end up
	// endlessly submitting the same invoices over and over)
	pending, err := i.sessionStorage.FetchPendingInvoices(ctx)
	if err != nil {
		return nil, err
	}

	var result []*StoredInvoice
	for _, yearMonth := range months {
		// potential candidates for upload ..
		unsynced, err := i.metadataStorage.GetUnsyncedIssuedInvoices(ctx, yearMonth)
		if err != nil {
			return nil, err
		}
		for _, invoice := range unsynced {
			// .. but we're skipping the ones that are already being uploaded
			if pending[invoice.Invoice.Checksum] {
				continue
			}
			result = append(result, invoice)
		}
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
