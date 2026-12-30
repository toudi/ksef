package invoices

import (
	"errors"
	"path/filepath"

	"ksef/core/invoicedb"
	invoicesdbconfig "ksef/internal/invoicesdb/config"
	subjectsettings "ksef/internal/invoicesdb/subject-settings"
	"ksef/internal/logging"
	"ksef/internal/resources"
	"ksef/internal/runtime"
	inputprocessors "ksef/internal/sei/input_processors"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var importCommand = &cobra.Command{
	Use:   "import [input]",
	Short: "importuj faktury z pliku do bazy",
	Args:  cobra.ExactArgs(1),
	RunE:  importRun,
}

var (
	errClientInit     = errors.New("error during client initialization")
	errInvoicesDBInit = errors.New("error during invoicesDB init")
)

const (
	cfgKeyCSVDelimiter = "csv.delimiter"
	cfgKeyCSVEncoding  = "csv.encoding"
	cfgKeySheetName    = "xlsx.sheet"
	cfgKeyGenerator    = "generator"
)

func init() {
	invoicesdbconfig.ImportFlags(importCommand.Flags())
	inputprocessors.GeneratorFlags(importCommand.Flags())
	runtime.CertProfileFlag(importCommand.Flags())
	registerUploadFlags(importCommand.Flags())

	importCommand.Flags().SortFlags = false
	InvoicesCommand.AddCommand(importCommand)
}

func importRun(cmd *cobra.Command, args []string) error {
	vip := viper.GetViper()
	ctx := cmd.Context()

	nip, err := runtime.GetNIP(vip)
	if err != nil {
		return err
	}
	invoiceDB, err := resources.InvoiceDB(vip, nip)
	if err != nil {
		return err
	}

	client, err := resources.Client(ctx, vip, nip)
	if err != nil {
		return err
	}
	defer resources.Close(ctx, nil)

	importConfig := invoicesdbconfig.GetImportConfig(vip)

	// auto-correction settings come from the subject settings
	// I don't expect anybody actually using that but I do require it..
	autoCorrection := invoicedb.AutoCorrectionConfig{}
	if ss, err := subjectsettings.OpenOrCreate(filepath.Join(
		invoicesdbconfig.GetInvoicesDBConfig(vip).Root,
		runtime.GetEnvironmentId(vip),
		nip,
	)); err == nil && ss.Import != nil {
		// there's a bit of duplication involved but it's a trade-off. basically I want
		// core.InvoiceDB to be usable as a library and so it can't use any types from
		// internal. but at the same time I need the CLI to be usable - hence the
		// copying.
		// Once again, I don't actually expect anybody to be using the auto-correction
		// especially in the library approach..
		autoCorrection.Enabled = ss.Import.AutoCorrection.Enabled
		autoCorrection.Scheme = ss.Import.AutoCorrection.Scheme
	}

	// first do the import part
	result, err := invoiceDB.ImportInvoiceFromFile(
		ctx, args[0],
		invoicedb.ImportConfig{
			Offline:        importConfig.Offline,
			Confirm:        vip.GetBool(flagNameConfirm),
			AutoCorrection: autoCorrection,
			InputProcessor: inputprocessors.InputProcessorConfig{
				CSV: inputprocessors.CSVConfig{
					Delimiter:              vip.GetString(cfgKeyCSVDelimiter),
					EncodingConversionFile: vip.GetString(cfgKeyCSVEncoding),
				},
				XLSX: inputprocessors.XLSXConfig{
					SheetName: vip.GetString(cfgKeySheetName),
				},
				Generator: vip.GetString(cfgKeyGenerator),
			},
		},
	)
	if err != nil {
		return err
	}
	if result.NumStored == 0 {
		// without --confirm the parsed import is a dry run: nothing was
		// stored, which is expected, not a duplicate.
		if vip.GetBool(flagNameConfirm) {
			logging.SeiLogger.Info("Faktura już istnieje w systemie - pomijam import")
		}
		return nil
	}

	// now check if user requested to upload it as well.
	if importConfig.Upload.Enabled {
		return client.Upload(ctx, getUploadConfig(vip, nip))
	}

	return nil
}
