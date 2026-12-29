package invoices

import (
	"ksef/cmd/ksef/flags"
	"ksef/internal/resources"
	"ksef/internal/runtime"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var uploadCommand = &cobra.Command{
	Use:   "upload",
	Short: "wyślij faktury do KSeF",
	RunE:  uploadInvoicesRun,
	Args:  cobra.MaximumNArgs(1),
}

func init() {
	registerUploadFlags(uploadCommand.Flags())
	flags.NIP(uploadCommand.Flags())
	runtime.CertProfileFlag(uploadCommand.Flags())
	InvoicesCommand.AddCommand(uploadCommand)
}

func uploadInvoicesRun(cmd *cobra.Command, _ []string) error {
	vip := viper.GetViper()
	ctx := cmd.Context()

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

	return client.Upload(ctx, getUploadConfig(vip, nip))
}
