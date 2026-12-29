package invoicedb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice"
	"ksef/core/invoicedb/invoice/checksum"
	"ksef/core/invoicedb/invoice/qrcode"
	"ksef/internal/logging"
	"ksef/internal/parser/sei"
	seiconverter "ksef/internal/sei"
)

// ImportResult summarizes a single import call. A source file yields N
// invoices (one for XML sources, N for CSV / XLSX / YAML / JSON sources),
// so the result reports counts rather than a single stored invoice:
// NumProcessed counts every invoice yielded by the source, NumStored counts
// the invoices that were newly stored (duplicates and dry runs count as
// processed but not stored).
type ImportResult struct {
	NumProcessed uint
	NumStored    uint
}

// ImportInvoiceFromFile parses the invoice from the file specified by `filePath` and
// then imports it to the metadata and storage
func (i *InvoiceDB) ImportInvoiceFromFile(
	ctx context.Context,
	filePath string,
	config ImportConfig,
) (*ImportResult, error) {
	format := InvoiceFormat(strings.ToLower(filepath.Ext(filePath)))

	switch format {
	case InvoiceFormatXML:
		// XML format always covers a single Invoice
		return i.importXMLInvoiceFromFile(ctx, filePath)
	case InvoiceFormatYAML, InvoiceFormatXLSX, InvoiceFormatCSV, InvoiceFormatJSON:
		// we need to initialize the converter because these formats
		// can potentially yield multiple invoices from a single source file.
		return i.importInvoicesFromFile(ctx, filePath, config)
	default:
		return nil, fmt.Errorf("unsupported invoice format: %q", format)
	}
}

// importXMLInvoice is the simplest case of them all - the caller has prepared invoice document in
// the format that ministry is expecting and the only thing we've got to do is to pass it to the
// metadata and store it on disk
func (i *InvoiceDB) importXMLInvoiceFromFile(ctx context.Context, srcFile string) (*ImportResult, error) {
	result := &ImportResult{}

	xmlInvoice, err := sei.ParseInvoiceFile(srcFile)
	if err != nil {
		return nil, err
	}
	result.NumProcessed++

	if err := i.importRenderedInvoice(ctx, result, InvoiceMetadata{
		RefNo:     xmlInvoice.Metadata.InvoiceNumber,
		IssueDate: xmlInvoice.Metadata.IssuedTime,
		Checksum:  xmlInvoice.Checksum.ToHex(),
	}, xmlInvoice.Content); err != nil {
		return nil, err
	}
	return result, nil
}

// dummyImportInvoiceReadyFunc is the dry-run ready handler: the source is
// parsed, but nothing is rendered, stored or committed.
func dummyImportInvoiceReadyFunc(*seiconverter.ParsedInvoice) error {
	return nil
}

var (
	// errKSeFGatewayNotConfigured is returned by a confirmed parsed-source
	// import when the InvoiceDB was not initialized with a KSeF gateway config:
	// the QR code base URL is required to attach QR code data to stored invoices.
	errKSeFGatewayNotConfigured      = errors.New("ksef gateway not configured: QR code base URL is required for import")
	errCertsDBNotConfigured          = errors.New("certsDB not configured: offline QR code generation requires a certificate database")
	errUnableToGetOfflineCertificate = errors.New("unable to get offline certificate")
	errUnableToGenerateOfflineQRCode = errors.New("unable to generate offline QR code")
)

func (i *InvoiceDB) importInvoicesFromFile(
	ctx context.Context,
	filePath string,
	config ImportConfig,
) (*ImportResult, error) {
	result := &ImportResult{}

	var handler func(*seiconverter.ParsedInvoice) error
	if config.Confirm {
		// a confirmed import attaches QR code data, so the gateway config
		// (with its QR code base URL) must be present up front.
		if i.ksefGateway == nil || i.ksefGateway.QRCodeBaseURL == "" {
			return nil, errKSeFGatewayNotConfigured
		}
		handler = i.importInvoiceReadyFunc(ctx, result, config.Offline)
	} else {
		logging.SeiLogger.Info("nie wybrano flagi --confirm - żadne dane nie zostaną zapisane na dysku")
		handler = dummyImportInvoiceReadyFunc
	}

	converter, err := seiconverter.SEI_Init(
		config.InputProcessorConfig,
		seiconverter.WithInvoiceReadyFunc(handler),
	)
	if err != nil {
		return nil, err
	}

	if err := converter.ProcessSourceFile(filePath); err != nil {
		return nil, err
	}

	return result, nil
}

