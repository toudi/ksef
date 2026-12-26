package uploader

import (
	"ksef/core/client"
	v2 "ksef/internal/client/v2"
	sessionTypes "ksef/internal/client/v2/session/types"

	"github.com/spf13/viper"
)

type Uploader struct {
	Queue sessionTypes.UploadPayload
	// internal pointers
	ksefClient *v2.APIClient
	config     client.UploadConfig
}

func NewUploader(vip *viper.Viper, config client.UploadConfig, ksefClient *v2.APIClient) *Uploader {
	return &Uploader{
		Queue:      make(sessionTypes.UploadPayload),
		config:     config,
		ksefClient: ksefClient,
	}
}
