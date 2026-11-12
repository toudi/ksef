package export

import (
	"bytes"
	"context"
	"errors"
	baseHTTP "net/http"

	"ksef/core/certsdb"
	"ksef/core/downloader"
	"ksef/core/ksef"
	"ksef/internal/encryption"
	"ksef/internal/http"

	downloadertypes "ksef/internal/client/v2/invoices/downloader/types"
	ratelimits "ksef/internal/client/v2/rate-limits"
)

var errFetchingInvoicesWithExport = errors.New("error fetching invoices with export endpoint")

func (ed *ExportDownloader) Download(
	ctx context.Context,
	params downloader.Config,
	invoiceReady func(
		subjectType ksef.SubjectType,
		invoice ksef.InvoiceMetadata,
		content bytes.Buffer,
	) error,
) error {
	ed.params = params
	for _, subjectType := range ed.params.SubjectTypes {
		cipher, err := encryption.CipherInit(32)
		if err != nil {
			return err
		}

		req := exportRequest{
			Filters: downloadertypes.InvoiceListRequest{
				SubjectType: subjectType,
				DateRange: downloadertypes.DateRange{
					DateType: downloadertypes.DateRangeStorage,
					From:     ed.params.StartDate,
					To:       ed.params.EndDate,
				},
			},
		}

		certificate, err := ed.certsDB.GetCertificateByUsage(
			ctx, certsdb.CertificateUsageSymmetricKeyEncryption,
		)
		if err != nil {
			return err
		}
		certificateFileBytes, err := ed.certsDB.GetCertificateBytes(ctx, certificate.UID)
		if err != nil {
			return err
		}
		req.Encryption, err = cipher.PrepareHTTPRequestPayload(certificateFileBytes)
		if err != nil {
			return err
		}

		var resp exportResponse

		_, err = ed.httpClient.Request(
			ctx,
			http.RequestConfig{
				ContentType:     http.JSON,
				DestContentType: http.JSON,
				Dest:            &resp,
				Body:            req,
				Method:          baseHTTP.MethodPost,
				ExpectedStatus:  baseHTTP.StatusCreated,
				OperationId:     ratelimits.OperationInvoicesExport,
			},
			endpointInvoicesExport,
		)
		if err != nil {
			return err
		}

		if err := ed.fetchInvoices(ctx, cipher, req, resp, invoiceReady); err != nil {
			return errors.Join(errFetchingInvoicesWithExport, err)
		}
	}

	return nil
}