// importInvoiceReadyFunc returns the ready handler used when the import is
// confirmed: each parsed invoice is deduplicated, rendered, checksummed and
// stored, and the outcome is accumulated in result. Every invocation of the
// handler counts as processed; only a successful AddIssuedInvoice + Store
// counts as stored.
func (i *InvoiceDB) importInvoiceReadyFunc(
	ctx context.Context,
	result *ImportResult,
	forceOfflineMode bool,
) func(*seiconverter.ParsedInvoice) error {
	return func(p *seiconverter.ParsedInvoice) error {
		result.NumProcessed++

		// dedupe by reference number first: if the invoice is already
		// in the metadata storage, skip it without re-rendering. The
		// checksum of a freshly rendered invoice depends on the
		// generation timestamp, so it cannot be trusted for this check.
		if existing, err := i.GetInvoiceByRefNo(
			ctx,
			p.Invoice.Number,
		); err == nil && existing != nil {
			return nil
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}

		var content bytes.Buffer
		if err := p.ToXML(time.Time{}, &content); err != nil {
			return err
		}

		checksumValue := checksum.Sum256(content.Bytes())
		meta := InvoiceMetadata{
			RefNo:     p.Invoice.Number,
			IssueDate: p.Invoice.Issued,
			Checksum:  checksumValue.ToHex(),
		}
		// Attach the invoice verification QR code from the gateway base
		// URL. The gateway config is guaranteed by importInvoicesFromFile
		// before the converter runs.
		meta.QRCodes.Invoice = qrcode.GenerateInvoiceQRCode(
			i.ksefGateway.QRCodeBaseURL,
			p.Invoice.Issuer.NIP,
			p.Invoice.Issued,
			checksumValue,
		)

		// An invoice is marked offline either when the --offline flag is given, or
		// when the invoice itself qualifies (source flag, or issued
		// before the start of the current day). Offline invoices also
		// get an offline QR code, signed with the offline certificate.
		offlineMode := forceOfflineMode || p.Invoice.ShouldUseOfflineMode()
		if offlineMode {
			if i.certsDB == nil {
				return errCertsDBNotConfigured
			}
			offlineQRCode, err := qrcode.GenerateOfflineQRCode(
				ctx,
				i.certsDB,
				i.ksefGateway.QRCodeBaseURL,
				p.Invoice.Issuer.NIP,
				checksumValue,
			)
			if err != nil {
				if errors.Is(err, certsdb.ErrCertificateNotFound) || errors.Is(err, certsdb.ErrAmbiguousCertificate) {
					return errors.Join(errUnableToGetOfflineCertificate, err)
				}
				return errors.Join(errUnableToGenerateOfflineQRCode, err)
			}
			meta.QRCodes.Offline = offlineQRCode
		}

		return i.importRenderedInvoice(ctx, result, meta, content.Bytes())
	}
}

// importRenderedInvoice stores a rendered invoice (already parsed, or
// converted to XML by the SEI stack) in the metadata and data storage.
// The caller counts the invoice as processed before calling; this function
// counts it as stored only when the metadata storage actually creates a
// new entry (created == false means identical content is already stored,
// and its XML file is already on disk).
func (i *InvoiceDB) importRenderedInvoice(
	ctx context.Context,
	result *ImportResult,
	meta InvoiceMetadata,
	content []byte,
) error {
	stored, created, err := i.metadataStorage.AddIssuedInvoice(ctx, meta)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}

	if _, err := i.dataStorage.Store(
		ctx,
		bytes.NewReader(content),
		stored.StorageId(invoice.InvoiceFileXML),
		false,
	); err != nil {
		return err
	}
	result.NumStored++
	return nil
}
