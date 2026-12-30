package metadata

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"time"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/invoice/checksum"
	invoice "ksef/internal/invoice"
	"ksef/internal/logging"
	seiconverter "ksef/internal/sei"
	"ksef/internal/sei/generators/fa"
)

var _ invoicedb.CorrectionHandler = (*FSInvoiceMetadataStorage)(nil)

var (
	errUnableToRenderXML          = errors.New("unable to render XML to temporary buffer")
	errExistingInvoiceHasBeenSent = errors.New(
		"invoice already sent to KSeF but no stored contents available for correction",
	)
	errAddingItem = errors.New("unable to add item")
)

// GenerateCorrectionInvoice generates a correction invoice for an
// already-submitted invoice whose content changed, and returns it
// together with the rendered XML document. It returns a nil invoice
// when the re-imported invoice is unchanged - a no-op. The caller
// stores the returned correction as an issued invoice; this handler
// only produces it.
func (fs *FSInvoiceMetadataStorage) GenerateCorrectionInvoice(
	ctx context.Context,
	p *seiconverter.ParsedInvoice,
	original *invoicedb.StoredInvoice,
	autoCorrection invoicedb.AutoCorrectionConfig,
) (*invoice.Invoice, []byte, error) {
	invoiceRegistry, err := fs.getRegistryByYearMonth(original.YearMonth)
	if err != nil {
		return nil, nil, err
	}

	annual := invoiceRegistry.GetAnnualRegistryInvoiceByRefNo(original.Invoice.RefNo)
	if annual == nil {
		return nil, nil, errExistingInvoiceHasBeenSent
	}

	// create a timestamp of potential invoice generation. This will become
	// important later
	generationTime := time.Now().Local()

	// in contrast to how KSeF calculates invoice checksum - here we can
	// only calculate the checksum on the actual content of what we're
	// about to correct. The reason is very simple - because the import
	// files will be processed over and over again, we need to realize if
	// the updated invoice (which we've already discovered is a
	// correction) is already in the system or does it need to be reported.
	// But because this code actually generates corrections (and that
	// includes the correction number) and on top of that relies on
	// timestamps - we've got a chicken and the egg problem. However, if
	// we hash only the contents that has changed - we can calculate the
	// checksum of that instead.
	correctionInvoice := &invoice.Invoice{
		Type: fa.InvoiceTypeCorrection,
		Correction: &invoice.CorrectionInfo{
			OriginalIssueDate: annual.GenerationTime,
			RefNo:             annual.RefNo,
			KSeFRefNo:         annual.KSeFRefNo,
		},
		Issuer:         p.Invoice.Issuer,
		GenerationTime: generationTime,
		Attributes:     p.Invoice.Attributes,
		Meta:           p.Invoice.Meta,
		KSeFFlags:      &invoice.KSeFFlags{},
	}

	// we can only find the difference in items if the content is serialized
	if annual.Contents != "" {
		originalInvoice, err := annual.Unmarshall()
		if err != nil {
			return nil, nil, err
		}

		// iterate through existing corrections and check if any of them
		// brings the invoice state to match the incoming invoice - if so,
		// we can no-op.
		if len(annual.Corrections) > 0 {
			currentState, err := annual.ReconstructCurrentState()
			if err != nil {
				return nil, nil, err
			}
			if invoicesEqual(currentState, p.Invoice) {
				logging.GenerateLogger.Info(
					"korekta już istnieje, stan faktury w KSeF jest zgodny. no-op.",
					"numer faktury", annual.RefNo,
				)
				return nil, nil, nil
			}
			// No existing correction produces the desired state. Use the
			// reconstructed current state (from applying all corrections)
			// as the baseline for the diff, so that we compute the right
			// delta.
			originalInvoice = currentState
		}

		if len(p.Invoice.Items) == 0 {
			// a special case - we're zeroing out the original invoice
			if err := correction_RemoveAllItems(
				originalInvoice,
				p.Invoice,
				correctionInvoice,
			); err != nil {
				return nil, nil, err
			}
		} else if len(p.Invoice.Items) > len(originalInvoice.Items) {
			// a new item has been added
			if err := correction_ItemHasBeenAdded(
				originalInvoice,
				p.Invoice,
				correctionInvoice,
			); err != nil {
				return nil, nil, err
			}
		} else if len(p.Invoice.Items) < len(originalInvoice.Items) {
			// item has been removed
			if err := correction_ItemHasBeenRemoved(
				originalInvoice,
				p.Invoice,
				correctionInvoice,
			); err != nil {
				return nil, nil, err
			}
		} else {
			// number of items is equal
			if err := correction_NumberOfItemsEqual(
				originalInvoice,
				p.Invoice,
				correctionInvoice,
			); err != nil {
				return nil, nil, err
			}
		}

		if len(correctionInvoice.Items) == 0 {
			// the diff found no changes - the invoice is unchanged
			return nil, nil, nil
		}
	}

	for _, correction := range annual.Corrections {
		// temporarily replace generation time so that the content
		// checksum can be deterministic
		correctionInvoice.GenerationTime = correction.GenerationTime
		correctionInvoice.Issued = correction.GenerationTime
		correctionInvoice.Number = correction.RefNo

		p.Invoice = correctionInvoice
		var buffer bytes.Buffer
		if err := p.ToXML(correction.GenerationTime, &buffer); err != nil {
			return nil, nil, errors.Join(errUnableToRenderXML, err)
		}

		correctionChecksum := checksum.Sum256(buffer.Bytes()).ToHex()

		if correction.Checksum == correctionChecksum {
			logging.GenerateLogger.Info(
				"Korekta znaleziona w rejestrze faktur. No-op",
				"suma kontrolna", correctionChecksum,
			)
			return nil, nil, nil
		}
	}

	// the invoice has changed. Automatic correction must be enabled to
	// issue a correction for it.
	if !autoCorrection.Enabled {
		return nil, nil, invoicedb.ErrAutoCorrectDisabled
	}

	// we were unable to find a matching correction. Let's replace the
	// generation time for starters
	correctionInvoice.GenerationTime = generationTime
	correctionInvoice.Issued = generationTime

	correctionNumber := invoiceRegistry.GenerateCorrectionNumber(
		autoCorrection.Scheme,
		generationTime,
	)
	correctionInvoice.Number = correctionNumber

	// the reason why we're replacing the Invoice here is that in order to
	// generate the XML we also require issuer info, some form constants
	// and so on which are all part of the generator's commonData
	// attribute. However, the generator is a protected variable so it's
	// just easiest to replace the invoice itself while leaving
	// everything else as is.
	p.Invoice = correctionInvoice

	var content bytes.Buffer
	if err := p.ToXML(generationTime, &content); err != nil {
		return nil, nil, errors.Join(errUnableToRenderXML, err)
	}

	return correctionInvoice, content.Bytes(), nil
}

// invoicesEqual compares two invoice objects by their items only,
// ignoring metadata like timestamps, numbers, and KSeF references.
// Two invoices are considered equal if they have the same items in the
// same order with the same content.
func invoicesEqual(a, b *invoice.Invoice) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		if !reflect.DeepEqual(a.Items[i], b.Items[i]) {
			return false
		}
	}
	return true
}
