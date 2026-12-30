package invoicedb

import (
	"bytes"
	"context"
	"errors"
	"time"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice/checksum"
	"ksef/core/invoicedb/invoice/qrcode"
	invoice "ksef/internal/invoice"
	seiconverter "ksef/internal/sei"
)

var (
	errUnableToRenderXML      = errors.New("unable to render XML to temporary buffer")
	ErrAutoCorrectDisabled    = errors.New("auto-correct is disabled")
	errAutoCorrectUnsupported = errors.New("metadata storage does not support automatic corrections")
)

// importInvoiceReadyFunc returns the ready handler used when the import is
// confirmed: each parsed invoice is deduplicated, rendered, checksummed and
// stored, and the outcome is accumulated in result. Every invocation of the
// handler counts as processed; only a successful AddIssuedInvoice + Store
// counts as stored.
//
// When the invoice's ref no is already known and already submitted to
// KSeF, the re-import is handed to the metadata storage's correction
// handler, which decides whether the invoice is unchanged (a no-op) or
// whether a correction invoice should be generated. A generated
// correction is stored through the same importRenderedInvoice path as
// any other invoice, so from the caller's perspective a correction is
// just a new issued invoice.
func (i *InvoiceDB) importInvoiceReadyFunc(
	ctx context.Context,
	result *ImportResult,
	config ImportConfig,
) func(*seiconverter.ParsedInvoice) error {
	return func(p *seiconverter.ParsedInvoice) error {
		result.NumProcessed++

		var existing *StoredInvoice
		if found, err := i.GetInvoiceByRefNo(ctx, p.Invoice.Number); err == nil && found != nil {
			existing = found
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}

		// we're entering quirks mode
		// long story short - dealing with automatic correction issuing should never
		// be part of the import process. However sometimes the software producing
		// invoices does not have a proper builtin support for correction invoices.
		// Therefore it only issues the last known state of the invoice and the import
		// code will detect whether a correction needs to be issued in-place.
		// This is guarded by config AND is only implemented by the FS implementation
		// of the metadata storage. therefore it's safe by default.
		if existing != nil && existing.Invoice.KSeFRefNo != "" {
			handler, ok := i.metadataStorage.(CorrectionHandler)
			if !ok {
				return errAutoCorrectUnsupported
			}
			correctionInvoice, content, err := handler.GenerateCorrectionInvoice(
				ctx, p, existing, config.AutoCorrection,
			)
			if err != nil {
				return err
			}
			if correctionInvoice == nil {
				// unchanged - the invoice is already in the base
				return nil
			}
			return i.storeRenderedInvoice(
				ctx, result, correctionInvoice, content,
				existing.Invoice.RefNo, config,
			)
		}

		var content bytes.Buffer
		if err := p.ToXML(time.Time{}, &content); err != nil {
			return errors.Join(errUnableToRenderXML, err)
		}

		return i.storeRenderedInvoice(
			ctx, result, p.Invoice, content.Bytes(), "", config,
		)
	}
}

// storeRenderedInvoice builds the meta for a rendered invoice and
// stores it through importRenderedInvoice. When correctionOf is
// non-empty, the invoice is recorded as a generated correction of
// that original invoice.
func (i *InvoiceDB) storeRenderedInvoice(
	ctx context.Context,
	result *ImportResult,
	inv *invoice.Invoice,
	content []byte,
	correctionOf string,
	config ImportConfig,
) error {
	meta, err := i.buildInvoiceMetadata(
		ctx,
		inv,
		checksum.Sum256(content),
		config.Offline || inv.ShouldUseOfflineMode(),
	)
	if err != nil {
		return err
	}
	if correctionOf != "" {
		meta.CorrectionOf = correctionOf
	}

	// record the serialized invoice in the annual registry so that
	// automatic corrections can be generated against it later
	var invoiceData *invoice.Invoice
	if config.AutoCorrection.Enabled {
		invoiceData = inv
	}
	return i.importRenderedInvoice(
		ctx,
		result,
		meta,
		content,
		invoiceData,
		config.AutoCorrection.Enabled,
	)
}

// buildInvoiceMetadata builds the stored record for a rendered invoice:
// its checksum, QR codes (invoice and, in offline mode, offline), and the
// generation time the document was rendered with.
func (i *InvoiceDB) buildInvoiceMetadata(
	ctx context.Context,
	invoice *invoice.Invoice,
	checksumValue checksum.Sha256,
	offline bool,
) (InvoiceMetadata, error) {
	meta := InvoiceMetadata{
		RefNo:          invoice.Number,
		IssueDate:      invoice.Issued,
		Checksum:       checksumValue.ToHex(),
		GenerationTime: invoice.GenerationTime,
		Offline:        offline,
	}
	// Attach the invoice verification QR code from the gateway base
	// URL. The gateway config is guaranteed by importInvoicesFromFile
	// before the converter runs.
	meta.QRCodes.Invoice = qrcode.GenerateInvoiceQRCode(
		i.ksefGateway.QRCodeBaseURL,
		invoice.Issuer.NIP,
		invoice.Issued,
		checksumValue,
	)
	if offline {
		if i.certsDB == nil {
			return meta, errCertsDBNotConfigured
		}
		offlineQRCode, err := qrcode.GenerateOfflineQRCode(
			ctx,
			i.certsDB,
			i.ksefGateway.QRCodeBaseURL,
			invoice.Issuer.NIP,
			checksumValue,
		)
		if err != nil {
			if errors.Is(err, certsdb.ErrCertificateNotFound) || errors.Is(err, certsdb.ErrAmbiguousCertificate) {
				return meta, errors.Join(errUnableToGetOfflineCertificate, err)
			}
			return meta, errors.Join(errUnableToGenerateOfflineQRCode, err)
		}
		meta.QRCodes.Offline = offlineQRCode
	}
	return meta, nil
}
