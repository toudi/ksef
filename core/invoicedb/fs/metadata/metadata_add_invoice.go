package metadata

import (
	"context"

	"ksef/core/invoicedb"
	"ksef/core/ksef"
	internalinvoice "ksef/internal/invoice"
)

func (fs *FSInvoiceMetadataStorage) AddReceivedInvoice(
	ctx context.Context,
	yearMonth invoicedb.YearMonth,
	subjectType ksef.SubjectType,
	meta ksef.InvoiceMetadata,
	qrCodeBaseURL string,
) (*invoicedb.StoredInvoice, error) {
	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return nil, err
	}
	return invoiceRegistry.AddReceivedInvoice(subjectType, meta, fs.nip, qrCodeBaseURL)
}

func (fs *FSInvoiceMetadataStorage) AddIssuedInvoice(
	ctx context.Context,
	meta invoicedb.InvoiceMetadata,
	invoice *internalinvoice.Invoice,
	autoCorrectionEnabled bool,
) (*invoicedb.StoredInvoice, bool, error) {
	// derive the year-month from the issue date - that's when the invoice
	// belongs to, not when the import happened
	yearMonth := invoicedb.YearMonth{
		Year:  meta.IssueDate.Year(),
		Month: int(meta.IssueDate.Month()),
	}

	invoiceRegistry, err := fs.getRegistryByYearMonth(yearMonth)
	if err != nil {
		return nil, false, err
	}

	return invoiceRegistry.AddIssuedInvoice(meta, invoice, autoCorrectionEnabled)
}
