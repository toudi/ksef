package invoices

import (
	"os"
	"path/filepath"
	"time"

	"ksef/core/client"
	"ksef/internal/runtime"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const (
	cfgKeyUseBatchSession     = "upload.batch"
	cfgKeyBatchSessionWorkdir = "upload.batch.workdir"
	cfgKeyStatusWait          = "status.wait"
	cfgKeyStatusWaitTimeout   = "status.wait.timeout"
	cfgKeyInvoicePDF          = "invoice.pdf"
	cfgKeyUPODownload         = "upo"
	cfgKeyUPOPDF              = "upo.pdf"
	cfgKeyUPOTimeout          = "upo.timeout"
	cfgKeyDataDir             = "data-dir"
)

// registerUploadFlags registers the upload and status-checker flags on
// flagSet. The flag names and defaults mirror the legacy
// uploader/status-checker flag definitions, re-declared here so the
// upload entry points no longer import the legacy config packages.
func registerUploadFlags(flagSet *pflag.FlagSet) {
	flagSet.Bool(
		cfgKeyUseBatchSession, false,
		"użyj sesji wsadowej (batch). Domyślnie - klient używa sesji interaktywnej",
	)
	flagSet.String(
		cfgKeyBatchSessionWorkdir, os.TempDir(),
		"katalog roboczy sesji wsadowej",
	)
	flagSet.Bool(cfgKeyStatusWait, false, "czekaj na przetworzenie sesji")
	flagSet.Duration(
		cfgKeyStatusWaitTimeout, client.DefaultStatusCheckWaitTimeout,
		"maksymalny czas oczekiwania na przetworzenie sesji",
	)
	flagSet.Bool(
		cfgKeyInvoicePDF, false,
		"generuj PDF dla faktur pomyślnie przesłanych do KSeF",
	)
	flagSet.Bool(cfgKeyUPODownload, false, "pobierz UPO po przetworzeniu sesji")
	flagSet.Bool(cfgKeyUPOPDF, false, "konwertuj UPO do PDF")
	flagSet.Duration(
		cfgKeyUPOTimeout, client.DefaultStatusCheckWaitTimeout,
		"Maksymalny czas oczekiwania na rezultat pobrania UPO",
	)
}

// getUploadConfig builds a core client.UploadConfig from viper, including
// the status-checker settings. The UPO destination mirrors the legacy
// status checker: <data-dir>/<environment>/<nip>/<year>/<month>/upo for
// the current month.
func getUploadConfig(vip *viper.Viper, nip string) client.UploadConfig {
	batchWorkdir := os.TempDir()
	if workDir := vip.GetString(cfgKeyBatchSessionWorkdir); workDir != "" {
		batchWorkdir = workDir
	}

	waitTimeout := client.DefaultStatusCheckWaitTimeout
	if waitDur := vip.GetDuration(cfgKeyStatusWaitTimeout); waitDur > 0 {
		waitTimeout = waitDur
	}
	upoTimeout := client.DefaultStatusCheckWaitTimeout
	if upoDur := vip.GetDuration(cfgKeyUPOTimeout); upoDur > 0 {
		upoTimeout = upoDur
	}

	return client.UploadConfig{
		BatchSession: vip.GetBool(cfgKeyUseBatchSession),
		BatchWorkdir: batchWorkdir,
		StatusCheckerConfig: client.StatusCheckerConfig{
			Wait:            vip.GetBool(cfgKeyStatusWait),
			WaitTimeout:     waitTimeout,
			InvoicePDF:      vip.GetBool(cfgKeyInvoicePDF),
			UPODownload:     vip.GetBool(cfgKeyUPODownload),
			UPOConvertToPDF: vip.GetBool(cfgKeyUPOPDF),
			UPOTimeout:      upoTimeout,
			UPODestDir:      upoDestDir(vip, nip),
		},
	}
}

func upoDestDir(vip *viper.Viper, nip string) string {
	now := time.Now()
	return filepath.Join(
		vip.GetString(cfgKeyDataDir),
		runtime.GetEnvironmentId(vip),
		nip,
		now.Format("2006"),
		now.Format("01"),
		"upo",
	)
}
