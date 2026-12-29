package sei

import (
	"encoding/xml"
	"errors"
	"os"
	"time"

	"ksef/core/invoicedb/invoice/checksum"
	"ksef/core/ksef"
	"ksef/internal/invoicesdb/shared"
	"ksef/internal/utils"
)

var (
	errUnableToReadFile           = errors.New("unable to read invoice file")
	errUnableToParseXML           = errors.New("unable to parse XML")
	errUnableToParseGeneratedTime = errors.New("unable to parse generated time")
	errUnableToParseIssuedTime    = errors.New("unable to parse issue time")
)

type Item struct {
	OrdNo   string `xml:"NrWierszaFa"`
	Name    string `xml:"P_7"`
	Index   string `xml:"Indeks"`
	GTIN    string `xml:"GTIN"`
	PKWiU   string `xml:"PKWiU"`
	CN      string `xml:"CN"`
	PKOB    string `xml:"PKOB"`
	VATRate string `xml:"P_12"`
}

func (i *Item) Hash() shared.ItemHash {
	return shared.ItemHash{
		Name:  i.Name,
		Index: i.Index,
		GTIN:  i.GTIN,
		PKWiU: i.PKWiU,
	}
}

type XMLInvoice struct {
	XMLName             xml.Name             `xml:"Faktura"`
	HeaderFormCode      ksef.InvoiceFormCode `xml:"Naglowek>KodFormularza"`
	GeneratedTimeRaw    string               `xml:"Naglowek>DataWytworzeniaFa"`
	GeneratedTime       time.Time
	Issuer              string `xml:"Podmiot1>DaneIdentyfikacyjne>NIP"`
	IssuerName          string `xml:"Podmiot1>DaneIdentyfikacyjne>Nazwa"`
	RecipientName       string `xml:"Podmiot2>DaneIdentyfikacyjne>Nazwa"`
	Recipient           string `xml:"Podmiot2>DaneIdentyfikacyjne>NIP"`
	RecipientVatIdEU    string `xml:"Podmiot2>DaneIdentyfikacyjne>NrVatUE"`
	RecipientVatIdNonEU string `xml:"Podmiot2>DaneIdentyfikacyjne>NrID"`
	Issued              string `xml:"Fa>P_1"`
	IssuedTime          time.Time
	InvoiceNumber       string `xml:"Fa>P_2"`
	Items               []Item `xml:"Fa>FaWiersz"`
}

type Invoice struct {
	Metadata XMLInvoice
	Checksum checksum.Sha256
	Content  []byte
}

func (xi *XMLInvoice) Participants() map[string]any {
	sellerMap := map[string]string{
		"nip": xi.Issuer,
	}
	buyerMap := map[string]any{}
	if xi.Recipient != "" {
		buyerMap["nip"] = xi.Recipient
	} else if xi.RecipientVatIdEU != "" {
		buyerMap["nr_vat_ue"] = xi.RecipientVatIdEU
	} else if xi.RecipientVatIdNonEU != "" {
		buyerMap["nr_id"] = xi.RecipientVatIdNonEU
	}
	return map[string]any{
		"seller": sellerMap,
		"buyer":  buyerMap,
	}
}

// func (r *Registry) getInvoiceMetadata(input *Invoice, ordNo int) (*InvoiceMetadata, error) {
// 	invoiceFilename := r.getIssuedInvoiceFilename(input.RefNo, ordNo)
// 	// in order to obtain the metadata we need to parse XML and extract the formcode
// 	if xmlInvoice, _, err := ParseInvoice(invoiceFilename); err != nil {
// 		return nil, err
// 	} else {
// 		return &InvoiceMetadata{
// 			FormCode: xmlInvoice.HeaderFormCode,
// 			Invoice:  input,
// 			Filename: invoiceFilename,
// 		}, nil
// 	}
// }

// ParseInvoiceFile reads and parses an invoice from the file at sourceFile.
func ParseInvoiceFile(sourceFile string) (*Invoice, error) {
	content, err := os.ReadFile(sourceFile)
	if err != nil {
		return nil, errors.Join(errUnableToReadFile, err)
	}
	return ParseInvoiceContent(content)
}

// ParseInvoiceContent parses an invoice from its raw XML bytes.
func ParseInvoiceContent(content []byte) (*Invoice, error) {
	var invoice Invoice
	var err error
	invoice.Content = content
	invoice.Checksum = checksum.Sum256(invoice.Content)
	if err = xml.Unmarshal(invoice.Content, &invoice.Metadata); err != nil {
		return nil, errors.Join(errUnableToParseXML, err)
	}

	if invoice.Metadata.GeneratedTime, err = utils.ParseTimeFromString(invoice.Metadata.GeneratedTimeRaw); err != nil {
		return nil, errors.Join(errUnableToParseGeneratedTime, err)
	}
	if invoice.Metadata.IssuedTime, err = utils.ParseTimeFromString(invoice.Metadata.Issued); err != nil {
		return nil, errors.Join(errUnableToParseIssuedTime, err)
	}

	return &invoice, nil
}
