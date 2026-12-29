package upload_session

import (
	"context"
	"errors"

	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
)

var (
	// ErrSessionExists is returned by InitializeSession when a session with
	// the given ID already exists.
	ErrSessionExists = errors.New("upload session already exists")

	// ErrSessionNotFound is returned by UpdateSessionStatus when no session
	// with the given ID exists in the current or the previous month's
	// registry.
	ErrSessionNotFound = errors.New("upload session not found")

	// ErrInvoiceNotFound is returned by UpdateSessionStatus when a status
	// check result mentions an invoice checksum that the session was not
	// initialized with.
	ErrInvoiceNotFound = errors.New("invoice not found")
)

// UploadSessionStorage is the backend for upload session records. All
// operations work on the current and the previous month - the window
// status discovery scans - so no method takes a yearMonth: a new session
// is filed under the month of its initialization timestamp, and an
// existing one is found by session ID. It is deliberately separate from
// InvoiceMetadataStorage: session records are a different concern
// (different lifecycle, different backends) than invoice metadata, so a
// metadata storage implementation must not be forced to implement session
// traversal.
type UploadSessionStorage interface {
	// InitializeSession creates a pending session entry for a freshly
	// uploaded session, carrying only the checksums of the uploaded
	// invoices. It errors if a session with the given ID already exists.
	InitializeSession(
		ctx context.Context,
		result *sessionTypes.UploadSessionResult,
	) error
	// UpdateSessionStatus applies a status check result to an existing
	// session. The update only takes effect once the session is
	// processed by KSeF; an unprocessed status is a no-op. It errors if
	// no session with the given ID exists.
	UpdateSessionStatus(
		ctx context.Context,
		sessionID string,
		status *status.StatusResponse,
		invoices []status.InvoiceInfo,
	) error
	// Sessions returns all recorded upload sessions from the current and
	// the previous month.
	Sessions(ctx context.Context) ([]*UploadSession, error)
	// Delete removes the session with the given ID. Deleting a session
	// that does not exist is a no-op.
	Delete(ctx context.Context, sessionID string) error
	// FetchPendingInvoices returns the set of checksums of invoices that
	// are part of a pending (not yet processed) upload session in the
	// current or the previous month.
	FetchPendingInvoices(ctx context.Context) (map[string]bool, error)
	Close(ctx context.Context) error
}
