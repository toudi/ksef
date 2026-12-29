package archive

import (
	"bytes"
	"errors"
	"io"
)

var ErrExeedsMaxSize = errors.New("archive exceeds maximum filesize")

// AddFile adds the invoice content to the archive under the given entry
// name.
func (a *Archive) AddFile(name string, content []byte) error {
	if (a.size + int64(len(content))) > a.maxFileSize {
		return ErrExeedsMaxSize
	}

	if err := a.addFileToArchive(name, content); err != nil {
		return err
	}

	return nil
}

func (a *Archive) addFileToArchive(name string, content []byte) error {
	fileEntry, err := a.writer.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(fileEntry, bytes.NewReader(content)); err != nil {
		return err
	}
	return nil
}
