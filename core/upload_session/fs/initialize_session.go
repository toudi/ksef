package fs

import (
	"context"
	"fmt"
	"time"

	"ksef/core/upload_session"
	"ksef/core/yearmonth"
	sessionTypes "ksef/internal/client/v2/session/types"
)

// InitializeSession creates a pending session entry for a freshly
// uploaded session, filed under the month of the upload timestamp.
// The entry carries only the checksums of the uploaded invoices; no
// status is recorded yet.
func (fs *FSUploadSessionStorage) InitializeSession(
	_ context.Context,
	result *sessionTypes.UploadSessionResult,
) error {
	registry, err := fs.registryFor(yearMonthOf(result.Timestamp))
	if err != nil {
		return err
	}
	if _, found := registry.find(result.SessionID); found {
		return fmt.Errorf("%w: %s", upload_session.ErrSessionExists, result.SessionID)
	}

	entry := &diskSession{
		Timestamp: result.Timestamp,
		RefNo:     result.SessionID,
		Invoices:  make([]*diskInvoice, 0, len(result.Invoices)),
	}
	for _, invoiceInfo := range result.Invoices {
		entry.Invoices = append(entry.Invoices, &diskInvoice{
			Checksum: invoiceInfo.Checksum,
		})
	}
	return registry.add(entry)
}

// yearMonthOf derives the registry month from the upload timestamp.
func yearMonthOf(timestamp time.Time) yearmonth.YearMonth {
	return yearmonth.YearMonth{Year: timestamp.Year(), Month: int(timestamp.Month())}
}
