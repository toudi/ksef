package simple

import (
	downloaderinterface "ksef/internal/client/v2/invoices/downloader/interface"
	"ksef/internal/http"
)

type SimpleDownloader struct {
	httpClient  *http.Client
	hashChecker downloaderinterface.InvoiceHashChecker
}

func NewDownloader(
	hashChecker downloaderinterface.InvoiceHashChecker,
	httpClient *http.Client,
) *SimpleDownloader {
	return &SimpleDownloader{
		httpClient:  httpClient,
		hashChecker: hashChecker,
	}
}

func (d *SimpleDownloader) Close() error {
	return nil
}
