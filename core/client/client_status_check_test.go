package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb"
	"ksef/core/ksef"
	"ksef/core/upload_session"
	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
	"ksef/internal/client/v2/upo"
	HTTP "ksef/internal/http"
	"ksef/internal/utils"
)

// statusCheckMetadataStorage serves a fixed unsynced list and records
// SetUploadResult write-backs.
type statusCheckMetadataStorage struct {
	invoicedb.InvoiceMetadataStorage
	unsynced   []*invoicedb.StoredInvoice
	byChecksum map[string]*invoicedb.StoredInvoice
	writeBacks []statusCheckWriteBack
}

type statusCheckWriteBack struct {
	yearMonth invoicedb.YearMonth
	checksum  string
	result    invoicedb.UploadResult
}

func (f *statusCheckMetadataStorage) GetUnsyncedIssuedInvoices(
	_ context.Context,
	yearMonth invoicedb.YearMonth,
) ([]*invoicedb.StoredInvoice, error) {
	var result []*invoicedb.StoredInvoice
	for _, stored := range f.unsynced {
		if stored.YearMonth == yearMonth {
			result = append(result, stored)
		}
	}
	return result, nil
}

func (f *statusCheckMetadataStorage) GetInvoiceByChecksum(
	_ context.Context,
	_ invoicedb.YearMonth,
	checksum string,
) (*invoicedb.StoredInvoice, error) {
	if stored, ok := f.byChecksum[checksum]; ok {
		return stored, nil
	}
	return nil, invoicedb.ErrNotFound
}

func (f *statusCheckMetadataStorage) SetUploadResult(
	_ context.Context,
	yearMonth invoicedb.YearMonth,
	checksum string,
	result invoicedb.UploadResult,
) error {
	f.writeBacks = append(f.writeBacks, statusCheckWriteBack{
		yearMonth: yearMonth,
		checksum:  checksum,
		result:    result,
	})
	return nil
}

func (f *statusCheckMetadataStorage) Close(context.Context) error { return nil }

// statusCheckSessionStorage records InitializeSession and
// UpdateSessionStatus calls.
type statusCheckSessionStorage struct {
	upload_session.UploadSessionStorage
	initializations []uploadTestInitialization
	updates         []statusCheckSessionUpdate
	// sessionsToReturn is what Sessions returns, for
	// CheckPendingUploadSessions tests.
	sessionsToReturn []*upload_session.UploadSession
}

type statusCheckSessionUpdate struct {
	sessionID string
	status    *status.StatusResponse
}

func (f *statusCheckSessionStorage) InitializeSession(
	_ context.Context,
	result *sessionTypes.UploadSessionResult,
) error {
	checksums := make([]string, 0, len(result.Invoices))
	for _, invoiceInfo := range result.Invoices {
		checksums = append(checksums, invoiceInfo.Checksum)
	}
	f.initializations = append(f.initializations, uploadTestInitialization{
		sessionID: result.SessionID,
		timestamp: result.Timestamp,
		checksums: checksums,
	})
	return nil
}

func (f *statusCheckSessionStorage) FetchPendingInvoices(
	context.Context,
) (map[string]bool, error) {
	return nil, nil
}

func (f *statusCheckSessionStorage) UpdateSessionStatus(
	_ context.Context,
	sessionID string,
	statusResponse *status.StatusResponse,
) error {
	f.updates = append(f.updates, statusCheckSessionUpdate{
		sessionID: sessionID,
		status:    statusResponse,
	})
	return nil
}

func (f *statusCheckSessionStorage) Sessions(
	context.Context,
) ([]*upload_session.UploadSession, error) {
	return f.sessionsToReturn, nil
}

func (f *statusCheckSessionStorage) Close(context.Context) error { return nil }

// fakePDFRenderer records RenderInvoice calls.
type fakePDFRenderer struct {
	rendered []*invoicedb.StoredInvoice
}

func (f *fakePDFRenderer) RenderInvoice(
	_ context.Context,
	stored *invoicedb.StoredInvoice,
) error {
	f.rendered = append(f.rendered, stored)
	return nil
}

// statusCheckServerState drives a fake KSeF status endpoint. The first
// processAfter status responses report the session as unprocessed; the
// following ones report it processed. processAfter < 0 means the session
// never becomes processed.
type statusCheckServerState struct {
	mu           sync.Mutex
	statusCalls  int
	processAfter int
	invoices     []status.InvoiceInfo
	upoPages     []upo.UPODownloadPage
	upoContent   string
}

