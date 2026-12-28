// Package upload_session holds the domain types and storage interfaces for
// upload sessions: the records of uploads submitted to KSeF, one registry
// per month. Implementations live in subpackages (fs today; a redis
// implementation is planned).
package upload_session

import (
	"time"

	"ksef/internal/client/v2/session/status"
	"ksef/internal/client/v2/upo"
)

// SessionInvoice is a single invoice recorded inside an upload session.
type SessionInvoice struct {
	RefNo     string
	KSeFRefNo string
	Filename  string
	Checksum  string
	Errors    []string
}

// UploadSession is a record of one upload session: the invoices it carried,
// the status KSeF reported, and the UPO pages for it.
type UploadSession struct {
	Timestamp time.Time
	RefNo     string
	Processed bool
	Status    *status.StatusResponse
	Invoices  []*SessionInvoice
	UPO       []upo.UPODownloadPage
}

// IsPending reports whether the session has not yet been processed by KSeF.
func (us *UploadSession) IsPending() bool {
	return us.Status == nil || us.Status.Status.Code < 200
}

// PendingHashes returns the checksums of this session's invoices while the
// session is still pending (no status recorded yet). Once the session has
// been processed, the hashes are no longer pending and nil is returned.
func (us *UploadSession) PendingHashes() []string {
	if us.Status != nil {
		return nil
	}
	hashes := make([]string, 0, len(us.Invoices))
	for _, invoice := range us.Invoices {
		hashes = append(hashes, invoice.Checksum)
	}
	return hashes
}
