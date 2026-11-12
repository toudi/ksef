package invoices

import (
	"ksef/core/certsdb"
	"ksef/core/downloader"
	"ksef/core/ksef"
	"ksef/internal/client/v2/invoices/downloader/export"
	downloaderinterface "ksef/internal/client/v2/invoices/downloader/interface"
	"ksef/internal/client/v2/invoices/downloader/simple"
	"ksef/internal/client/v2/invoices/downloader/smart"
	"ksef/internal/http"
)

func NewInvoiceDownloader(
	config downloader.Config,
	certsDB *certsdb.CertsDB,
	hashChecker downloaderinterface.InvoiceHashChecker,
	httpClient *http.Client,
	httpConfig ksef.HTTPConfig,
) downloaderinterface.InvoiceDownloader {
	if config.UseSmartMode {
		return smart.NewDownloader(
			certsDB, hashChecker, httpClient, httpConfig,
		)
	}
	if config.UseExportMode {
		return export.NewDownloader(
			certsDB, httpClient, httpConfig,
		)
	}
	return simple.NewDownloader(
		hashChecker, httpClient,
	)
}
