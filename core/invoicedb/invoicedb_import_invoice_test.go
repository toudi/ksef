package invoicedb

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice"
	"ksef/core/ksef"
	"ksef/core/upload_session"
	"ksef/internal/client/v2/session/status"
	sessionTypes "ksef/internal/client/v2/session/types"
	internalinvoice "ksef/internal/invoice"
	inputprocessors "ksef/internal/sei/input_processors"
	"ksef/internal/utils"
)

// fakeMetadataStorage is an in-memory InvoiceMetadataStorage. AddIssuedInvoice
// dedupes on the checksum within the month derived from the issue date,
// mirroring the monthly registry.
type fakeMetadataStorage struct {
	entries []*fakeStoredInvoice
}

type fakeStoredInvoice struct {
	yearMonth YearMonth
	meta      InvoiceMetadata
	stored    *StoredInvoice
}

func (f *fakeMetadataStorage) AddIssuedInvoice(
	_ context.Context,
	meta InvoiceMetadata,
	_ *internalinvoice.Invoice,
	_ bool,
) (*StoredInvoice, bool, error) {
	yearMonth := YearMonth{
		Year:  meta.IssueDate.Year(),
		Month: int(meta.IssueDate.Month()),
	}
	for _, entry := range f.entries {
		if entry.yearMonth == yearMonth && entry.meta.Checksum == meta.Checksum {
			return entry.stored, false, nil
		}
	}

	// an invoice with the same ref no may be overwritten only if it was
	// not pushed to KSeF yet
	for _, entry := range f.entries {
		if entry.yearMonth == yearMonth && entry.meta.RefNo == meta.RefNo &&
			meta.CorrectionOf == "" {
			if entry.stored.Invoice.KSeFRefNo != "" {
				return nil, false, errors.New("cannot overwrite invoice as it was already sent to KSeF")
			}
			entry.meta = meta
			entry.stored.Invoice.Checksum = meta.Checksum
			return entry.stored, true, nil
		}
	}

	stored := &StoredInvoice{
		ID: fmt.Sprintf("id-%d", len(f.entries)+1),
		Invoice: &invoice.Invoice{
			Type:     invoice.InvoiceTypeIssued,
			RefNo:    meta.RefNo,
			Checksum: meta.Checksum,
		},
		YearMonth: yearMonth,
	}
	f.entries = append(f.entries, &fakeStoredInvoice{
		yearMonth: yearMonth,
		meta:      meta,
		stored:    stored,
	})
	return stored, true, nil
}

