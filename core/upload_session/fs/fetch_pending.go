package fs

import (
	"context"
	"time"
)

// FetchPendingInvoices gathers the pending checksums of the current and
// the previous month's sessions into a single set.
func (fs *FSUploadSessionStorage) FetchPendingInvoices(
	_ context.Context,
) (map[string]bool, error) {
	pending := make(map[string]bool)
	for _, yearMonth := range recentMonths(time.Now()) {
		registry, err := fs.registryFor(yearMonth)
		if err != nil {
			return nil, err
		}
		for _, diskSession := range registry.sessions {
			for _, checksum := range diskSession.pendingHashes() {
				pending[checksum] = true
			}
		}
	}
	return pending, nil
}