func (s *statusCheckServerState) ServeHTTP(
	w http.ResponseWriter, r *http.Request,
) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/v2/sessions/") &&
		strings.HasSuffix(r.URL.Path, "/invoices"):
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status.SessionInvoicesResponse{
			Invoices: s.invoices,
		})
	case strings.HasPrefix(r.URL.Path, "/v2/sessions/"):
		s.mu.Lock()
		s.statusCalls++
		call := s.statusCalls
		s.mu.Unlock()
		processed := s.processAfter >= 0 && call > s.processAfter
		code := 100
		if processed {
			code = 200
		}
		resp := status.StatusResponse{}
		resp.Status.Code = code
		resp.Status.Description = "status"
		if processed {
			resp.Upo.Pages = s.upoPages
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	case strings.HasPrefix(r.URL.Path, "/upo/"):
		_, _ = w.Write([]byte(s.upoContent))
	default:
		http.NotFound(w, r)
	}
}

func newStatusCheckTestClient(
	t *testing.T,
	meta *statusCheckMetadataStorage,
	data *uploadTestDataStorage,
	sessions *statusCheckSessionStorage,
	renderer *fakePDFRenderer,
) *Client {
	t.Helper()

	invoiceDB, err := invoicedb.NewInvoiceDB(meta, data, sessions)
	require.NoError(t, err)

	initializers := []ClientInitializer{
		WithTokenProvider(fakeTokenProvider{token: "fake-token"}),
		WithUploadSessionStorage(sessions),
	}
	if renderer != nil {
		initializers = append(initializers, WithPDFRenderer(renderer))
	}

	c, err := Init(
		context.Background(),
		nil,
		invoiceDB,
		nil,
		ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
		"",
		HTTPConfig{},
		initializers...,
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// statusCheckTestSetup builds the stored invoices, data storage and fake
// upload session for the two-invoice scenarios below.
func statusCheckTestSetup(
	offlineSecond bool,
) ([]*invoicedb.StoredInvoice, *uploadTestDataStorage, *fakeUploadSession) {
	offlineQR := ""
	if offlineSecond {
		offlineQR = "offline-qr-code"
	}
	stored := []*invoicedb.StoredInvoice{
		testStoredInvoice("id-1", "FV/1", "a1b2c3d4", ""),
		testStoredInvoice("id-2", "FV/2", "e5f6a7b8", offlineQR),
	}
	data := &uploadTestDataStorage{
		contents: map[string]string{
			"id-1": testInvoiceXML("FA (3)"),
			"id-2": testInvoiceXML("FA (3)"),
		},
	}
	fakeSession := &fakeUploadSession{
		results: []*sessionTypes.UploadSessionResult{
			{
				Timestamp: time.Now(),
				SessionID: "session-1",
				Invoices: []status.InvoiceInfo{
					{Checksum: "a1b2c3d4"},
					{Checksum: "e5f6a7b8"},
				},
			},
		},
	}
	return stored, data, fakeSession
}

func statusCheckUploadConfig(
	server *httptest.Server,
	fakeSession *fakeUploadSession,
) UploadConfig {
	return UploadConfig{
		uploadSessionFactory: func(UploadConfig) (sessionTypes.UploadSession, error) {
			return fakeSession, nil
		},
		StatusCheckerConfig: StatusCheckerConfig{
			statusCheckerFactory: func() sessionStatusChecker {
				return status.NewSessionStatusChecker(HTTP.NewClient(server.URL))
			},
		},
	}
}

func TestStatusCheck(t *testing.T) {
	t.Run("processed session writes back ref nos and errors", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(false)
		state := &statusCheckServerState{
			processAfter: 0,
			invoices: []status.InvoiceInfo{
				{
					ChecksumBase64: utils.HexToBase64("a1b2c3d4"),
					Checksum:       "a1b2c3d4",
					InvoiceNumber:  "FV/1",
					KSeFRefNo:      "1234567890-20260415-010080615740-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
				{
					ChecksumBase64: utils.HexToBase64("e5f6a7b8"),
					Checksum:       "e5f6a7b8",
					InvoiceNumber:  "FV/2",
					Status: status.InvoiceStatus{
						Code:        400,
						Description: "bad invoice",
						Details:     []string{"detail-1"},
					},
				},
			},
		}
		server := httptest.NewServer(state)
		defer server.Close()

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := statusCheckUploadConfig(server, fakeSession)
		config.Wait = true
		config.WaitTimeout = time.Minute
		config.pollInterval = 10 * time.Millisecond
		require.NoError(t, c.Upload(context.Background(), config))

		require.Len(t, sessions.updates, 1)
		require.Equal(t, "session-1", sessions.updates[0].sessionID)
		require.Len(t, sessions.updates[0].status.Invoices, 2)

		require.Len(t, meta.writeBacks, 2)
		require.Equal(t, "a1b2c3d4", meta.writeBacks[0].checksum)
		require.Equal(t, "1234567890-20260415-010080615740-E4", meta.writeBacks[0].result.KSeFRefNo)
		require.Equal(t, "e5f6a7b8", meta.writeBacks[1].checksum)
		// the status description is prepended to the details by GetInvoiceList
		expectedErrors := []string{"bad invoice", "detail-1"}
		require.Equal(t, expectedErrors, meta.writeBacks[1].result.UploadErrors)
	})

	t.Run("unprocessed session is polled until processed", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(false)
		state := &statusCheckServerState{
			processAfter: 2,
			invoices: []status.InvoiceInfo{
				{
					ChecksumBase64: utils.HexToBase64("a1b2c3d4"),
					Checksum:       "a1b2c3d4",
					InvoiceNumber:  "FV/1",
					KSeFRefNo:      "1234567890-20260415-010080615740-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
				{
					ChecksumBase64: utils.HexToBase64("e5f6a7b8"),
					Checksum:       "e5f6a7b8",
					InvoiceNumber:  "FV/2",
					KSeFRefNo:      "1234567890-20260415-010080615741-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
			},
		}
		server := httptest.NewServer(state)
		defer server.Close()

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := statusCheckUploadConfig(server, fakeSession)
		config.Wait = true
		config.WaitTimeout = 5 * time.Second
		config.pollInterval = 10 * time.Millisecond
		require.NoError(t, c.Upload(context.Background(), config))

		require.Len(t, sessions.updates, 1)
		require.Len(t, meta.writeBacks, 2)
		require.Equal(t, "1234567890-20260415-010080615740-E4", meta.writeBacks[0].result.KSeFRefNo)
		require.Equal(t, "1234567890-20260415-010080615741-E4", meta.writeBacks[1].result.KSeFRefNo)
	})

	t.Run("timeout leaves the session pending", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(false)
		state := &statusCheckServerState{processAfter: -1}
		server := httptest.NewServer(state)
		defer server.Close()

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := statusCheckUploadConfig(server, fakeSession)
		config.Wait = true
		config.WaitTimeout = 40 * time.Millisecond
		config.pollInterval = 10 * time.Millisecond
		err := c.Upload(context.Background(), config)
		require.ErrorIs(t, err, errTimeoutWaitingForStatus)

		// the session was recorded, but never updated or written back
		require.Len(t, sessions.initializations, 1)
		require.Empty(t, sessions.updates)
		require.Empty(t, meta.writeBacks)
	})

	t.Run("downloads UPO and renders PDFs", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(true)
		state := &statusCheckServerState{
			processAfter: 0,
			invoices: []status.InvoiceInfo{
				{
					ChecksumBase64: utils.HexToBase64("a1b2c3d4"),
					Checksum:       "a1b2c3d4",
					InvoiceNumber:  "FV/1",
					KSeFRefNo:      "1234567890-20260415-010080615740-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
				{
					ChecksumBase64: utils.HexToBase64("e5f6a7b8"),
					Checksum:       "e5f6a7b8",
					InvoiceNumber:  "FV/2",
					KSeFRefNo:      "1234567890-20260415-010080615741-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
			},
			upoContent: "<UPO>upo-content</UPO>",
		}
		server := httptest.NewServer(state)
		defer server.Close()
		state.upoPages = []upo.UPODownloadPage{
			{ReferenceNumber: "upo-1", DownloadUrl: server.URL + "/upo/upo-1.xml"},
		}

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		renderer := &fakePDFRenderer{}
		c := newStatusCheckTestClient(t, meta, data, sessions, renderer)

		destDir := t.TempDir()
		config := statusCheckUploadConfig(server, fakeSession)
		config.Wait = true
		config.WaitTimeout = time.Minute
		config.pollInterval = 10 * time.Millisecond
		config.UPODownload = true
		config.UPODestDir = destDir
		config.InvoicePDF = true
		require.NoError(t, c.Upload(context.Background(), config))

		content, err := os.ReadFile(filepath.Join(destDir, "upo-1.xml"))
		require.NoError(t, err)
		require.Equal(t, "<UPO>upo-content</UPO>", string(content))

		// both invoices are rendered: the offline one's import-time
		// PDF is provisional, and the upload confirmation re-renders
		// it with the KSeF ref no
		require.Len(t, renderer.rendered, 2)
		require.Equal(t, "id-1", renderer.rendered[0].ID)
		require.Equal(t, "id-2", renderer.rendered[1].ID)
	})

	t.Run("no status check without Wait", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(false)
		noCall := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("status endpoint must not be called without Wait")
		})
		server := httptest.NewServer(noCall)
		defer server.Close()

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := statusCheckUploadConfig(server, fakeSession)
		require.NoError(t, c.Upload(context.Background(), config))

		require.Len(t, sessions.initializations, 1)
		require.Empty(t, sessions.updates)
		require.Empty(t, meta.writeBacks)
	})

	t.Run("UPO download without a destination is rejected", func(t *testing.T) {
		t.Parallel()

		stored, data, fakeSession := statusCheckTestSetup(false)
		noCall := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("status endpoint must not be called for an invalid config")
		})
		server := httptest.NewServer(noCall)
		defer server.Close()

		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		sessions := &statusCheckSessionStorage{}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := statusCheckUploadConfig(server, fakeSession)
		config.Wait = true
		config.WaitTimeout = time.Minute
		config.UPODownload = true
		err := c.Upload(context.Background(), config)
		require.ErrorIs(t, err, errUPODestDirNotSet)

		// the upload was recorded, but no status check ran
		require.Len(t, sessions.initializations, 1)
		require.Empty(t, sessions.updates)
		require.Empty(t, meta.writeBacks)
	})
}

