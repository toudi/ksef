package invoicedb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"ksef/core/invoicedb/invoice"
	internalinvoice "ksef/internal/invoice"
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
	}, xmlInvoice.Content, nil, false); err != nil {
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
		handler = i.importInvoiceReadyFunc(ctx, result, config)
	} else {
		logging.SeiLogger.Info("nie wybrano flagi --confirm - żadne dane nie zostaną zapisane na dysku")
		handler = dummyImportInvoiceReadyFunc
	}

	converter, err := seiconverter.SEI_Init(
		config.InputProcessor,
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

// importRenderedInvoice stores a rendered invoice (already parsed, or
// converted to XML by the SEI stack) in the metadata and data storage.
// The caller counts the invoice as processed before calling; this function
// counts it as stored only when the metadata storage actually creates a
// new entry (created == false means identical content is already stored,
// and its XML file is already on disk). When autoCorrectionEnabled is
// true, invoiceData's contents are recorded in the annual registry so
// that automatic corrections can be generated against it later.
func (i *InvoiceDB) importRenderedInvoice(
	ctx context.Context,
	result *ImportResult,
	meta InvoiceMetadata,
	content []byte,
	invoiceData *internalinvoice.Invoice,
	autoCorrectionEnabled bool,
) error {
	stored, created, err := i.metadataStorage.AddIssuedInvoice(ctx, meta, invoiceData, autoCorrectionEnabled)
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
		true,
	); err != nil {
		return err
	}
	result.NumStored++
	return nil
}
