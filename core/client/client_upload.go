package client

import (
	"context"
	"errors"
	"fmt"

	"ksef/core/invoicedb"
	"ksef/internal/client/v2/session/batch"
	"ksef/internal/client/v2/session/interactive"
	sessionTypes "ksef/internal/client/v2/session/types"
	"ksef/internal/logging"
	"ksef/internal/parser/sei"
)

var (
	errUploadSessionStorageNotSet = errors.New("upload session storage not set")
	errInvoiceDBNotSet            = errors.New("invoice DB not set")
	errCertsDBNotSet              = errors.New("certsDB not set")
)

// Upload uploads the unsynced issued invoices (current + previous month,
// excluding invoices already part of a pending upload session) through an
// interactive or batch session, and records each resulting session as
// pending in the upload session storage. When config.Wait is set, the
// recorded sessions are then status-checked: ref nos / upload errors are
// written back, and UPO and invoice PDFs are produced as enabled. Without
// Wait the recorded sessions stay pending until checked.
func (c *Client) Upload(
	ctx context.Context,
	config UploadConfig,
) error {
	if c.uploadSessionStorage == nil {
		return errUploadSessionStorageNotSet
	}
	if c.invoiceDB == nil {
		return errInvoiceDBNotSet
	}

	// the invoiceDB will take care of getting rid of invoices that are already pending
	// so the client never needs to care about such a thing.
	unsynced, err := c.invoiceDB.GetUnsyncedIssuedInvoices(ctx)
	if err != nil {
		return err
	}
	if len(unsynced) == 0 {
		logging.UploadLogger.Info("no unsynced invoices")
		return nil
	}

	payload, err := c.buildUploadPayload(ctx, unsynced)
	if err != nil {
		return err
	}

	// there are two types of upload modes - interactive (sends one invoice at a time)
	// or batch (you create an archive and upload the archive to the API). User can force
	// the batch mode therefore we need to check for that. However both of them have a
	// common interface.
	session, err := c.makeUploadSession(config)
	if err != nil {
		return err
	}

	// under the hood the API mandates that we group the invoices by their form code
	// therefore this is why receive a slice of results in return (so basically - for each of
	// the form codes we get an upload session)
	results, err := session.UploadInvoices(ctx, payload)
	if err != nil {
		return err
	}

	sessionIDs := make([]string, 0, len(results))
	for _, result := range results {
		if err := c.uploadSessionStorage.InitializeSession(ctx, result); err != nil {
			return err
		}
		sessionIDs = append(sessionIDs, result.SessionID)
	}

	if config.Wait {
		return c.CheckSessions(ctx, config.StatusCheckerConfig, sessionIDs)
	}

	return nil
}

// makeUploadSession builds the upload session for the given config: a batch
// session when config.BatchSession is set, an interactive session
// otherwise. A factory set on the config (a testing seam) takes
// precedence.
func (c *Client) makeUploadSession(
	config UploadConfig,
) (sessionTypes.UploadSession, error) {
	// just a fake one for the tests
	if config.uploadSessionFactory != nil {
		return config.uploadSessionFactory(config)
	}
	if c.certsDB == nil {
		return nil, errCertsDBNotSet
	}
	if config.BatchSession {
		return batch.NewSession(
			c.authenticatedHTTPClient(), c.certsDB, config.BatchWorkdir,
		), nil
	}
	return interactive.NewSession(c.authenticatedHTTPClient(), c.certsDB), nil
}

// buildUploadPayload groups the unsynced invoices by form code. The form
// code is parsed from each stored XML document, and the Offline flag is
// derived from the presence of an offline QR code.
func (c *Client) buildUploadPayload(
	ctx context.Context,
	unsynced []*invoicedb.StoredInvoice,
) (sessionTypes.UploadPayload, error) {
	payload := make(sessionTypes.UploadPayload)

	for _, stored := range unsynced {
		if stored.Invoice == nil {
			return nil, fmt.Errorf("stored invoice %s has no invoice data", stored.ID)
		}

		content, err := c.invoiceDB.ReadInvoice(ctx, stored)
		if err != nil {
			return nil, err
		}

		// TODO: maybe store the form code inside the metadata DB? I'm not sold on that though
		parsed, err := sei.ParseInvoiceContent(content)
		if err != nil {
			return nil, fmt.Errorf("unable to parse stored invoice %s: %w", stored.ID, err)
		}

		formCode := parsed.Metadata.HeaderFormCode
		payload[formCode] = append(payload[formCode], sessionTypes.Invoice{
			Name:     stored.ID + ".xml",
			Content:  content,
			Checksum: stored.Invoice.Checksum,
			Offline:  stored.Invoice.QRCodes.Offline != "",
		})
	}

	return payload, nil
}
