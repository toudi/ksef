package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/invoice"
	"ksef/core/ksef"
	"ksef/core/upload_session"
	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
)

// uploadTestMetadataStorage serves a fixed unsynced list from
// GetUnsyncedIssuedInvoices; other methods are not exercised by Upload.
type uploadTestMetadataStorage struct {
	invoicedb.InvoiceMetadataStorage
	unsynced []*invoicedb.StoredInvoice
}

func (f *uploadTestMetadataStorage) GetUnsyncedIssuedInvoices(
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

func (f *uploadTestMetadataStorage) Close(context.Context) error { return nil }

// uploadTestDataStorage serves stored XML content by invoice ID.
type uploadTestDataStorage struct {
	invoicedb.InvoiceDataStorage
	contents map[string]string
}

func (f *uploadTestDataStorage) Open(
	_ context.Context,
	storageId invoicedb.StorageId,
) (io.ReadCloser, error) {
	content, ok := f.contents[storageId.InvoiceID.ID]
	if !ok {
		return nil, errors.New("no stored content for invoice " + storageId.InvoiceID.ID)
	}
	return io.NopCloser(strings.NewReader(content)), nil
}

func (f *uploadTestDataStorage) LocalPath(
	_ invoicedb.StorageId,
) (string, bool) {
	return "", false
}

func (f *uploadTestDataStorage) Close(context.Context) error { return nil }

// uploadTestSessionStorage records InitializeSession calls.
type uploadTestSessionStorage struct {
	upload_session.UploadSessionStorage
	initializations []uploadTestInitialization
}

type uploadTestInitialization struct {
	sessionID string
	timestamp time.Time
	checksums []string
}

func (f *uploadTestSessionStorage) InitializeSession(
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

func (f *uploadTestSessionStorage) FetchPendingInvoices(
	context.Context,
) (map[string]bool, error) {
	return nil, nil
}

func (f *uploadTestSessionStorage) Close(context.Context) error { return nil }

// fakeUploadSession captures the payloads it is handed and returns canned
// results.
type fakeUploadSession struct {
	payloads []sessionTypes.UploadPayload
	results  []*sessionTypes.UploadSessionResult
	err      error
}

func (f *fakeUploadSession) UploadInvoices(
	_ context.Context,
	payload sessionTypes.UploadPayload,
) ([]*sessionTypes.UploadSessionResult, error) {
	f.payloads = append(f.payloads, payload)
	if f.err != nil {
		return nil, f.err
	}
	return f.results, nil
}

func testInvoiceXML(formCode string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<Faktura>
  <Naglowek>
    <KodFormularza wersjaSchemy="1-0E" kodSystemowy="%s">FA</KodFormularza>
    <DataWytworzeniaFa>2026-01-15T00:00:00Z</DataWytworzeniaFa>
  </Naglowek>
  <Fa>
    <P_1>2026-01-15</P_1>
  </Fa>
</Faktura>`, formCode)
}

func testFormCode(systemCode string) ksef.InvoiceFormCode {
	return ksef.InvoiceFormCode{
		SystemCode:    systemCode,
		SchemaVersion: "1-0E",
		Value:         "FA",
	}
}

func testStoredInvoice(
	id, refNo, checksum, offlineQRCode string,
) *invoicedb.StoredInvoice {
	return &invoicedb.StoredInvoice{
		ID:  id,
		NIP: "1234567890",
		YearMonth: invoicedb.YearMonth{
			Year: time.Now().Year(), Month: int(time.Now().Month()),
		},
		Invoice: &invoice.Invoice{
			Type:     invoice.InvoiceTypeIssued,
			RefNo:    refNo,
			Checksum: checksum,
			QRCodes:  invoice.InvoiceQRCodes{Offline: offlineQRCode},
		},
	}
}

func newUploadTestClient(
	t *testing.T,
	meta *uploadTestMetadataStorage,
	data *uploadTestDataStorage,
	sessions *uploadTestSessionStorage,
) *Client {
	t.Helper()

	invoiceDB, err := invoicedb.NewInvoiceDB(meta, data, sessions)
	require.NoError(t, err)

	c, err := Init(
		context.Background(),
		nil,
		invoiceDB,
		nil,
		ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
		"",
		HTTPConfig{},
		WithTokenProvider(fakeTokenProvider{token: "fake-token"}),
		WithUploadSessionStorage(sessions),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestUpload(t *testing.T) {
	t.Run("requires upload session storage", func(t *testing.T) {
		t.Parallel()

		c, err := Init(
			context.Background(),
			nil,
			nil,
			nil,
			ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
			"",
			HTTPConfig{},
			WithTokenProvider(fakeTokenProvider{token: "fake-token"}),
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })

		err = c.Upload(context.Background(), UploadConfig{})
		require.ErrorIs(t, err, errUploadSessionStorageNotSet)
	})

	t.Run("requires invoice DB", func(t *testing.T) {
		t.Parallel()

		c, err := Init(
			context.Background(),
			nil,
			nil,
			nil,
			ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
			"",
			HTTPConfig{},
			WithTokenProvider(fakeTokenProvider{token: "fake-token"}),
			WithUploadSessionStorage(&uploadTestSessionStorage{}),
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })

		err = c.Upload(context.Background(), UploadConfig{})
		require.ErrorIs(t, err, errInvoiceDBNotSet)
	})

	t.Run("empty queue is a no-op", func(t *testing.T) {
		t.Parallel()

		factoryCalled := false
		c := newUploadTestClient(
			t,
			&uploadTestMetadataStorage{},
			&uploadTestDataStorage{},
			&uploadTestSessionStorage{},
		)

		config := UploadConfig{
			uploadSessionFactory: func(UploadConfig) (sessionTypes.UploadSession, error) {
				factoryCalled = true
				return nil, nil
			},
		}
		require.NoError(t, c.Upload(context.Background(), config))
		require.False(t, factoryCalled)
	})

	t.Run("builds queue and records sessions", func(t *testing.T) {
		t.Parallel()

		// one online invoice and one offline invoice, different form codes
		stored := []*invoicedb.StoredInvoice{
			testStoredInvoice("id-1", "FV/1", "checksum-1", ""),
			testStoredInvoice("id-2", "FV/2", "checksum-2", "offline-qr-code"),
		}
		data := &uploadTestDataStorage{
			contents: map[string]string{
				"id-1": testInvoiceXML("FA (3)"),
				"id-2": testInvoiceXML("FA (2)"),
			},
		}
		sessions := &uploadTestSessionStorage{}
		fakeSession := &fakeUploadSession{
			results: []*sessionTypes.UploadSessionResult{
				{
					Timestamp: time.Now(),
					SessionID: "session-1",
					Invoices: []status.InvoiceInfo{
						{Checksum: "checksum-1"},
						{Checksum: "checksum-2"},
					},
				},
			},
		}

		c := newUploadTestClient(
			t,
			&uploadTestMetadataStorage{unsynced: stored},
			data,
			sessions,
		)

		config := UploadConfig{
			uploadSessionFactory: func(UploadConfig) (sessionTypes.UploadSession, error) {
				return fakeSession, nil
			},
		}
		require.NoError(t, c.Upload(context.Background(), config))

		require.Len(t, fakeSession.payloads, 1)
		payload := fakeSession.payloads[0]
		require.Len(t, payload, 2)

		online := payload[testFormCode("FA (3)")]
		require.Len(t, online, 1)
		require.Equal(t, "checksum-1", online[0].Checksum)
		require.Equal(t, testInvoiceXML("FA (3)"), string(online[0].Content))
		require.False(t, online[0].Offline)

		offline := payload[testFormCode("FA (2)")]
		require.Len(t, offline, 1)
		require.Equal(t, "checksum-2", offline[0].Checksum)
		require.Equal(t, testInvoiceXML("FA (2)"), string(offline[0].Content))
		require.True(t, offline[0].Offline)

		// the session result is recorded with the checksums it carried
		require.Len(t, sessions.initializations, 1)
		require.Equal(t, "session-1", sessions.initializations[0].sessionID)
		require.Equal(t, []string{"checksum-1", "checksum-2"}, sessions.initializations[0].checksums)
	})

	t.Run("propagates session error", func(t *testing.T) {
		t.Parallel()

		stored := []*invoicedb.StoredInvoice{
			testStoredInvoice("id-1", "FV/1", "checksum-1", ""),
		}
		sessions := &uploadTestSessionStorage{}
		fakeSession := &fakeUploadSession{err: errors.New("boom")}

		c := newUploadTestClient(
			t,
			&uploadTestMetadataStorage{unsynced: stored},
			&uploadTestDataStorage{
				contents: map[string]string{"id-1": testInvoiceXML("FA (3)")},
			},
			sessions,
		)

		config := UploadConfig{
			uploadSessionFactory: func(UploadConfig) (sessionTypes.UploadSession, error) {
				return fakeSession, nil
			},
		}
		err := c.Upload(context.Background(), config)
		require.ErrorContains(t, err, "boom")
		require.Empty(t, sessions.initializations)
	})
}
