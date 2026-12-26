package invoicedb

import (
	"context"
	"errors"
	"time"

	"ksef/internal/logging"
)

// GetInvoiceByRefNo queries InvoiceDB's metadata storage for the given invoice.
// If the invoice can be found, InvoiceDB returns the corresponding storage ID.
// The storage ID is only relevant for the filesystem implementation as it
// needs to persist the in-memory buffers to disk.
func (i *InvoiceDB) GetInvoiceByRefNo(
	ctx context.Context,
	refNo string,
) (invoice *StoredInvoice, err error) {
	return i.getStoredInvoice(ctx, func(yearMonth YearMonth) (*StoredInvoice, error) {
		return i.metadataStorage.GetInvoiceByRefNo(ctx, yearMonth, refNo)
	})
}

// GetInvoiceByChecksum queries InvoiceDB's metadata storage for the invoice
// with the given checksum.
func (i *InvoiceDB) GetInvoiceByChecksum(
	ctx context.Context,
	checksum string,
) (invoice *StoredInvoice, err error) {
	return i.getStoredInvoice(ctx, func(yearMonth YearMonth) (*StoredInvoice, error) {
		return i.metadataStorage.GetInvoiceByChecksum(ctx, yearMonth, checksum)
	})
}

// getStoredInvoice walks back through the last N months until the lookup
// succeeds. It is the shared implementation behind all the lookup methods -
// each of them is just a small wrapper that supplies the per-month lookup.
func (i *InvoiceDB) getStoredInvoice(
	ctx context.Context,
	lookup func(yearMonth YearMonth) (*StoredInvoice, error),
) (invoice *StoredInvoice, err error) {
	now := time.Now()
	now = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)

	for range i.maxMonthsLookup {
		yearMonth := YearMonth{Year: now.Year(), Month: int(now.Month())}

		logging.InvoicesDBLogger.Debug("trying to find invoice in storage", "yearMonth", yearMonth)
		invoice, err = lookup(yearMonth)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		if invoice != nil {
			return invoice, nil
		}

		// go back 1 month
		now = now.AddDate(0, -1, 0)
	}
	return nil, ErrNotFound
}