func TestCheckPendingUploadSessions(t *testing.T) {
	t.Run("checks only pending sessions", func(t *testing.T) {
		t.Parallel()

		stored, data, _ := statusCheckTestSetup(false)
		state := &statusCheckServerState{
			processAfter: 0,
			invoices: []status.InvoiceInfo{
				{
					ChecksumBase64: utils.HexToBase64("a1b2c3d4"),
					Checksum:       "a1b2c3d4",
					InvoiceNumber:  "FV/1",
					KSeFRefNo:      "1234567890-20260415-010080615740-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
				{
					ChecksumBase64: utils.HexToBase64("e5f6a7b8"),
					Checksum:       "e5f6a7b8",
					InvoiceNumber:  "FV/2",
					KSeFRefNo:      "1234567890-20260415-010080615741-E4",
					Status:         status.InvoiceStatus{Code: 200, Description: "ok"},
				},
			},
		}
		server := httptest.NewServer(state)
		defer server.Close()

		processed := status.StatusResponse{}
		processed.Status.Code = 200
		sessions := &statusCheckSessionStorage{
			sessionsToReturn: []*upload_session.UploadSession{
				{RefNo: "session-pending", Timestamp: time.Now()},
				{RefNo: "session-done", Timestamp: time.Now(), Status: &processed},
			},
		}
		meta := &statusCheckMetadataStorage{
			unsynced: stored,
			byChecksum: map[string]*invoicedb.StoredInvoice{
				"a1b2c3d4": stored[0],
				"e5f6a7b8": stored[1],
			},
		}
		c := newStatusCheckTestClient(t, meta, data, sessions, nil)

		config := StatusCheckerConfig{
			Wait:         true,
			WaitTimeout:  time.Minute,
			pollInterval: 10 * time.Millisecond,
			statusCheckerFactory: func() sessionStatusChecker {
				return status.NewSessionStatusChecker(HTTP.NewClient(server.URL))
			},
		}
		require.NoError(t, c.CheckPendingUploadSessions(context.Background(), config))

		// only the pending session was checked; the processed one was skipped
		require.Len(t, sessions.updates, 1)
		require.Equal(t, "session-pending", sessions.updates[0].sessionID)
		require.Len(t, meta.writeBacks, 2)
	})
}

// TestStatusCheckServerState verifies the fake server reports the session
// unprocessed for the first processAfter calls and processed afterwards.
func TestStatusCheckServerState(t *testing.T) {
	t.Parallel()

	state := &statusCheckServerState{processAfter: 1}
	server := httptest.NewServer(state)
	defer server.Close()

	checker := status.NewSessionStatusChecker(HTTP.NewClient(server.URL))
	resp, err := checker.CheckSessionStatus(context.Background(), "session-1")
	require.NoError(t, err)
	require.False(t, resp.IsProcessed())

	resp, err = checker.CheckSessionStatus(context.Background(), "session-1")
	require.NoError(t, err)
	require.True(t, resp.IsProcessed())
}
