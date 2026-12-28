package client

import (
	"context"
	"errors"
)

var errUploadSessionStorageNotSet = errors.New("upload session storage not set")

func (c *Client) Upload(
	ctx context.Context,
	config UploadConfig,
) error {
	if c.uploadSessionStorage == nil {
		return errUploadSessionStorageNotSet
	}
	// stub only
	return nil
}
