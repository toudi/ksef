package client

import (
	"context"
	"errors"
	"time"

	"ksef/internal/client/v2/session/status"
	"ksef/internal/logging"
)

var (
	errUnableToCheckStatus     = errors.New("unable to check session status")
	errTimeoutWaitingForStatus = errors.New("timed out waiting for session status")
	errPDFRendererNotSet       = errors.New(
		"PDF rendering requested but no renderer set",
	)
)

const (
	// DefaultStatusCheckWaitTimeout bounds status polling when the config does not
	// set one, mirroring the legacy status-checker default. Exported so
	// the cmd layer can use the same value as the flag default.
	DefaultStatusCheckWaitTimeout = 5 * time.Minute
	// defaultPollInterval is the delay between status polls.
	defaultPollInterval = 5 * time.Second
)

// sessionStatusChecker polls KSeF for the status of an upload session and
// the per-invoice results of a processed session. It is satisfied by
// *status.SessionStatusChecker.
type sessionStatusChecker interface {
	CheckSessionStatus(ctx context.Context, sessionID string) (*status.StatusResponse, error)
	GetInvoiceList(ctx context.Context, sessionID string) ([]status.InvoiceInfo, error)
}

// CheckSessions runs the status-check step for the given sessions: it
// polls each session until it is processed, then records the result in
// the session storage, writes per-invoice KSeF ref nos / upload errors
// back into the invoice registries, downloads UPO and renders invoice
// PDFs, as enabled by config. Only the session IDs are needed - the
// status is always fetched fresh from KSeF.
func (c *Client) CheckSessions(
	ctx context.Context,
	config StatusCheckerConfig,
	sessionIDs []string,
) error {
	if c.invoiceDB == nil {
		return errInvoiceDBNotSet
	}
	config = config.withDefaults()
	if err := config.Validate(); err != nil {
		return err
	}
	checker := c.makeStatusChecker(config)
	for _, sessionID := range sessionIDs {
		if err := c.checkSession(ctx, config, checker, sessionID); err != nil {
			return err
		}
	}
	return nil
}

// CheckPendingUploadSessions discovers the pending (not yet processed)
// upload sessions recorded in the upload session storage and checks
// them, as enabled by config. It is the standalone counterpart of the
// status-check step Upload runs for the sessions it just recorded.
func (c *Client) CheckPendingUploadSessions(
	ctx context.Context,
	config StatusCheckerConfig,
) error {
	if c.uploadSessionStorage == nil {
		return errUploadSessionStorageNotSet
	}
	sessions, err := c.uploadSessionStorage.Sessions(ctx)
	if err != nil {
		return err
	}
	sessionIDs := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session.IsPending() {
			sessionIDs = append(sessionIDs, session.RefNo)
		}
	}
	if len(sessionIDs) == 0 {
		logging.UploadLogger.Info("no pending upload sessions")
		return nil
	}
	return c.CheckSessions(ctx, config, sessionIDs)
}

func (c *Client) makeStatusChecker(config StatusCheckerConfig) sessionStatusChecker {
	// unit tests seam
	if config.statusCheckerFactory != nil {
		return config.statusCheckerFactory()
	}
	return status.NewSessionStatusChecker(c.authenticatedHTTPClient())
}
