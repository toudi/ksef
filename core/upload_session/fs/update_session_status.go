package fs

import (
	"context"
	"fmt"
	"time"

	"ksef/core/upload_session"
	"ksef/internal/client/v2/session/status"
)

// UpdateSessionStatus applies a status check result to the existing
// session with the given ID. The update only takes effect once the
// session is processed by KSeF: an unprocessed status leaves the entry
// untouched. When processed, the status is recorded (unless the entry
// already carries one), per-invoice info is merged in by checksum, and
// any UPO pages are stored.
func (fs *FSUploadSessionStorage) UpdateSessionStatus(
	_ context.Context,
	sessionID string,
	statusResponse *status.StatusResponse,
	invoices []status.InvoiceInfo,
) error {
	// we don't want to get rid of invoice ID's until they are finished
	// processing
	if !statusResponse.IsProcessed() {
		return nil
	}
	for _, yearMonth := range recentMonths(time.Now()) {
		registry, err := fs.registryFor(yearMonth)
		if err != nil {
			return err
		}
		entry, found := registry.find(sessionID)
		// if session can't be found within this registry that's not the end of the
		// world - simply move on to the next one.
		if !found {
			continue
		}
		for _, invoiceUploadStatus := range invoices {
			if err := setInvoiceUploadStatus(entry, invoiceUploadStatus); err != nil {
				return err
			}
		}
		if entry.isPending() {
			entry.Status = statusResponse
		}
		if len(statusResponse.Upo.Pages) > 0 {
			entry.UPO = statusResponse.Upo.Pages
		}
		return registry.save()
	}
	return fmt.Errorf("%w: %s", upload_session.ErrSessionNotFound, sessionID)
}

// setInvoiceUploadStatus records the upload status of an invoice that
// the session was initialized with. An invoice the session does not
// carry is an error, not a new entry: updates only enrich what
// initialization recorded.
func setInvoiceUploadStatus(ds *diskSession, uploadStatus status.InvoiceInfo) error {
	if ds.invoiceIndex == nil {
		ds.rebuildInvoiceIndex()
	}
	index, ok := ds.invoiceIndex[uploadStatus.Checksum]
	if !ok {
		return fmt.Errorf("%w: %s", upload_session.ErrInvoiceNotFound, uploadStatus.Checksum)
	}
	invoice := ds.Invoices[index]
	invoice.RefNo = uploadStatus.InvoiceNumber
	invoice.KSeFRefNo = uploadStatus.KSeFRefNo
	if len(uploadStatus.Status.Details) > 0 {
		invoice.Errors = uploadStatus.Status.Details
	}
	return nil
}
