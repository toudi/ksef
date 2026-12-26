package invoicedb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"ksef/core/invoicedb/invoice"
	"ksef/internal/importer"
	"ksef/internal/parser/sei"
)

// ImportInvoiceFromFile parses the invoice from the file specified by `filePath` and
// then imports it to the metadata and storage
func (i *InvoiceDB) ImportInvoiceFromFile(
	ctx context.Context,
	filePath string,
	config ImportConfig,
) (*StoredInvoice, bool, error) {
	format := InvoiceFormat(strings.ToLower(filepath.Ext(filePath)))

	switch format {
	case InvoiceFormatXML:
		return i.importXMLInvoiceFromFile(ctx, filePath)
	case InvoiceFormatYAML, InvoiceFormatXLSX, InvoiceFormatCSV:
		// we need to initialize the converter
		return i.importParsedInvoiceFromFile(ctx, filePath, config)
	default:
		return nil, false, fmt.Errorf("unsupported invoice format: %q", format)
	}

	// TODO: load the file, parse it according to `format` and import it
	return nil, false, nil
}

// importXMLInvoice is the simplest case of them all - the caller has prepared invoice document in
// the format that ministry is expecting and the only thing we've got to do is to pass it to the
// metadata and store it on disk
func (i *InvoiceDB) importXMLInvoiceFromFile(ctx context.Context, srcFile string) (*StoredInvoice, bool, error) {
	xmlInvoice, err := sei.ParseInvoice(srcFile)
	if err != nil {
		return nil, false, err
	}
	storedInvoice, err := i.GetInvoiceByChecksum(ctx, xmlInvoice.Checksum.ToHex())
	if storedInvoice != nil && err == nil {
		return storedInvoice, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}

	// we've got the invoice metadata therfore we can pass it to generic import function
	// which will decide if offline flag needs to be used and so on.
	storedInvoice, _, err = i.metadataStorage.AddIssuedInvoice(
		ctx,
		InvoiceMetadata{
			RefNo:     xmlInvoice.Metadata.InvoiceNumber,
			IssueDate: xmlInvoice.Metadata.IssuedTime,
		},
	)
	if err != nil {
		return nil, false, err
	}

	// now let's check if we're using filesystem-based implementation of the storage, because if so,
	// we can use the copy file helper function
	_, err = i.dataStorage.Store(
		ctx,
		bytes.NewReader(xmlInvoice.Content),
		storedInvoice.StorageId(invoice.InvoiceFileXML),
		false,
	)
	return storedInvoice, true, err
}

func (i *InvoiceDB) importParsedInvoiceFromFile(
	ctx context.Context,
	filePath string,
	config ImportConfig,
) (*StoredInvoice, bool, error) {
	_importer := &importer.InvoiceImporter{}
	return nil, false, nil
}
