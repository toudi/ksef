package fs

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"ksef/core/upload_session"
	"ksef/internal/client/v2/session/status"
	"ksef/internal/client/v2/upo"
	"ksef/internal/utils"
)

const registryFilename = "upload-sessions.yaml"

// diskInvoice is the on-disk representation of a SessionInvoice.
type diskInvoice struct {
	RefNo     string   `yaml:"ref-no,omitempty"`
	KSeFRefNo string   `yaml:"ksef-ref-no,omitempty"`
	Filename  string   `yaml:"filename,omitempty,omitzero"`
	Checksum  string   `yaml:"checksum"`
	Errors    []string `yaml:"errors,omitempty,omitzero"`
}

// diskSession is the on-disk representation of an UploadSession. The
// registry keeps sessions in this form and only converts to
// upload_session.UploadSession at the boundary, when returning them
// to the outer world.
type diskSession struct {
	Timestamp time.Time              `yaml:"timestamp"`
	RefNo     string                 `yaml:"ref-no"`
	Processed bool                   `yaml:"processed,omitempty"`
	Status    *status.StatusResponse `yaml:"status,omitempty"`
	Invoices  []*diskInvoice         `yaml:"invoices"`
	UPO       []upo.UPODownloadPage  `yaml:"upo,omitempty,omitzero"`

	// invoiceIndex maps a checksum to the invoice's position in
	// Invoices, so per-invoice updates can find their target in O(1)
	// instead of scanning the slice. It is rebuilt whenever the slice
	// is loaded or saved.
	invoiceIndex map[string]int
}

// isPending reports whether the session has not yet been processed by KSeF.
func (ds *diskSession) isPending() bool {
	return ds.Status == nil || ds.Status.Status.Code < 200
}

// pendingHashes returns the checksums of this session's invoices while
// the session is still pending (no status recorded yet). Once the
// session has been processed, the hashes are no longer pending and nil
// is returned.
func (ds *diskSession) pendingHashes() []string {
	if ds.Status != nil {
		return nil
	}
	hashes := make([]string, 0, len(ds.Invoices))
	for _, invoice := range ds.Invoices {
		hashes = append(hashes, invoice.Checksum)
	}
	return hashes
}

func fromDiskInvoice(invoice *diskInvoice) *upload_session.SessionInvoice {
	return &upload_session.SessionInvoice{
		RefNo:     invoice.RefNo,
		KSeFRefNo: invoice.KSeFRefNo,
		Filename:  invoice.Filename,
		Checksum:  invoice.Checksum,
		Errors:    invoice.Errors,
	}
}

func fromDiskSession(src *diskSession) *upload_session.UploadSession {
	invoices := make([]*upload_session.SessionInvoice, 0, len(src.Invoices))
	for _, invoice := range src.Invoices {
		invoices = append(invoices, fromDiskInvoice(invoice))
	}
	return &upload_session.UploadSession{
		Timestamp: src.Timestamp,
		RefNo:     src.RefNo,
		Processed: src.Processed,
		Status:    src.Status,
		Invoices:  invoices,
		UPO:       src.UPO,
	}
}

// uploadSessionsRegistry is one month's upload-sessions.yaml file: the
// sessions it holds, plus an index from RefNo to the session's position
// in the slice. The index is rebuilt whenever the slice is reordered
// (on load and on every save), so lookups stay O(1) and save() can be a
// trivial dump of the slice.
type uploadSessionsRegistry struct {
	path              string
	sessions          []*diskSession
	sessionRefNoIndex map[string]int
}

// loadUploadSessionsRegistry reads the registry file at path. A missing
// file is not an error: on a cold boot the file simply does not exist
// yet, and the registry starts out empty.
func loadUploadSessionsRegistry(path string) (*uploadSessionsRegistry, error) {
	registry := &uploadSessionsRegistry{
		path:              path,
		sessions:          make([]*diskSession, 0),
		sessionRefNoIndex: make(map[string]int),
	}

	dbFile, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return registry, nil
		}
		return nil, err
	}
	defer dbFile.Close()

	var diskSessions []*diskSession
	if err := utils.ReadYAML(dbFile, &diskSessions); err != nil {
		return nil, err
	}
	if diskSessions != nil {
		registry.sessions = diskSessions
	}
	for _, diskSession := range registry.sessions {
		diskSession.rebuildInvoiceIndex()
	}
	sortNewestFirst(registry.sessions)
	registry.rebuildIndex()
	return registry, nil
}

// find returns the session with the given RefNo, if the registry holds one.
func (r *uploadSessionsRegistry) find(sessionID string) (*diskSession, bool) {
	index, ok := r.sessionRefNoIndex[sessionID]
	if !ok {
		return nil, false
	}
	return r.sessions[index], true
}

// delete removes the session with the given ID from the registry and
// persists the change. It reports whether an entry was found; deleting
// a session that does not exist is a no-op and writes nothing.
func (r *uploadSessionsRegistry) delete(sessionID string) (bool, error) {
	index, ok := r.sessionRefNoIndex[sessionID]
	if !ok {
		return false, nil
	}
	r.sessions = append(r.sessions[:index], r.sessions[index+1:]...)
	if err := r.save(); err != nil {
		return false, err
	}
	return true, nil
}

// add appends a new session entry to the registry and persists it.
func (r *uploadSessionsRegistry) add(entry *diskSession) error {
	r.sessions = append(r.sessions, entry)
	return r.save()
}

// save persists the registry as the complete contents of its file,
// sorted newest-first so the most recent session ends up on top.
func (r *uploadSessionsRegistry) save() error {
	sortNewestFirst(r.sessions)
	r.rebuildIndex()
	for _, session := range r.sessions {
		session.rebuildInvoiceIndex()
	}

	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	return utils.SaveYAML(r.sessions, r.path)
}

func sortNewestFirst(sessions []*diskSession) {
	slices.SortFunc(sessions, func(a, b *diskSession) int {
		return b.Timestamp.Compare(a.Timestamp)
	})
}

// rebuildInvoiceIndex re-derives the checksum -> position index from
// the session's invoices. Called when the session is loaded, and on
// every save.
func (ds *diskSession) rebuildInvoiceIndex() {
	ds.invoiceIndex = make(map[string]int, len(ds.Invoices))
	for i, invoice := range ds.Invoices {
		if _, exists := ds.invoiceIndex[invoice.Checksum]; !exists {
			ds.invoiceIndex[invoice.Checksum] = i
		}
	}
}

// rebuildIndex re-derives the RefNo -> position index from the sessions
// slice. Called after any reordering of the slice.
func (r *uploadSessionsRegistry) rebuildIndex() {
	r.sessionRefNoIndex = make(map[string]int, len(r.sessions))
	for i, session := range r.sessions {
		if _, exists := r.sessionRefNoIndex[session.RefNo]; !exists {
			r.sessionRefNoIndex[session.RefNo] = i
		}
	}
}
