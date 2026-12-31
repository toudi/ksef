package invoicedb

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
	"ksef/internal/utils"
)

func newUnsyncedTestInvoiceDB(
	t *testing.T,
) (*InvoiceDB, *fakeMetadataStorage, *fakeUploadSessionStorage) {
	t.Helper()

	meta := &fakeMetadataStorage{}
	sessionStorage := &fakeUploadSessionStorage{}
	db, err := NewInvoiceDB(meta, &fakeDataStorage{}, sessionStorage)
	require.NoError(t, err)
	return db, meta, sessionStorage
}

func addUnsyncedTestInvoice(
	t *testing.T,
	meta *fakeMetadataStorage,
	refNo string,
	issueDate time.Time,
	checksum string,
) {
	t.Helper()

	_, created, err := meta.AddIssuedInvoice(context.Background(), InvoiceMetadata{
		RefNo:     refNo,
		IssueDate: issueDate,
		Checksum:  checksum,
	}, nil, false)
	require.NoError(t, err)
	require.True(t, created)
}

func TestInvoiceDBGetUnsyncedIssuedInvoices(t *testing.T) {
	t.Run("current and previous month invoices are unsynced", func(t *testing.T) {
		t.Parallel()

		db, meta, _ := newUnsyncedTestInvoiceDB(t)
		now := time.Now()
		addUnsyncedTestInvoice(t, meta, "FV/current", now, "checksum-current")
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/previous",
			utils.TimeAtPreviousMonth(now),
			"checksum-previous",
		)
		// three months back is outside the current+previous window
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/old",
			utils.TimeMonthsAgo(now, 3),
			"checksum-old",
		)

		unsynced, err := db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Len(t, unsynced, 2)
		require.Equal(t, "checksum-previous", unsynced[0].Invoice.Checksum)
		require.Equal(t, "checksum-current", unsynced[1].Invoice.Checksum)
	})

	t.Run("write-back removes an invoice from unsynced", func(t *testing.T) {
		t.Parallel()

		db, meta, _ := newUnsyncedTestInvoiceDB(t)
		now := time.Now()
		addUnsyncedTestInvoice(t, meta, "FV/current", now, "checksum-current")
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/previous",
			utils.TimeAtPreviousMonth(now),
			"checksum-previous",
		)

		unsynced, err := db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Len(t, unsynced, 2)

		// write back a KSeF ref no - the invoice drops out of the unsynced set
		require.NoError(t, db.SetUploadResult(
			context.Background(),
			unsynced[1].YearMonth,
			"checksum-current",
			UploadResult{KSeFRefNo: "1234567890/20260101000000000001/1"},
		))

		unsynced, err = db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Len(t, unsynced, 1)
		require.Equal(t, "checksum-previous", unsynced[0].Invoice.Checksum)
	})

	t.Run("pending session invoice is not unsynced", func(t *testing.T) {
		t.Parallel()

		db, meta, sessionStorage := newUnsyncedTestInvoiceDB(t)
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/previous",
			utils.TimeAtPreviousMonth(time.Now()),
			"checksum-previous",
		)

		// an invoice already part of a pending upload session is not
		// unsynced, even though it has no KSeF ref no yet
		require.NoError(t, sessionStorage.InitializeSession(
			context.Background(),
			&sessionTypes.UploadSessionResult{
				Timestamp: time.Now(),
				SessionID: "session-1",
				Invoices:  []status.InvoiceInfo{{Checksum: "checksum-previous"}},
			},
		))

		unsynced, err := db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Empty(t, unsynced)
	})

	t.Run("processed session returns invoice to unsynced", func(t *testing.T) {
		t.Parallel()

		db, meta, sessionStorage := newUnsyncedTestInvoiceDB(t)
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/previous",
			utils.TimeAtPreviousMonth(time.Now()),
			"checksum-previous",
		)

		require.NoError(t, sessionStorage.InitializeSession(
			context.Background(),
			&sessionTypes.UploadSessionResult{
				Timestamp: time.Now(),
				SessionID: "session-1",
				Invoices:  []status.InvoiceInfo{{Checksum: "checksum-previous"}},
			},
		))

		// once the session is processed, the invoice is no longer in flight
		// (it would get its KSeF ref no via the status check, in Stage 4)
		processedStatus := &status.StatusResponse{}
		processedStatus.Status.Code = 200
		processedStatus.Invoices = []status.InvoiceInfo{{Checksum: "checksum-previous"}}
		require.NoError(t, sessionStorage.UpdateSessionStatus(
			context.Background(),
			"session-1",
			processedStatus,
		))

		unsynced, err := db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Len(t, unsynced, 1)
		require.Equal(t, "checksum-previous", unsynced[0].Invoice.Checksum)
	})

	t.Run("unknown checksum returns ErrNotFound", func(t *testing.T) {
		t.Parallel()

		db, meta, _ := newUnsyncedTestInvoiceDB(t)
		addUnsyncedTestInvoice(
			t,
			meta,
			"FV/previous",
			utils.TimeAtPreviousMonth(time.Now()),
			"checksum-previous",
		)

		unsynced, err := db.GetUnsyncedIssuedInvoices(context.Background())
		require.NoError(t, err)
		require.Len(t, unsynced, 1)

		require.ErrorIs(t, db.SetUploadResult(
			context.Background(),
			unsynced[0].YearMonth,
			"deadbeef",
			UploadResult{KSeFRefNo: "1234567890/20260101000000000099/1"},
		), ErrNotFound)
	})
}
