package fs_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/upload_session"
	"ksef/core/upload_session/fs"
	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
	"ksef/internal/client/v2/upo"
	"ksef/internal/utils"
)

func TestSessionsMissingFile(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Empty(t, sessions)
}

// uploadResult builds the *sessionTypes.UploadSessionResult shape
// interactive/batch UploadInvoices returns: checksums only, no status yet.
func uploadResult(sessionID string, timestamp time.Time, checksums ...string) *sessionTypes.UploadSessionResult {
	invoices := make([]status.InvoiceInfo, 0, len(checksums))
	for _, checksum := range checksums {
		invoices = append(invoices, status.InvoiceInfo{Checksum: checksum})
	}
	return &sessionTypes.UploadSessionResult{
		Timestamp: timestamp,
		SessionID: sessionID,
		Invoices:  invoices,
	}
}

func TestInitializeSessionCreatesPendingSession(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	storage := fs.NewFSUploadSessionStorage(root)

	// the shape interactive/batch UploadInvoices returns: checksums only,
	// no status yet
	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1", "checksum-2")))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.True(t, sessions[0].IsPending())
	require.Equal(t, "session-1", sessions[0].RefNo)
	require.Equal(t, []string{"checksum-1", "checksum-2"}, sessions[0].PendingHashes())

	// round-trip through YAML on disk
	reloaded := fs.NewFSUploadSessionStorage(root)
	sessions, err = reloaded.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Equal(t, []string{"checksum-1", "checksum-2"}, sessions[0].PendingHashes())
}

