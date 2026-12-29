package client

import (
	"errors"
	"time"
)

var errUPODestDirNotSet = errors.New(
	"UPO download requested but no destination set",
)

// StatusCheckerConfig controls the post-upload status checking performed
// by Upload when Wait is set: polling session status until it is
// processed, writing back KSeF ref nos / upload errors, downloading UPO
// and rendering invoice PDFs. It is a plain struct - the cmd layer
// translates viper flags into it.
type StatusCheckerConfig struct {
	// Wait polls session status until the session is processed or
	// WaitTimeout elapses. Without Wait no status checking runs at all.
	Wait bool
	// WaitTimeout bounds the polling. Zero falls back to
	// DefaultStatusCheckWaitTimeout.
	WaitTimeout time.Duration
	// InvoicePDF renders a PDF for each successfully processed invoice.
	InvoicePDF bool
	// UPODownload downloads the UPO for processed sessions.
	UPODownload bool
	// UPOConvertToPDF converts downloaded UPO files to PDF. Deferred:
	// the core path downloads UPO only, conversion is not performed.
	UPOConvertToPDF bool
	// UPOTimeout bounds the UPO download. Zero falls back to
	// DefaultStatusCheckWaitTimeout.
	UPOTimeout time.Duration
	// UPODestDir is the directory UPO files are written to.
	UPODestDir string

	// pollInterval is the delay between status polls. Zero falls back
	// to defaultPollInterval. It is a testing seam: production callers
	// leave it unset.
	pollInterval time.Duration
	// statusCheckerFactory, when set, builds the session status checker
	// used by the status-check step instead of one built on the client's
	// authenticated HTTP client. It is a testing seam: production
	// callers leave it unset.
	statusCheckerFactory func() sessionStatusChecker
}

// withDefaults returns a copy of the config with the zero-value timeouts
// and poll interval replaced by their defaults. Callers may rely on the
// returned config being fully populated.
func (c StatusCheckerConfig) withDefaults() StatusCheckerConfig {
	if c.WaitTimeout <= 0 {
		c.WaitTimeout = DefaultStatusCheckWaitTimeout
	}
	if c.UPOTimeout <= 0 {
		c.UPOTimeout = DefaultStatusCheckWaitTimeout
	}
	if c.pollInterval <= 0 {
		c.pollInterval = defaultPollInterval
	}
	return c
}

// Validate reports a configuration error: downloading UPO requires a
// destination directory.
func (c StatusCheckerConfig) Validate() error {
	if c.UPODownload && c.UPODestDir == "" {
		return errUPODestDirNotSet
	}
	return nil
}
