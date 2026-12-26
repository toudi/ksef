package monthlyregistry

import (
	"context"
	"encoding/base64"
	"errors"

	"ksef/core/certsdb"
	"ksef/core/invoicedb/invoice/checksum"
	"ksef/core/invoicedb/invoice/qrcode"
	"ksef/core/ksef"
	"ksef/internal/runtime"
	"ksef/internal/sei"

	kr "ksef/core/keyring"
)

var (
	errTryingToOverwritePushedInvoice = errors.New("you're trying to overwrite an invoice which was already pushed to KSeF")
	errUnableToGetCertificate         = errors.New("unable to get offline certificate")
	errUnableToGenerateQRCode         = errors.New("unable to generate QR Code")
)

func (r *Registry) AddInvoice(
	inv *sei.ParsedInvoice,
	invoiceType InvoiceType,
	checksumHex string,
	keyring kr.Keyring,
) error {
	// check if the invoice with this checksum already exists
	if r.ContainsHash(checksumHex) {
		return nil
	}

	environment := runtime.GetEnvironment(r.vip)

	ordNum := r.countInvoicesByType(invoiceType) + 1

	// ok, so the invoice with the given checksum does not exist. let's check if
	// the invoice with the given number exists. if so - is the user trying to
	// overwrite it ?
	invoice, existingIndex := r.getInvoiceByRefNo(inv.Invoice.Number)
	if invoice != nil {
		// this is indeed the case. we can only allow it if the original invoice
		// was not pushed to KSeF yet:
		if invoice.KSeFRefNo != "" {
			return errTryingToOverwritePushedInvoice
		}
		// reuse ord num
		ordNum = invoice.OrdNum
	}

	// we seem to be in the clear.
	invoice = &Invoice{
		RefNo:        inv.Invoice.Number,
		Checksum:     checksumHex,
		Offline:      inv.Invoice.KSeFFlags.Offline,
		Type:         invoiceType,
		OrdNum:       ordNum,
		PrintoutData: inv.Invoice.Meta,
	}
	invoiceChecksum, err := checksum.FromHexString(invoice.Checksum)
	if err != nil {
		return errors.Join(errUnableToGenerateQRCode, err)
	}

	invoice.QRCodes.Invoice = qrcode.GenerateInvoiceQRCode(
		environment.QRCodeURL,
		inv.Invoice.Issuer.NIP,
		inv.Invoice.Issued,
		invoiceChecksum,
	)

	if inv.Invoice.KSeFFlags.Offline {
		ctx := context.Background()
		// let's prepare the offline qrcode
		offlineQRCode, err := qrcode.GenerateOfflineQRCode(
			ctx,
			r.certsDB,
			environment.QRCodeURL,
			inv.Invoice.Issuer.NIP,
			invoiceChecksum,
		)
		if err != nil {
			if errors.Is(err, certsdb.ErrCertificateNotFound) || errors.Is(err, certsdb.ErrAmbiguousCertificate) {
				return errors.Join(errUnableToGetCertificate, err)
			}
			return errors.Join(errUnableToGenerateQRCode, err)
		}
		invoice.QRCodes.Offline = offlineQRCode
	}

	if existingIndex > 0 {
		r.Invoices[existingIndex] = invoice
		r.checksumIndex[checksumHex] = existingIndex
	} else {
		r.Invoices = append(
			r.Invoices,
			invoice,
		)
		r.OrdNums[invoice.Type] += 1
		r.checksumIndex[checksumHex] = len(r.Invoices) - 1
	}

	return nil
}

func (r *Registry) AddReceivedInvoice(
	ksefInvoice ksef.InvoiceMetadata,
	subjectType ksef.SubjectType,
	environment runtime.Environment,
) (err error) {
	var checksumBytes []byte
	checksumBytes, err = base64.StdEncoding.DecodeString(ksefInvoice.InvoiceHashBase64)
	if err != nil {
		return err
	}

	invoiceChecksum, err := checksum.FromBytes(checksumBytes)
	if err != nil {
		return err
	}

	invoiceType := ksefSubjectTypeToRegistryInvoiceType[subjectType]

	invoice := &Invoice{
		RefNo:     ksefInvoice.InvoiceNumber,
		KSeFRefNo: ksefInvoice.KSeFNumber,
		Checksum:  ksefInvoice.Checksum(),
		QRCodes: InvoiceQRCodes{
			Invoice: qrcode.GenerateInvoiceQRCode(
				environment.QRCodeURL,
				ksefInvoice.Seller.NIP,
				ksefInvoice.IssueTime(),
				invoiceChecksum,
			),
		},
		Type:   invoiceType,
		OrdNum: r.countInvoicesByType(invoiceType) + 1,
		Issuer: &InvoiceIssuer{
			Name: ksefInvoice.Seller.Name,
			NIP:  ksefInvoice.Seller.NIP,
		},
	}

	r.Invoices = append(
		r.Invoices,
		invoice,
	)
	r.OrdNums[invoice.Type] += 1
	r.checksumIndex[invoice.Checksum] = len(r.Invoices) - 1

	return nil
}
