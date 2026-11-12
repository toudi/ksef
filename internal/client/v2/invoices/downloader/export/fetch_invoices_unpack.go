package export

import (
	"bytes"
	"context"
	"errors"

	"ksef/core/ksef"
	"ksef/internal/encryption"
	"ksef/internal/logging"
)

func (ed *ExportDownloader) downloadAndExtract(
	ctx context.Context,
	cipher *encryption.Cipher,
	exportRequest exportRequest,
	statusResponse *exportStatusResponse,
	invoiceReady func(
		subjectType ksef.SubjectType,
		invoice ksef.InvoiceMetadata,
		content bytes.Buffer,
	) error,
) (err error) {
	// The archive is consumed entirely within this call, so own the handler
	// locally and clean it up on every path.
	ah, err := NewExportArchiveHandler(cipher)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, ah.Close())
	}()

	logging.DownloadLogger.Debug("archiveHandler::DownloadExportFile")
	if err = ah.DownloadExportFile(ctx, statusResponse); err != nil {
		return err
	}

	var invoiceContent bytes.Buffer
	logging.DownloadLogger.Debug("Liczba faktur w archiwum", "count", len(ah.contents.Invoices))

	for _, invoice := range ah.contents.Invoices {
		logging.DownloadLogger.Debug("Odczytuję fakturę z archiwum", "KSeFRefNo", invoice.KSeFNumber)
		if err = ah.ReadInvoice(invoice.KSeFNumber, &invoiceContent); err != nil {
			logging.DownloadLogger.Error("Błąd odczytu faktury", "err", err)
			return err
		}

		logging.DownloadLogger.Debug("call invoiceReady")
		if err = invoiceReady(
			exportRequest.Filters.SubjectType,
			invoice,
			invoiceContent,
		); err != nil {
			return err
		}
	}

	return nil
}
