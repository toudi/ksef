package fs

import (
	"context"
	"time"

	"ksef/core/upload_session"
)

// Sessions returns all recorded upload sessions from the current and the
// previous month, newest first.
func (fs *FSUploadSessionStorage) Sessions(
	_ context.Context,
) ([]*upload_session.UploadSession, error) {
	var sessions []*upload_session.UploadSession
	for _, yearMonth := range recentMonths(time.Now()) {
		registry, err := fs.registryFor(yearMonth)
		if err != nil {
			return nil, err
		}
		for _, diskSession := range registry.sessions {
			sessions = append(sessions, fromDiskSession(diskSession))
		}
	}
	return sessions, nil
}
