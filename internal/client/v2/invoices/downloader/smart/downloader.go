package smart

import (
	"ksef/core/certsdb"
	"ksef/core/downloader"
	"ksef/core/ksef"
	"ksef/internal/client/v2/invoices/downloader/export"
	downloaderinterface "ksef/internal/client/v2/invoices/downloader/interface"
	"ksef/internal/client/v2/invoices/downloader/simple"
	"ksef/internal/http"
)

type smartDownloader struct {
	certsDB     *certsdb.CertsDB
	httpClient  *http.Client
	httpConfig  ksef.HTTPConfig
	hashChecker downloaderinterface.InvoiceHashChecker
	params      downloader.Config
	// downloader instances (for reusing)
	simpleDownloader *simple.SimpleDownloader
	exportDownloader *export.ExportDownloader
}

func NewDownloader(
	certsDB *certsdb.CertsDB,
	hashChecker downloaderinterface.InvoiceHashChecker,
	httpClient *http.Client,
	httpConfig ksef.HTTPConfig,
) downloaderinterface.InvoiceDownloader {
	return &smartDownloader{
		certsDB:     certsDB,
		hashChecker: hashChecker,
		httpClient:  httpClient,
		httpConfig:  httpConfig,
	}
}

func (sd *smartDownloader) Close() error {
	if sd.exportDownloader != nil {
		return sd.exportDownloader.Close()
	}
	return nil
}
