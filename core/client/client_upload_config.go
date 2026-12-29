package client

import sessionTypes "ksef/internal/client/v2/session/types"

type UploadConfig struct {
	BatchSession bool
	BatchWorkdir string

	StatusCheckerConfig

	// uploadSessionFactory, when set, builds the session used by Upload
	// instead of constructing one from the client's certsDB and HTTP
	// client. It is a testing seam: production callers leave it unset.
	uploadSessionFactory func(UploadConfig) (sessionTypes.UploadSession, error)
}