func TestInitializeSessionExistingSession(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1")))
	require.ErrorIs(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-2")), upload_session.ErrSessionExists)

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
}

func TestUpdateSessionStatusEnrichesExistingSessionAcrossMonths(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	storage := fs.NewFSUploadSessionStorage(root)
	now := time.Now()
	previous := utils.TimeAtPreviousMonth(now)

	// the upload happened last month: the session is filed under the
	// month of its timestamp
	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", previous, "checksum-1", "checksum-2")))

	// the status check runs this month and enriches the entry in the
	// previous month's registry, not a new one in the current month's
	statusResponse := &status.StatusResponse{}
	statusResponse.Status.Code = 200
	statusResponse.Status.Description = "processed"
	statusResponse.Upo.Pages = []upo.UPODownloadPage{
		{ReferenceNumber: "upo-1", DownloadUrl: "https://example.com/upo/1"},
	}
	statusResponse.InvoiceCount = 2
	statusResponse.SuccessfulInvoiceCount = 1
	statusResponse.FailedInvoiceCount = 1

	statusResponse.Invoices = []status.InvoiceInfo{
		{
			Checksum:      "checksum-1",
			InvoiceNumber: "FV/2026/04/00001",
			KSeFRefNo:     "1234567890/20260415000000000001/1",
			Status:        status.InvoiceStatus{Code: 200},
		},
		{
			Checksum:      "checksum-2",
			InvoiceNumber: "FV/2026/04/00002",
			Status:        status.InvoiceStatus{Code: 400, Description: "rejected", Details: []string{"invalid document"}},
		},
	}
	require.NoError(t, storage.UpdateSessionStatus(context.Background(), "session-1", statusResponse))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.NotNil(t, sessions[0].Status)
	require.Equal(t, 200, sessions[0].Status.Status.Code)
	require.Len(t, sessions[0].Invoices, 2)
	require.Equal(t, "FV/2026/04/00001", sessions[0].Invoices[0].RefNo)
	require.Equal(t, "1234567890/20260415000000000001/1", sessions[0].Invoices[0].KSeFRefNo)
	require.Equal(t, []string{"invalid document"}, sessions[0].Invoices[1].Errors)
	require.Equal(t, statusResponse.Upo.Pages, sessions[0].UPO)
	require.Nil(t, sessions[0].PendingHashes())
	require.False(t, sessions[0].IsPending())

	// the processed status and per-invoice info survive the YAML round-trip
	reloaded := fs.NewFSUploadSessionStorage(root)
	sessions, err = reloaded.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Equal(t, "1234567890/20260415000000000001/1", sessions[0].Invoices[0].KSeFRefNo)
}

func TestUpdateSessionStatusUnknownSession(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	statusResponse := &status.StatusResponse{}
	statusResponse.Status.Code = 200
	require.ErrorIs(t, storage.UpdateSessionStatus(context.Background(), "no-such-session", statusResponse),
		upload_session.ErrSessionNotFound)
}

func TestUpdateSessionStatusUnknownInvoice(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1")))

	// the status check mentions an invoice the session was not
	// initialized with: the update is rejected and nothing is recorded
	statusResponse := &status.StatusResponse{}
	statusResponse.Status.Code = 200
	statusResponse.Invoices = []status.InvoiceInfo{
		{Checksum: "checksum-unknown", InvoiceNumber: "FV/2026/04/00001"},
	}
	require.ErrorIs(t, storage.UpdateSessionStatus(context.Background(), "session-1", statusResponse), upload_session.ErrInvoiceNotFound)

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Nil(t, sessions[0].Status)
	require.True(t, sessions[0].IsPending())
}

func TestUpdateSessionStatusUnprocessedIsNoOp(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1")))

	// the session is not processed yet: the update must not record a
	// status, or the invoice would drop out of the pending set early
	statusResponse := &status.StatusResponse{}
	statusResponse.Status.Code = 100
	require.NoError(t, storage.UpdateSessionStatus(context.Background(), "session-1", statusResponse))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Nil(t, sessions[0].Status)
	require.True(t, sessions[0].IsPending())
	require.Equal(t, []string{"checksum-1"}, sessions[0].PendingHashes())
}

func TestUpdateSessionStatusInvoiceErrors(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1")))

	statusResponse := &status.StatusResponse{}
	statusResponse.Status.Code = 200
	statusResponse.Invoices = []status.InvoiceInfo{
		{
			Checksum:      "checksum-1",
			InvoiceNumber: "FV/2026/04/00001",
			Status:        status.InvoiceStatus{Code: 400, Details: []string{"rejected"}},
		},
	}
	require.NoError(t, storage.UpdateSessionStatus(context.Background(), "session-1", statusResponse))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.False(t, sessions[0].IsPending())
	require.Equal(t, []string{"rejected"}, sessions[0].Invoices[0].Errors)
}

func TestDelete(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	storage := fs.NewFSUploadSessionStorage(root)

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", time.Now(), "checksum-1")))

	sessions, err := storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)

	// deleting an unknown session is a no-op
	require.NoError(t, storage.Delete(context.Background(), "no-such-session"))
	sessions, err = storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 1)

	require.NoError(t, storage.Delete(context.Background(), "session-1"))
	sessions, err = storage.Sessions(context.Background())
	require.NoError(t, err)
	require.Empty(t, sessions)

	// the deletion survives a YAML round-trip
	reloaded := fs.NewFSUploadSessionStorage(root)
	sessions, err = reloaded.Sessions(context.Background())
	require.NoError(t, err)
	require.Empty(t, sessions)
}

func TestFetchPendingInvoices(t *testing.T) {
	storage := fs.NewFSUploadSessionStorage(filepath.Join(t.TempDir(), "data"))
	now := time.Now()
	previous := utils.TimeAtPreviousMonth(now)

	// a pending session from last month carries checksum-pending
	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-1", previous, "checksum-pending")))
	// a processed session from this month contributes nothing
	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-2", now, "checksum-processed")))
	processed := &status.StatusResponse{}
	processed.Status.Code = 200
	require.NoError(t, storage.UpdateSessionStatus(context.Background(), "session-2", processed))

	pending, err := storage.FetchPendingInvoices(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"checksum-pending": true}, pending)
}

func TestSaveSortsNewestFirst(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	storage := fs.NewFSUploadSessionStorage(root)
	now := time.Now()

	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-old", now, "checksum-old")))
	require.NoError(t, storage.InitializeSession(context.Background(), uploadResult("session-new", now.Add(time.Hour), "checksum-new")))

	reloaded := fs.NewFSUploadSessionStorage(root)
	sessions, err := reloaded.Sessions(context.Background())
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	require.Equal(t, "session-new", sessions[0].RefNo)
	require.Equal(t, "session-old", sessions[1].RefNo)
}
