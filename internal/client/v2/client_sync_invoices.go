package v2

import (
	"ksef/core/certsdb"
	"ksef/core/downloader"
	"ksef/core/ksef"
	"ksef/internal/client/v2/invoices"
	downloaderinterface "ksef/internal/client/v2/invoices/downloader/interface"
	"ksef/internal/client/v2/invoices/downloader/legacy"
	monthlyregistry "ksef/internal/invoicesdb/monthly-registry"
	"ksef/internal/runtime"

	"github.com/spf13/viper"
)

// InvoiceDownloader preserves the legacy registry-backed download path used by
// the not-yet-migrated InvoicesDB flows (sync, parallel download).
func (c *APIClient) InvoiceDownloader(
	vip *viper.Viper,
	certsDB *certsdb.CertsDB,
	params downloader.Config,
	registry *monthlyregistry.Registry,
) downloaderinterface.InvoiceDownloader {
	hashChecker := legacy.RegistryHashChecker{Registry: registry}
	httpClient := c.authenticatedHTTPClient()
	httpConfig := ksef.HTTPConfig{
		PollWaitTime: runtime.HttpPollWaitTime(vip),
	}

	return invoices.NewInvoiceDownloader(
		params,
		certsDB,
		hashChecker,
		httpClient,
		httpConfig,
	)
}
