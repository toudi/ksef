package interactive

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"ksef/core/certsdb"
	"ksef/core/ksef"
	"ksef/internal/client/v2/session/status"
	"ksef/internal/client/v2/session/types"
	"ksef/internal/encryption"
	"ksef/internal/logging"

	HTTP "ksef/internal/http"
)

const (
	endpointInitializeSession    = "/v2/sessions/online"
	endpointSessionUploadInvoice = "/v2/sessions/online/%s/invoices"
)

type uploadSessionRequest struct {
	FormCode   ksef.InvoiceFormCode         `json:"formCode"`
	Encryption encryption.CipherHTTPRequest `json:"encryption"`
}
type uploadSessionResponse struct {
	ReferenceNumber string `json:"referenceNumber"`
}

type uploadSession struct {
	refNo         string
	uploadUrl     string
	cipher        *encryption.Cipher
	seiRefNumbers map[string]string // mapping between local filename and KSeF reference numbers
}

func (s *Session) initialize(ctx context.Context, invoiceFormCode ksef.InvoiceFormCode) (*uploadSession, error) {
	// prepare encryption data
	var err error

	cipher, err := encryption.CipherInit(32)
	if err != nil {
		return nil, err
	}

	var req uploadSessionRequest = uploadSessionRequest{
		FormCode: invoiceFormCode,
	}
	certificate, err := s.certsDB.GetCertificateByUsage(
		ctx, certsdb.CertificateUsageSymmetricKeyEncryption,
	)
	if err != nil {
		return nil, err
	}
	certificateFileBytes, err := s.certsDB.GetCertificateBytes(ctx, certificate.UID)
	if err != nil {
		return nil, err
	}
	req.Encryption, err = cipher.PrepareHTTPRequestPayload(certificateFileBytes)
	if err != nil {
		return nil, err
	}
	var resp uploadSessionResponse

	_, err = s.httpClient.Request(
		ctx,
		HTTP.RequestConfig{
			Body:            req,
			ContentType:     HTTP.JSON,
			Dest:            &resp,
			DestContentType: HTTP.JSON,
			ExpectedStatus:  http.StatusCreated,
			Method:          http.MethodPost,
		},
		endpointInitializeSession,
	)
	if err != nil {
		return nil, err
	}

	return &uploadSession{
		refNo:         resp.ReferenceNumber,
		cipher:        cipher,
		uploadUrl:     fmt.Sprintf(endpointSessionUploadInvoice, resp.ReferenceNumber),
		seiRefNumbers: make(map[string]string),
	}, nil
}

func (s *Session) uploadInvoicesForForm(
	ctx context.Context,
	invoiceFormCode ksef.InvoiceFormCode,
	files []types.Invoice,
) (*types.UploadSessionResult, error) {
	us, err := s.initialize(ctx, invoiceFormCode)
	if err != nil {
		return nil, err
	}

	var uploadedInvoices []status.InvoiceInfo

	for i, file := range files {
		if err = s.uploadFile(ctx, us, file); err != nil {
			logging.InteractiveLogger.Error("error uploading invoice", "counter", i, "error", err)
		}
		uploadedInvoices = append(uploadedInvoices, status.InvoiceInfo{
			Checksum: file.Checksum,
		})
	}
	if err = s.closeUploadSession(ctx, us); err != nil {
		return nil, err
	}

	return &types.UploadSessionResult{
		Timestamp: time.Now(),
		SessionID: us.refNo,
		Invoices:  uploadedInvoices,
	}, nil
}
