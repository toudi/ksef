package client

import (
	"context"
	"errors"
	"time"

	"ksef/internal/client/v2/session/status"
)

// checkSession checks the session status, polling until it is processed
// when config.Wait is set, then applies the result. An unprocessed
// session with Wait disabled is left pending. The first check happens
// immediately; subsequent checks wait for the next poll tick.
func (c *Client) checkSession(
	ctx context.Context,
	config StatusCheckerConfig,
	checker sessionStatusChecker,
	sessionID string,
) error {
	timeoutCtx, cancel := context.WithTimeout(ctx, config.WaitTimeout)
	defer cancel()

	sessionStatusCheckTicker := time.NewTicker(config.pollInterval)
	defer sessionStatusCheckTicker.Stop()

	for {
		statusResponse, err := fetchSessionResult(ctx, checker, sessionID)
		if err != nil {
			return errors.Join(errUnableToCheckStatus, err)
		}
		if statusResponse.IsProcessed() {
			return c.applyStatusResult(ctx, config, sessionID, statusResponse)
		}
		if !config.Wait {
			return nil
		}
		select {
		case <-timeoutCtx.Done():
			return errTimeoutWaitingForStatus
		case <-sessionStatusCheckTicker.C:
		}
	}
}

// fetchSessionResult fetches the session status and, once the session
// is processed, populates its per-invoice results into the response.
func fetchSessionResult(
	ctx context.Context,
	checker sessionStatusChecker,
	sessionID string,
) (*status.StatusResponse, error) {
	statusResponse, err := checker.CheckSessionStatus(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if !statusResponse.IsProcessed() {
		return statusResponse, nil
	}
	invoices, err := checker.GetInvoiceList(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	statusResponse.Invoices = invoices
	return statusResponse, nil
}
