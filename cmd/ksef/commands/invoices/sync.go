package invoices

import (
	"ksef/cmd/ksef/flags"
	downloaderconfig "ksef/internal/invoicesdb/downloader/config"
	"ksef/internal/resources"
	"ksef/internal/runtime"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var syncCommand = &cobra.Command{
	Use:   "sync",
	Short: "synchronizuj faktury z KSeF",
	RunE:  syncInvoicesRun,
}

func init() {
	flagSet := syncCommand.Flags()
	flags.NIP(flagSet)
	registerUploadFlags(flagSet)
	downloaderconfig.DownloaderFlags(flagSet, "download")
	runtime.CertProfileFlag(flagSet)
	InvoicesCommand.AddCommand(syncCommand)
}

func syncInvoicesRun(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	vip := viper.GetViper()
	if err := runtime.CheckNIPIsSet(vip); err != nil {
		return err
	}

	nip, err := runtime.GetNIP(vip)
	if err != nil {
		return err
	}

	client, err := resources.Client(ctx, vip, nip)
	if err != nil {
		return err
	}
	defer resources.Close(ctx, nil)

	// step 1. upload any invoices that are ready for processing.
	uploadConfig := getUploadConfig(vip, nip)
	statusCheckerConfig := uploadConfig.StatusCheckerConfig
	// Force Wait off: the next step checks the status of all pending
	// sessions (including the ones just recorded), so waiting inline
	// here would check them twice.
	uploadConfig.Wait = false
	if err := client.Upload(ctx, uploadConfig); err != nil {
		return err
	}

	// step 2. check status for any upload sessions that have not yet
	// been checked, with the original Wait setting.
	if err := client.CheckPendingUploadSessions(ctx, statusCheckerConfig); err != nil {
		return err
	}

	// step 3. download invoices.
	downloaderConfig, err := downloaderconfig.GetDownloaderConfig(vip, "download")
	if err != nil {
		return err
	}
	return client.DownloadInvoices(ctx, downloaderConfig)
}
