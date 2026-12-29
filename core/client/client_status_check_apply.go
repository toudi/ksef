package client

import (
	"context"
	"errors"

	"ksef/core/invoicedb"
	"ksef/internal/client/v2/session/status"
	"ksef/internal/client/v2/upo"
	"ksef/internal/http"
	"ksef/internal/logging"
)

// applyStatusResult records a processed session result and applies its
// side effects: per-invoice write-back, UPO download and PDF rendering.
func (c *Client) applyStatusResult(
	ctx context.Context,
	config StatusCheckerConfig,
	sessionID string,
	statusResponse *status.StatusResponse,
) error {
	if err := c.uploadSessionStorage.UpdateSessionStatus(
		ctx, sessionID, statusResponse,
	); err != nil {
		return err
	}

	if err := c.setInvoiceUploadResults(ctx, statusResponse.Invoices); err != nil {
		return err
	}

	if config.UPODownload {
		err := downloadUPO(ctx, config, sessionID, statusResponse.Upo.Pages)
		if err != nil {
			return err
		}
	}

	if config.InvoicePDF {
		if err := c.renderInvoicePDFs(ctx, statusResponse.Invoices); err != nil {
			return err
		}
	}

	return nil
}

// setInvoiceUploadResults records the upload outcome of each invoice in
// the monthly and annual registries: the KSeF ref no for successful
// invoices, the upload errors for failed ones.
func (c *Client) setInvoiceUploadResults(
	ctx context.Context,
	invoices []status.InvoiceInfo,
) error {
	for _, invoiceInfo := range invoices {
		if invoiceInfo.Status.Code == 0 {
			continue
		}
		stored, err := c.invoiceDB.GetInvoiceByChecksum(ctx, invoiceInfo.Checksum)
		if err != nil {
			if errors.Is(err, invoicedb.ErrNotFound) {
				logging.UploadLogger.Warn(
					"status check: invoice not found in the invoice DB, skipping write-back",
					"checksum", invoiceInfo.Checksum,
				)
				continue
			}
			return err
		}
		// pass the outcome through as-is: a populated KSeF ref no
		// implies a successful upload, and SetUploadResult writes only
		// the non-empty fields of the result.
		if err := c.invoiceDB.SetUploadResult(
			ctx, stored.YearMonth, invoiceInfo.Checksum,
			invoicedb.UploadResult{
				KSeFRefNo:    invoiceInfo.KSeFRefNo,
				UploadErrors: invoiceInfo.Status.Details,
			},
		); err != nil {
			return err
		}
	}
	return nil
}

// downloadUPO downloads the UPO pages of a processed session into
// config.UPODestDir. UPO-to-PDF conversion is deferred, so downloaded
// files are left as XML.
func downloadUPO(
	ctx context.Context,
	config StatusCheckerConfig,
	sessionID string,
	pages []upo.UPODownloadPage,
) error {
	downloader := upo.NewDownloader(
		http.NewClient(""), upo.UPODownloaderParams{
			Path:  config.UPODestDir,
			Mkdir: true,
			Wait:  config.UPOTimeout,
		},
	)
	return downloader.Download(ctx, sessionID, pages, func(string) {})
}

// renderInvoicePDFs renders a PDF for each uploaded invoice. Offline
// invoices are rendered again as well: the PDF rendered at import time
// is provisional (offline QR only), and the upload confirmation is
// what finally assigns the KSeF ref no the PDF should carry.
func (c *Client) renderInvoicePDFs(
	ctx context.Context,
	invoices []status.InvoiceInfo,
) error {
	if c.pdfRenderer == nil {
		return errPDFRendererNotSet
	}
	for _, invoiceInfo := range invoices {
		stored, err := c.invoiceDB.GetInvoiceByChecksum(ctx, invoiceInfo.Checksum)
		if err != nil {
			if errors.Is(err, invoicedb.ErrNotFound) {
				logging.UploadLogger.Warn(
					"status check: invoice not found, skipping PDF rendering",
					"checksum", invoiceInfo.Checksum,
				)
				continue
			}
			return err
		}
		if err := c.pdfRenderer.RenderInvoice(ctx, stored); err != nil {
			return err
		}
	}
	return nil
}
