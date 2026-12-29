package invoices

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ksef/core/client"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestGetUploadConfig(t *testing.T) {
	t.Parallel()

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()

		vip := viper.New()
		vip.Set(cfgKeyDataDir, "data")
		vip.Set("environment", "test")

		config := getUploadConfig(vip, "1234567890")

		require.False(t, config.BatchSession)
		require.Equal(t, os.TempDir(), config.BatchWorkdir)
		require.False(t, config.Wait)
		require.Equal(t, client.DefaultStatusCheckWaitTimeout, config.WaitTimeout)
		require.False(t, config.InvoicePDF)
		require.False(t, config.UPODownload)
		require.False(t, config.UPOConvertToPDF)
		require.Equal(t, client.DefaultStatusCheckWaitTimeout, config.UPOTimeout)

		now := time.Now()
		require.Equal(t, filepath.Join(
			"data", "test", "1234567890",
			now.Format("2006"), now.Format("01"), "upo",
		), config.UPODestDir)
	})

	t.Run("flags override", func(t *testing.T) {
		t.Parallel()

		// bind flags the way cmd/ksef/commands/root.go does: viper.Set
		// cannot hold both a key and its dotted children (e.g.
		// "upload.batch" and "upload.batch.workdir"), flag binding
		// can, because values come from the flag definitions.
		flagSet := pflag.NewFlagSet("upload", pflag.ContinueOnError)
		registerUploadFlags(flagSet)
		require.NoError(t, flagSet.Set(cfgKeyUseBatchSession, "true"))
		require.NoError(t, flagSet.Set(cfgKeyBatchSessionWorkdir, "/tmp/batch-workdir"))
		require.NoError(t, flagSet.Set(cfgKeyStatusWait, "true"))
		require.NoError(t, flagSet.Set(cfgKeyStatusWaitTimeout, "42s"))
		require.NoError(t, flagSet.Set(cfgKeyInvoicePDF, "true"))
		require.NoError(t, flagSet.Set(cfgKeyUPODownload, "true"))
		require.NoError(t, flagSet.Set(cfgKeyUPOPDF, "true"))
		require.NoError(t, flagSet.Set(cfgKeyUPOTimeout, "7s"))

		vip := viper.New()
		require.NoError(t, vip.BindPFlags(flagSet))

		config := getUploadConfig(vip, "1234567890")

		require.True(t, config.BatchSession)
		require.Equal(t, "/tmp/batch-workdir", config.BatchWorkdir)
		require.True(t, config.Wait)
		require.Equal(t, 42*time.Second, config.WaitTimeout)
		require.True(t, config.InvoicePDF)
		require.True(t, config.UPODownload)
		require.True(t, config.UPOConvertToPDF)
		require.Equal(t, 7*time.Second, config.UPOTimeout)
	})
}