func (f *fakeMetadataStorage) GetInvoiceByRefNo(
	_ context.Context,
	yearMonth YearMonth,
	refNo string,
) (*StoredInvoice, error) {
	for _, entry := range f.entries {
		if entry.yearMonth == yearMonth && entry.meta.RefNo == refNo {
			return entry.stored, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeMetadataStorage) GetInvoiceByChecksum(
	_ context.Context,
	yearMonth YearMonth,
	checksum string,
) (*StoredInvoice, error) {
	for _, entry := range f.entries {
		if entry.yearMonth == yearMonth && entry.meta.Checksum == checksum {
			return entry.stored, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeMetadataStorage) ContainsHash(
	_ context.Context,
	_ YearMonth,
	_ string,
) (bool, error) {
	return false, nil
}

func (f *fakeMetadataStorage) GetUnsyncedIssuedInvoices(
	_ context.Context,
	yearMonth YearMonth,
) ([]*StoredInvoice, error) {
	var result []*StoredInvoice
	for _, entry := range f.entries {
		if entry.yearMonth != yearMonth ||
			entry.stored.Invoice.Type != invoice.InvoiceTypeIssued {
			continue
		}
		if entry.stored.Invoice.KSeFRefNo != "" ||
			len(entry.stored.Invoice.UploadErrors) > 0 {
			continue
		}
		result = append(result, entry.stored)
	}
	return result, nil
}

func (f *fakeMetadataStorage) SetUploadResult(
	_ context.Context,
	_ YearMonth,
	checksum string,
	result UploadResult,
) error {
	for _, entry := range f.entries {
		if entry.meta.Checksum == checksum {
			if result.KSeFRefNo != "" {
				entry.stored.Invoice.KSeFRefNo = result.KSeFRefNo
			}
			if len(result.UploadErrors) > 0 {
				entry.stored.Invoice.UploadErrors = result.UploadErrors
			}
			return nil
		}
	}
	return ErrNotFound
}

// fakeUploadSessionStorage is an in-memory UploadSessionStorage, one
// session list per month. InitializeSession creates the entry for the
// session and UpdateSessionStatus enriches the existing one, mirroring
// the filesystem implementation.
type fakeUploadSessionStorage struct {
	sessions map[YearMonth][]*upload_session.UploadSession
}

func (f *fakeUploadSessionStorage) InitializeSession(
	_ context.Context,
	result *sessionTypes.UploadSessionResult,
) error {
	yearMonth := yearMonthOfFake(result.Timestamp)
	sessions := f.sessions[yearMonth]
	for _, uploadSession := range sessions {
		if uploadSession.RefNo == result.SessionID {
			return upload_session.ErrSessionExists
		}
	}
	entry := &upload_session.UploadSession{
		Timestamp: result.Timestamp,
		RefNo:     result.SessionID,
		Invoices:  make([]*upload_session.SessionInvoice, 0, len(result.Invoices)),
	}
	for _, invoiceInfo := range result.Invoices {
		entry.Invoices = append(
			entry.Invoices,
			&upload_session.SessionInvoice{Checksum: invoiceInfo.Checksum},
		)
	}
	sessions = append(sessions, entry)
	return f.Save(context.Background(), yearMonth, sessions)
}

func (f *fakeUploadSessionStorage) UpdateSessionStatus(
	_ context.Context,
	sessionID string,
	statusResponse *status.StatusResponse,
) error {
	for _, yearMonth := range []YearMonth{
		{Year: time.Now().Year(), Month: int(time.Now().Month())},
		{
			Year:  utils.TimeAtPreviousMonth(time.Now()).Year(),
			Month: int(utils.TimeAtPreviousMonth(time.Now()).Month()),
		},
	} {
		sessions := f.sessions[yearMonth]
		for _, uploadSession := range sessions {
			if uploadSession.RefNo == sessionID {
				if !statusResponse.IsProcessed() {
					return nil
				}
				for _, invoiceInfo := range statusResponse.Invoices {
					if err := addInfoAboutInvoiceFakeInvoice(
						uploadSession,
						invoiceInfo,
					); err != nil {
						return err
					}
				}
				if uploadSession.IsPending() {
					uploadSession.Status = statusResponse
				}
				if len(statusResponse.Upo.Pages) > 0 {
					uploadSession.UPO = statusResponse.Upo.Pages
				}
				return f.Save(context.Background(), yearMonth, sessions)
			}
		}
	}
	return upload_session.ErrSessionNotFound
}

func yearMonthOfFake(timestamp time.Time) YearMonth {
	return YearMonth{Year: timestamp.Year(), Month: int(timestamp.Month())}
}

func addInfoAboutInvoiceFakeInvoice(
	us *upload_session.UploadSession,
	uploadStatus status.InvoiceInfo,
) error {
	for _, invoice := range us.Invoices {
		if invoice.Checksum == uploadStatus.Checksum {
			invoice.RefNo = uploadStatus.InvoiceNumber
			invoice.KSeFRefNo = uploadStatus.KSeFRefNo
			if len(uploadStatus.Status.Details) > 0 {
				invoice.Errors = uploadStatus.Status.Details
			}
			return nil
		}
	}
	return upload_session.ErrInvoiceNotFound
}

func (f *fakeUploadSessionStorage) Sessions(
	_ context.Context,
) ([]*upload_session.UploadSession, error) {
	var sessions []*upload_session.UploadSession
	for _, yearMonth := range []YearMonth{
		{Year: time.Now().Year(), Month: int(time.Now().Month())},
		{
			Year:  utils.TimeAtPreviousMonth(time.Now()).Year(),
			Month: int(utils.TimeAtPreviousMonth(time.Now()).Month()),
		},
	} {
		sessions = append(sessions, f.sessions[yearMonth]...)
	}
	return sessions, nil
}

func (f *fakeUploadSessionStorage) Delete(
	_ context.Context,
	sessionID string,
) error {
	for _, yearMonth := range []YearMonth{
		{Year: time.Now().Year(), Month: int(time.Now().Month())},
		{
			Year:  utils.TimeAtPreviousMonth(time.Now()).Year(),
			Month: int(utils.TimeAtPreviousMonth(time.Now()).Month()),
		},
	} {
		sessions := f.sessions[yearMonth]
		for index, uploadSession := range sessions {
			if uploadSession.RefNo == sessionID {
				sessions = append(sessions[:index], sessions[index+1:]...)
				return f.Save(context.Background(), yearMonth, sessions)
			}
		}
	}
	return nil
}

func (f *fakeUploadSessionStorage) FetchPendingInvoices(
	_ context.Context,
) (map[string]bool, error) {
	pending := make(map[string]bool)
	for _, yearMonth := range []YearMonth{
		{Year: time.Now().Year(), Month: int(time.Now().Month())},
		{
			Year:  utils.TimeAtPreviousMonth(time.Now()).Year(),
			Month: int(utils.TimeAtPreviousMonth(time.Now()).Month()),
		},
	} {
		for _, uploadSession := range f.sessions[yearMonth] {
			for _, checksum := range uploadSession.PendingHashes() {
				pending[checksum] = true
			}
		}
	}
	return pending, nil
}

func (f *fakeUploadSessionStorage) Save(
	_ context.Context,
	yearMonth YearMonth,
	sessions []*upload_session.UploadSession,
) error {
	if f.sessions == nil {
		f.sessions = make(map[YearMonth][]*upload_session.UploadSession)
	}
	f.sessions[yearMonth] = sessions
	return nil
}

func (f *fakeUploadSessionStorage) Close(_ context.Context) error { return nil }

func (f *fakeMetadataStorage) GetSyncParams(
	_ context.Context,
	_ YearMonth,
) (*InvoiceSyncParams, error) {
	return &InvoiceSyncParams{}, nil
}

func (f *fakeMetadataStorage) SetSyncParams(
	_ context.Context,
	_ YearMonth,
	_ InvoiceSyncParams,
) error {
	return nil
}

func (f *fakeMetadataStorage) GetLastSyncState(
	_ context.Context,
) (*InvoiceSyncState, error) {
	return nil, nil
}

func (f *fakeMetadataStorage) AddReceivedInvoice(
	_ context.Context,
	_ YearMonth,
	_ ksef.SubjectType,
	_ ksef.InvoiceMetadata,
	_ string,
) (*StoredInvoice, error) {
	return nil, fmt.Errorf("AddReceivedInvoice not implemented in fake")
}

func (f *fakeMetadataStorage) Close(_ context.Context) error { return nil }

// fakeDataStorage records every Store call instead of writing to disk.
type fakeDataStorage struct {
	stored []fakeStoredFile
}

type fakeStoredFile struct {
	storageId StorageId
	content   []byte
}

func (f *fakeDataStorage) Store(
	_ context.Context,
	src io.Reader,
	storageId StorageId,
	_ bool,
) (bool, error) {
	content, err := io.ReadAll(src)
	if err != nil {
		return false, err
	}
	f.stored = append(
		f.stored,
		fakeStoredFile{storageId: storageId, content: content},
	)
	return true, nil
}

func (f *fakeDataStorage) Open(
	_ context.Context,
	_ StorageId,
) (io.ReadCloser, error) {
	return nil, fmt.Errorf("Open not implemented in fake")
}

func (f *fakeDataStorage) LocalPath(_ StorageId) (string, bool) {
	return "", false
}

func (f *fakeDataStorage) Close(_ context.Context) error { return nil }

// testYAMLInvoice describes one invoice in a generated YAML source.
type testYAMLInvoice struct {
	refNo string
	date  string // P_1 / P_6, time.DateOnly
	price string // unit-price-net; empty defaults to "123"
}

// testYAML builds a multi-invoice YAML source with a shared Podmiot1.
func testYAML(invoices []testYAMLInvoice) string {
	var b strings.Builder
	b.WriteString(`common:
  Faktura:
    Podmiot1:
      DaneIdentyfikacyjne:
        NIP: 1112223344
        Nazwa: Wytwórnia programów bezwartościowych
      Adres:
        KodKraju: PL
        AdresL1: ul. Kwietniowa 3/14
        AdresL2: 01-234 Mielno
    Fa:
      Platnosc:
        FormaPlatnosci: 6
        RachunekBankowy:
          - NrRB: 1122334455
            NazwaBanku: mBank
invoices:
`)
	for _, inv := range invoices {
		price := inv.price
		if price == "" {
			price = "123"
		}
		fmt.Fprintf(&b, `  - Faktura:
      Podmiot2:
        DaneIdentyfikacyjne:
          NIP: 2222222222
          Nazwa: Czesław Fikcyjny sp. j.
        Adres:
          KodKraju: PL
          AdresL1: ul. Czereśniowa 3/4
          AdresL2: 00-111 Chmielowo
      Fa:
        KodWaluty: PLN
        P_1: "%s"
        P_1M: Mielno
        P_2: %s
        P_6: "%s"
        RodzajFaktury: VAT
        Adnotacje:
          P_16: 2
          P_17: 2
          P_18: 2
          P_18A: 2
          Zwolnienie.P_19N: 1
          NoweSrodkiTransportu.P_22N: 1
          P_23: 2
          PMarzy.P_PMarzyN: 1
        Platnosc:
          FormaPlatnosci: 6
        FaWiersze:
          - FaWiersz:
              item: Test item
              units: szt
              quantity: 1
              unit-price-net: %s
              vat-rate: 23
`, inv.date, inv.refNo, inv.date, price)
	}
	return b.String()
}

func writeTestSource(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func importConfig(confirm bool) ImportConfig {
	return ImportConfig{
		Confirm: confirm,
		InputProcessor: inputprocessors.InputProcessorConfig{
			Generator: "fa-3_1.0",
		},
	}
}

// newTestInvoiceDB builds an InvoiceDB over the fakes, with the test
// gateway and a fake certsDB (so old invoices can get an offline QR code).
func newTestInvoiceDB(
	t *testing.T,
) (*InvoiceDB, *fakeMetadataStorage, *fakeDataStorage) {
	t.Helper()

	gateway, err := ksef.GatewayConfig(string(ksef.KSeFGatewayTest))
	require.NoError(t, err)

	db, err := NewInvoiceDB(
		&fakeMetadataStorage{},
		&fakeDataStorage{},
		&fakeUploadSessionStorage{},
		WithKSeFGateway(gateway),
		WithCertsDB(newTestCertsDB(t)),
	)
	require.NoError(t, err)
	return db,
		db.metadataStorage.(*fakeMetadataStorage),
		db.dataStorage.(*fakeDataStorage)
}

func TestImportInvoiceFromFile(t *testing.T) {
	today := time.Now().Format(time.DateOnly)
	yesterday := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)

	// Subtests stay serial: ImportInvoiceFromFile goes through the SEI
	// generator registry, whose single shared fa-3_1.0 generator mutates
	// state in LineHandler, so parallel imports race.
	t.Run("new invoice is stored with an invoice QR code", func(t *testing.T) {
		db, meta, data := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/23", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumProcessed)
		require.Equal(t, uint(1), result.NumStored)

		require.Len(t, meta.entries, 1)
		require.Equal(t, "FV 00/11/23", meta.entries[0].meta.RefNo)
		require.Contains(
			t,
			meta.entries[0].meta.QRCodes.Invoice,
			"https://qr-test.ksef.mf.gov.pl/invoice/1112223344/",
		)
		require.Empty(t, meta.entries[0].meta.QRCodes.Offline)

		require.Len(t, data.stored, 1)
		require.Contains(t, string(data.stored[0].content), "<Faktura")
	})

	t.Run("old invoice gets an offline QR code", func(t *testing.T) {
		db, meta, _ := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/24", date: yesterday},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumStored)

		require.Len(t, meta.entries, 1)
		require.Contains(
			t,
			meta.entries[0].meta.QRCodes.Invoice,
			"https://qr-test.ksef.mf.gov.pl/invoice/",
		)
		require.Contains(
			t,
			meta.entries[0].meta.QRCodes.Offline,
			"https://qr-test.ksef.mf.gov.pl/certificate/",
		)
	})

	t.Run("duplicate is processed but not stored again", func(t *testing.T) {
		db, _, data := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/25", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumStored)

		result, err = db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumProcessed)
		require.Equal(t, uint(0), result.NumStored)
		require.Len(t, data.stored, 1)
	})

	t.Run("re-import in a different month stores a new monthly entry", func(t *testing.T) {
		db, meta, data := newTestInvoiceDB(t)

		// seed an existing invoice with the same ref no, issued last month
		previousMonth := utils.TimeAtPreviousMonth(time.Now())
		_, created, err := meta.AddIssuedInvoice(
			context.Background(),
			InvoiceMetadata{
				RefNo:     "FV 00/11/26",
				IssueDate: previousMonth,
				Checksum:  "seeded-checksum",
			},
			nil,
			false,
		)
		require.NoError(t, err)
		require.True(t, created)

		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/26", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumProcessed)
		require.Equal(t, uint(1), result.NumStored)
		require.Len(t, data.stored, 1)
		// the monthly registries are per-month: the re-import lands in
		// the current month alongside the seeded previous-month entry
		require.Len(t, meta.entries, 2)
	})

	t.Run("multi-invoice source aggregates counts", func(t *testing.T) {
		db, _, _ := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/27", date: today},
			{refNo: "FV 00/11/28", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(2), result.NumProcessed)
		require.Equal(t, uint(2), result.NumStored)

		result, err = db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(2), result.NumProcessed)
		require.Equal(t, uint(0), result.NumStored)
	})

	t.Run("dry run parses but stores nothing", func(t *testing.T) {
		db, meta, data := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/29", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(false),
		)
		require.NoError(t, err)
		require.Equal(t, uint(0), result.NumProcessed)
		require.Equal(t, uint(0), result.NumStored)
		require.Empty(t, meta.entries)
		require.Empty(t, data.stored)
	})

	t.Run("unsupported format is rejected", func(t *testing.T) {
		db, _, _ := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.txt", "not an invoice")

		_, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.ErrorContains(t, err, "unsupported invoice format")
	})

	t.Run("confirmed import without a gateway fails fast", func(t *testing.T) {
		db, err := NewInvoiceDB(
			&fakeMetadataStorage{},
			&fakeDataStorage{},
			&fakeUploadSessionStorage{},
		)
		require.NoError(t, err)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/30", date: today},
		}))

		_, err = db.ImportInvoiceFromFile(
			context.Background(),
			path,
			importConfig(true),
		)
		require.ErrorIs(t, err, errKSeFGatewayNotConfigured)
	})

	autoCorrectionConfig := func(confirm bool, enabled bool) ImportConfig {
		cfg := importConfig(confirm)
		cfg.AutoCorrection = AutoCorrectionConfig{
			Enabled: enabled,
			Scheme:  "KOR/{count}/{year}",
		}
		return cfg
	}

	t.Run("re-import of an unsubmitted invoice replaces it", func(t *testing.T) {
		db, meta, _ := newTestInvoiceDB(t)
		path := writeTestSource(t, "invoices.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/33", date: today},
		}))

		result, err := db.ImportInvoiceFromFile(
			context.Background(),
			path,
			autoCorrectionConfig(true, true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumStored)

		changedPath := writeTestSource(t, "invoices-changed.yaml", testYAML([]testYAMLInvoice{
			{refNo: "FV 00/11/33", date: today, price: "124"},
		}))
		result, err = db.ImportInvoiceFromFile(
			context.Background(),
			changedPath,
			autoCorrectionConfig(true, true),
		)
		require.NoError(t, err)
		require.Equal(t, uint(1), result.NumStored)
		// replaced in place, not appended
		require.Len(t, meta.entries, 1)
	})
}

