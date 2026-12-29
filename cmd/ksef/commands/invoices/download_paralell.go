package invoices

import (
	"sync"

	"ksef/core/downloader"
	"ksef/internal/invoicesdb"
	downloaderconfig "ksef/internal/invoicesdb/downloader/config"
	"ksef/internal/logging"
	"ksef/internal/resources"
	"ksef/internal/runtime"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type downloadError struct {
	NIP string
	err error
}

func downloadRunParalell(cmd *cobra.Command, baseViper *viper.Viper, numWorkers int) error {
	// let's collect NIP's
	nipNumbers, err := invoicesdb.GetAllNIPs(baseViper)
	if err != nil {
		return err
	}

	downloaderConfig, err := downloaderconfig.GetDownloaderConfig(baseViper, "")
	if err != nil {
		return err
	}

	defer resources.Close(cmd.Context(), nil)

	// now let's determine if there is less nip's to process than number of
	// declared workers. if so - let's decrement it to not waste resources
	if len(nipNumbers) < numWorkers {
		numWorkers = len(nipNumbers)
	}

	// start the workers
	var wg sync.WaitGroup
	wg.Add(numWorkers)
	nipChannel := make(chan string, len(nipNumbers))
	errChannel := make(chan downloadError)

	for range numWorkers {
		go downloadWorker(cmd, &wg, baseViper, downloaderConfig, nipChannel, errChannel)
	}

	// start the error listening function
	var errors []downloadError
	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		for err := range errChannel {
			errors = append(errors, err)
		}
	}()

	// pass nip numbers to the workers
	for _, nip := range nipNumbers {
		nipChannel <- nip
	}

	// now we can close the channel. the worker will detect this as a signal that
	// there are no more incoming NIP's and that it can return
	close(nipChannel)

	// now we can wait for the workers to finish their work
	logging.DownloadLogger.Info("Oczekiwanie na zakończenie pobierania faktur")
	wg.Wait()
	close(errChannel)
	<-errDone

	if len(errors) > 0 {
		logging.DownloadLogger.Info("Podczas pobierania wystąpiły następujące błędy")
		for _, err := range errors {
			logging.DownloadLogger.Error("Błąd pobierania", "NIP", err.NIP, "error", err)
		}
	}

	return nil
}

func downloadWorker(
	cmd *cobra.Command,
	wg *sync.WaitGroup,
	baseViper *viper.Viper,
	downloaderConfig downloader.Config,
	nipChannel <-chan string,
	errorsChannel chan<- downloadError,
) {
	defer wg.Done()

	for nip := range nipChannel {
		vip := cloneViper(baseViper)
		runtime.SetNIP(vip, nip)

		if err := doDownload(cmd, vip, nip, downloaderConfig); err != nil {
			errorsChannel <- downloadError{
				NIP: nip,
				err: err,
			}
		}
	}
}

// this may seem weird, but it's actually easier to make this function look
// "almost" natural
// and return the error. This way, the "inner" function can focus on the
// actual logic of downloading invoices whereas the wrapper (i.e. worker in
// the worker pool) can focus on dealing with error channel and so on.
// from the perspective of this function - there's nothing magical - it
// just builds the core client for this NIP via resources.Client (which
// caches one client per NIP and registers its destructor with
// resources.Close) and downloads through it.
func doDownload(
	cmd *cobra.Command,
	vip *viper.Viper,
	nip string,
	downloaderConfig downloader.Config,
) error {
	cli, err := resources.Client(cmd.Context(), vip, nip)
	if err != nil {
		return err
	}

	return cli.DownloadInvoices(cmd.Context(), downloaderConfig)
}
