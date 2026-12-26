// Package qrcode generates the verification QR codes for invoices — the
// invoice QR code and the offline certificate QR code. It is a pure
// generator: it never reads or writes anything itself, it only receives
// everything it needs as arguments and returns the URL it builds.
package qrcode

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice/checksum"
)

const (
	contextIdentifierNIP        = "Nip"
	contextIdentifierInternalID = "InternalId"
)

// GenerateInvoiceQRCode generates the URL that verifies the given invoice.
//
// https://github.com/CIRFMF/ksef-docs/blob/main/kody-qr.md#1-kodi--weryfikacja-i-pobieranie-faktury
func GenerateInvoiceQRCode(
	qrcodeURL string,
	issuerNIP string,
	issued time.Time,
	checksumValue checksum.Sha256,
) string {
	qrcode, _ := url.JoinPath(
		qrcodeURL,
		"invoice",
		issuerNIP,
		issued.Format("02-01-2006"),
		checksumValue.ToBase64URL(),
	)
	return qrcode
}

// GenerateOfflineQRCode generates the URL that verifies the invoice's
// offline certificate. The certificate is looked up inside this function
// (via the certsDB) - it is an intermediate value, never a parameter: the
// certificate is used three ways through that one lookup:
//   - the certificate context identifier (Nip vs InternalId) for the URL
//   - the serial number (a URL path segment)
//   - the UID (signing the content below)
//
// https://github.com/CIRFMF/ksef-docs/blob/main/kody-qr.md#2-kodii--weryfikacja-certyfikatu
func GenerateOfflineQRCode(
	ctx context.Context,
	certsDB *certsdb.CertsDB,
	qrcodeURL string,
	issuerNIP string,
	checksumValue checksum.Sha256,
) (string, error) {
	certificate, err := certsDB.GetCertificateByUsageAndNIP(
		ctx,
		certsdb.CertificateUsageOffline,
		issuerNIP,
	)
	if err != nil {
		return "", err
	}

	contextIdentifier := contextIdentifierNIP
	contextIdentifierValue := issuerNIP
	if internalID := certificate.GetInternalIDForNIP(issuerNIP); internalID != nil {
		contextIdentifier = contextIdentifierInternalID
		contextIdentifierValue = *internalID
	}

	// note: here we do *not* use the leading https://
	signingContent, err := url.JoinPath(
		strings.TrimPrefix(qrcodeURL, "https://"),
		"certificate",
		contextIdentifier,
		contextIdentifierValue,
		issuerNIP,
		certificate.SerialNumber,
		checksumValue.ToBase64RawURL(),
	)
	if err != nil {
		return "", err
	}

	// now that we have signing content we can sign it with the certificate
	signature, err := certsDB.SignContent(
		ctx,
		certificate.UID,
		[]byte(signingContent),
	)
	if err != nil {
		return "", err
	}

	return "https://" + signingContent + "/" + base64.RawURLEncoding.EncodeToString(signature), nil
}