// newTestCertsDB builds a certsDB that signs with a freshly generated
// ECDSA P-256 key and serves one offline certificate for the test issuer
// NIP (1112223344), so GenerateOfflineQRCode can sign.
func newTestCertsDB(t *testing.T) *certsdb.CertsDB {
	t.Helper()

	certificate := certsdb.Certificate{
		CertificateHash: certsdb.CertificateHash{
			Gateway:   ksef.KSeFGatewayDemo,
			Usage:     []certsdb.CertificateUsage{certsdb.CertificateUsageOffline},
			ValidFrom: time.Now().Add(-time.Hour),
			ValidTo:   time.Now().Add(time.Hour),
		},
		UID:          "fake-cert-uid",
		SerialNumber: "ABC123",
		NIP:          []string{"1112223344"},
	}

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	privateKeyPEM := pem.EncodeToMemory(
		&pem.Block{Type: "PRIVATE KEY", Bytes: der},
	)

	certsDB, err := certsdb.Init(
		"demo",
		&fakeCertsMetadataStorage{certificates: []certsdb.Certificate{certificate}},
		&fakeCertsDataStorage{privateKeyPEM: privateKeyPEM},
	)
	require.NoError(t, err)
	return certsDB
}

type fakeCertsMetadataStorage struct {
	certsdb.CertificateMetadataStorage
	certificates []certsdb.Certificate
}

func (f *fakeCertsMetadataStorage) Certificates(
	_ context.Context,
) ([]certsdb.Certificate, error) {
	return f.certificates, nil
}

func (f *fakeCertsMetadataStorage) Close(_ context.Context) error { return nil }

type fakeCertsDataStorage struct {
	certsdb.CertificateDataStorage
	privateKeyPEM []byte
}

func (f *fakeCertsDataStorage) GetPrivateKeyBytes(
	_ context.Context,
	_ string,
) ([]byte, error) {
	return f.privateKeyPEM, nil
}

func (f *fakeCertsDataStorage) Close(_ context.Context) error { return nil }
