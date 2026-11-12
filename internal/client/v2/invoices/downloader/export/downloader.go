package export

import (
	"ksef/core/certsdb"
	"ksef/core/downloader"
	"ksef/core/ksef"
	"ksef/internal/http"
)

type ExportDownloader struct {
	httpClient *http.Client
	httpConfig ksef.HTTPConfig
	params     downloader.Config
	certsDB    *certsdb.CertsDB
}

func NewDownloader(
	certsDB *certsdb.CertsDB,
	httpClient *http.Client,
	httpConfig ksef.HTTPConfig,
) *ExportDownloader {
	return &ExportDownloader{
		certsDB:    certsDB,
		httpClient: httpClient,
		httpConfig: httpConfig,
	}
}

func (ed *ExportDownloader) Close() error {
	return nil
}
