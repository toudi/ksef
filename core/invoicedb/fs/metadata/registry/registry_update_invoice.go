package registry

import (
	"ksef/core/invoicedb"
	"ksef/core/invoicedb/fs/metadata/registry/annual"
	"ksef/core/invoicedb/fs/metadata/registry/monthly"
)

// SetUploadResult records the upload outcome for the issued
// invoice with the given checksum: the KSeF ref no and upload errors go to
// the monthly registry, and the KSeF ref no is mirrored into the annual
// registry. Both registries are marked dirty and persisted on Close. Only
// the non-empty fields of result are written. If the checksum is unknown to
// either registry, returns invoicedb.ErrNotFound.
func (fs *FSInvoiceRegistry) SetUploadResult(
	checksum string,
	result invoicedb.UploadResult,
) error {
	// verify both registries know the checksum before mutating either
	if !fs.monthlyRegistry.ContainsHash(checksum) || !fs.annualRegistry.ContainsHash(checksum) {
		return invoicedb.ErrNotFound
	}

	if err := fs.monthlyRegistry.UpdateInvoiceByChecksum(checksum, func(stored *monthly.Invoice) error {
		if result.KSeFRefNo != "" {
			stored.KSeFRefNo = result.KSeFRefNo
		}
		if len(result.UploadErrors) > 0 {
			stored.UploadErrors = result.UploadErrors
		}
		return nil
	}); err != nil {
		return err
	}

	// the annual registry tracks only the KSeF ref no
	return fs.annualRegistry.UpdateInvoiceByChecksum(checksum, func(stored *annual.Invoice) error {
		if result.KSeFRefNo != "" {
			stored.KSeFRefNo = result.KSeFRefNo
		}
		return nil
	})
}
