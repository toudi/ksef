package fs

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"ksef/core/upload_session"
	"ksef/core/yearmonth"
	"ksef/internal/utils"
)

// FSUploadSessionStorage is the filesystem-backed UploadSessionStorage:
// each month's sessions live in root/{year}/{month}/upload-sessions.yaml.
// Loaded months are cached as uploadSessionsRegistry values; every
// mutation writes the month's file and refreshes the registry.
type FSUploadSessionStorage struct {
	root string

	cache map[yearmonth.YearMonth]*uploadSessionsRegistry
}

func NewFSUploadSessionStorage(root string) *FSUploadSessionStorage {
	return &FSUploadSessionStorage{
		root:  root,
		cache: make(map[yearmonth.YearMonth]*uploadSessionsRegistry),
	}
}

// pathFor returns the registry file path for the given month.
func (fs *FSUploadSessionStorage) pathFor(yearMonth yearmonth.YearMonth) string {
	return filepath.Join(
		fs.root,
		strconv.Itoa(yearMonth.Year),
		fmt.Sprintf("%02d", yearMonth.Month),
		registryFilename,
	)
}

// registryFor returns the cached registry for the given month, loading
// it from disk on first access. A month with no file yet yields an
// empty registry.
func (fs *FSUploadSessionStorage) registryFor(
	yearMonth yearmonth.YearMonth,
) (*uploadSessionsRegistry, error) {
	if cached, exists := fs.cache[yearMonth]; exists {
		return cached, nil
	}
	registry, err := loadUploadSessionsRegistry(fs.pathFor(yearMonth))
	if err != nil {
		return nil, err
	}
	fs.cache[yearMonth] = registry
	return registry, nil
}

// recentMonths returns the current and the previous month - the window
// every storage operation works on.
func recentMonths(now time.Time) []yearmonth.YearMonth {
	// truncate `now` to first day of month so that we don't jump over the months
	now = utils.StartOfMonth(now)
	prevMonth := now.AddDate(0, 0, -1)
	return []yearmonth.YearMonth{
		{Year: now.Year(), Month: int(now.Month())},
		{Year: prevMonth.Year(), Month: int(prevMonth.Month())},
	}
}

// Close is a no-op: every mutation writes through to disk immediately.
func (fs *FSUploadSessionStorage) Close(context.Context) error { return nil }

var _ upload_session.UploadSessionStorage = (*FSUploadSessionStorage)(nil)
