package config

import (
	"os"

	"ksef/core/client"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const (
	cfgKeyUseBatchSession     = "upload.batch"
	cfgKeyBatchSessionWorkdir = "upload.batch.workdir"
)

func UploaderFlags(flagSet *pflag.FlagSet) {
	flagSet.Bool(cfgKeyUseBatchSession, false, "użyj sesji wsadowej (batch). Domyślnie - klient używa sesji interaktywnej")
	flagSet.String(cfgKeyBatchSessionWorkdir, os.TempDir(), "katalog roboczy sesji wsadowej")
}

func GetUploaderConfig(vip *viper.Viper) client.UploadConfig {
	batchWorkdir := os.TempDir()
	if workDir := vip.GetString(cfgKeyBatchSessionWorkdir); workDir != "" {
		batchWorkdir = workDir
	}
	return client.UploadConfig{
		BatchSession: vip.GetBool(cfgKeyUseBatchSession),
		BatchWorkdir: batchWorkdir,
	}
}
