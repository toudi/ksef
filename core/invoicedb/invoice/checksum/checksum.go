package checksum

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// Sha256 is the SHA-256 checksum of a document: exactly 32 bytes.
// Basically I had enough of the fact that, depending on the function call we sometimes deal with raw bytes,
// sometimes with hex strings but they all represent the same data under the hood. So this package contains
// helper functions to transparently translate between them.
type Sha256 [32]byte

var (
	// ErrInvalidChecksumLength is returned by the constructors when the input
	// does not contain exactly 32 bytes.
	ErrInvalidChecksumLength = errors.New("checksum must be exactly 32 bytes")

	// ErrInvalidHexString is returned by FromHexString when the input is not valid hex.
	ErrInvalidHexString = errors.New("invalid hex string")
)

// Sum256 hashes content and returns its SHA-256 checksum.
func Sum256(content []byte) Sha256 {
	return Sha256(sha256.Sum256(content))
}

// FromHexString parses a hex-encoded checksum.
// It returns ErrInvalidHexString if input is not valid hex,
// or ErrInvalidChecksumLength if it does not decode to exactly 32 bytes.
func FromHexString(input string) (Sha256, error) {
	bytes, err := hex.DecodeString(input)
	if err != nil {
		return Sha256{}, fmt.Errorf("%w: %s", ErrInvalidHexString, err)
	}
	return FromBytes(bytes)
}

// FromBytes converts a byte slice into a Sha256.
// It returns ErrInvalidChecksumLength if input is not exactly 32 bytes long.
func FromBytes(input []byte) (Sha256, error) {
	var checksum Sha256
	if len(input) != len(checksum) {
		return checksum, fmt.Errorf("%w: got %d bytes", ErrInvalidChecksumLength, len(input))
	}
	copy(checksum[:], input)
	return checksum, nil
}

func (c Sha256) ToHex() string {
	return hex.EncodeToString(c[:])
}

func (c Sha256) ToBase64URL() string {
	return base64.URLEncoding.EncodeToString(c[:])
}

func (c Sha256) ToBase64RawURL() string {
	return base64.RawURLEncoding.EncodeToString(c[:])
}
