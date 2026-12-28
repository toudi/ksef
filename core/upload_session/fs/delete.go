package fs

import (
	"context"
	"time"
)

// Delete removes the session with the given ID from the current or the
// previous month's registry. Deleting a session that does not exist is a
// no-op.
func (fs *FSUploadSessionStorage) Delete(
	_ context.Context,
	sessionID string,
) error {
	for _, yearMonth := range recentMonths(time.Now()) {
		registry, err := fs.registryFor(yearMonth)
		if err != nil {
			return err
		}
		deleted, err := registry.delete(sessionID)
		if err != nil {
			return err
		}
		if deleted {
			return nil
		}
	}
	return nil
}
