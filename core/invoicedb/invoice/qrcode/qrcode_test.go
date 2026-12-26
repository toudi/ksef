package qrcode_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice/checksum"
	"ksef/core/invoicedb/invoice/qrcode"
	"ksef/core/ksef"
)

var (
	testChecksumHex    = "28986796a80d864a0dd2c604779ab4eb8be5ad15bd020a2c342566741512c177"
	testChecksumURL    = "KJhnlqgNhkoN0sYEd5q064vlrRW9AgosNCVmdBUSwXc="
	testChecksumRawURL = "KJhnlqgNhkoN0sYEd5q064vlrRW9AgosNCVmdBUSwXc"
	testQRCodeBaseURL  = "https://qr.ksef.mf.gov.pl"
	testIssuerNIP      = "1234567890"
)

func mustChecksum(t *testing.T, hexString string) checksum.Sha256 {
	t.Helper()
	value, err := checksum.FromHexString(hexString)
	require.NoError(t, err)
	return value
}

func TestGenerateInvoiceQRCode(t *testing.T) {
	t.Parallel()

	t.Run("builds the URL per the legacy formula", func(t *testing.T) {
		t.Parallel()

		issued := time.Date(2026, time.April, 15, 10, 30, 0, 0, time.UTC)

		// <base>/invoice/<nip>/<day-month-year>/<base64URL(checksum)>
		// (checksum URL-encoded WITH padding, issued formatted as 02-01-2006)
		got := qrcode.GenerateInvoiceQRCode(testQRCodeBaseURL, testIssuerNIP, issued, mustChecksum(t, testChecksumHex))
		require.Equal(
			t,
			"https://qr.ksef.mf.gov.pl/invoice/1234567890/15-04-2026/"+testChecksumURL,
			got,
		)
	})

	t.Run("date format is day-month-year", func(t *testing.T) {
		t.Parallel()

		issued := time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)
		got := qrcode.GenerateInvoiceQRCode(testQRCodeBaseURL, testIssuerNIP, issued, mustChecksum(t, testChecksumHex))
		require.Contains(t, got, "/invoice/1234567890/05-01-2026/")
	})
}

func TestGenerateOfflineQRCode(t *testing.T) {
	t.Parallel()

	t.Run("Nip context identifier when there is no internal ID", func(t *testing.T) {
		t.Parallel()

		certificate := newTestCertificate(t)
		certsDB := newTestCertsDB(t, "demo", certificate)

		got, err := qrcode.GenerateOfflineQRCode(context.Background(), certsDB, testQRCodeBaseURL, testIssuerNIP, mustChecksum(t, testChecksumHex))
		require.NoError(t, err)

		parsed, err := url.Parse(got)
		require.NoError(t, err)
		require.Equal(t, "https", parsed.Scheme)
		require.Equal(t, "qr.ksef.mf.gov.pl", parsed.Host)

		// <base>/certificate/Nip/<nip>/<nip>/<serial>/<base64RawURL(checksum)>/<base64RawURL(signature)>
		segments := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
		require.Equal(t, "certificate", segments[0])
		require.Equal(t, "Nip", segments[1])
		require.Equal(t, testIssuerNIP, segments[2])
		require.Equal(t, testIssuerNIP, segments[3])
		require.Equal(t, certificate.SerialNumber, segments[4])
		require.Equal(t, testChecksumRawURL, segments[5])

		// the signature is the last path segment and decodes to a 64-byte digest
		signature, err := base64.RawURLEncoding.DecodeString(segments[6])
		require.NoError(t, err)
		require.Len(t, signature, 64)
	})

	t.Run("InternalId context identifier when an internal ID matches the NIP", func(t *testing.T) {
		t.Parallel()

		certificate := newTestCertificate(t)
		certificate.InternalIDs = []string{"1234567890/internal-1"}

		certsDB := newTestCertsDB(t, "demo", certificate)

		got, err := qrcode.GenerateOfflineQRCode(context.Background(), certsDB, testQRCodeBaseURL, testIssuerNIP, mustChecksum(t, testChecksumHex))
		require.NoError(t, err)

		// the internal ID legitimately contains a slash, so it lands in two path segments
		parsed, err := url.Parse(got)
		require.NoError(t, err)
		segments := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
		require.Equal(t, "certificate", segments[0])
		require.Equal(t, "InternalId", segments[1])
		require.Equal(t, "1234567890", segments[2])
		require.Equal(t, "internal-1", segments[3])
		require.Equal(t, testIssuerNIP, segments[4])
		require.Equal(t, certificate.SerialNumber, segments[5])
		require.Equal(t, testChecksumRawURL, segments[6])

		// the signature is the last path segment and decodes to a 64-byte digest
		signature, err := base64.RawURLEncoding.DecodeString(segments[7])
		require.NoError(t, err)
		require.Len(t, signature, 64)
	})

	t.Run("error when the certificate lookup fails", func(t *testing.T) {
		t.Parallel()

		// a certsDB with an empty certificate list: lookup must fail
		certsDB := newTestCertsDB(t, "demo")

		_, err := qrcode.GenerateOfflineQRCode(context.Background(), certsDB, testQRCodeBaseURL, testIssuerNIP, mustChecksum(t, testChecksumHex))
		require.ErrorIs(t, err, certsdb.ErrCertificateNotFound)
	})
}

// newTestCertificate builds a certificate that passes the certsDB filter:
// a valid (within validity range) offline certificate for the test NIP.
func newTestCertificate(t *testing.T) certsdb.Certificate {
	t.Helper()
	return certsdb.Certificate{
		CertificateHash: certsdb.CertificateHash{
			Gateway:   ksef.KSeFGatewayDemo,
			Usage:     []certsdb.CertificateUsage{certsdb.CertificateUsageOffline},
			ValidFrom: time.Now().Add(-time.Hour),
			ValidTo:   time.Now().Add(time.Hour),
		},
		UID:          "fake-cert-uid",
		SerialNumber: "ABC123",
		NIP:          []string{testIssuerNIP},
	}
}

// fakeMetadataStorage implements only the methods the generator actually uses;
// the rest of the interface stays embedded so the compiler catches drift.
type fakeMetadataStorage struct {
	certsdb.CertificateMetadataStorage
	certificates []certsdb.Certificate
}

func (f *fakeMetadataStorage) Certificates(ctx context.Context) ([]certsdb.Certificate, error) {
	return f.certificates, nil
}

func (f *fakeMetadataStorage) Close(ctx context.Context) error { return nil }

// fakeDataStorage serves the private key bytes for signing.
type fakeDataStorage struct {
	certsdb.CertificateDataStorage
	privateKeyPEM []byte
}

func (f *fakeDataStorage) GetPrivateKeyBytes(ctx context.Context, keyId string) ([]byte, error) {
	return f.privateKeyPEM, nil
}

func (f *fakeDataStorage) Close(ctx context.Context) error { return nil }

// newTestCertsDB builds a certsDB that signs with a freshly generated
// ECDSA P-256 key and serves the given certificates.
func newTestCertsDB(t *testing.T, environment string, certificates ...certsdb.Certificate) *certsdb.CertsDB {
	t.Helper()

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	metadataStorage := &fakeMetadataStorage{certificates: certificates}
	dataStorage := &fakeDataStorage{privateKeyPEM: privateKeyPEM}

	certsDB, err := certsdb.Init(environment, metadataStorage, dataStorage)
	require.NoError(t, err)
	return certsDB
}
