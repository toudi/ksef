package fs

import (
	"context"
	"fmt"
	"time"

	"ksef/core/upload_session"
	"ksef/core/yearmonth"
)

// InitializeSession creates a pending session entry for a freshly
// uploaded session, filed under the month of the upload timestamp.
// The entry carries only the checksums of the uploaded invoices; no
// status is recorded yet.
func (fs *FSUploadSessionStorage) InitializeSession(
	_ context.Context,
	sessionID string,
	timestamp time.Time,
	checksums []string,
) error {
	registry, err := fs.registryFor(yearMonthOf(timestamp))
	if err != nil {
		return err
	}
	if _, found := registry.find(sessionID); found {
		return fmt.Errorf("%w: %s", upload_session.ErrSessionExists, sessionID)
	}

	entry := &diskSession{
		Timestamp: timestamp,
		RefNo:     sessionID,
		Invoices:  make([]*diskInvoice, 0, len(checksums)),
	}
	for _, checksum := range checksums {
		entry.Invoices = append(entry.Invoices, &diskInvoice{
			Checksum: checksum,
		})
	}
	return registry.add(entry)
}

// yearMonthOf derives the registry month from the upload timestamp.
func yearMonthOf(timestamp time.Time) yearmonth.YearMonth {
	return yearmonth.YearMonth{Year: timestamp.Year(), Month: int(timestamp.Month())}
}
