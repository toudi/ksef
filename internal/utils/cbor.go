package utils

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"io"

	"github.com/fxamacker/cbor/v2"
)

var (
	errMarshalling        = errors.New("unable to marshall")
	errCompressing        = errors.New("unable to compress")
	errClosingGZip        = errors.New("unable to close gzip writer")
	errDecodingBase64     = errors.New("unable to decode base64 content")
	errConstructingReader = errors.New("unable to construct gzip reader")
	errUncompressing      = errors.New("unable to decompress cbor bytes")
)

// UnmarshallBase64GZippedCBor decodes a string produced by
// Base64GZippedCBor back into target: base64 -> gunzip -> CBOR.
func UnmarshallBase64GZippedCBor(encoded string, target any) error {
	gzipBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return errors.Join(errDecodingBase64, err)
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(gzipBytes))
	if err != nil {
		return errors.Join(errConstructingReader, err)
	}
	defer gzipReader.Close()
	cborBytes, err := io.ReadAll(gzipReader)
	if err != nil {
		return errors.Join(errUncompressing, err)
	}
	return cbor.Unmarshal(cborBytes, target)
}

func Base64GZippedCBor(input any, width int) (string, error) {
	// we're going to use cbor, then pass it to gzip
	// and encode the result bytes as base64 for space
	// efficiency
	inputBytes, err := cbor.Marshal(input)
	if err != nil {
		return "", errors.Join(errMarshalling, err)
	}
	// once we have the cbor bytes, we can gzip them
	var compressedInputBytesBuffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&compressedInputBytesBuffer)
	if _, err = gzipWriter.Write(inputBytes); err != nil {
		return "", errors.Join(errCompressing, err)
	}
	if err = gzipWriter.Close(); err != nil {
		return "", errors.Join(errClosingGZip, err)
	}
	// finally - read bytes from compressed buffer and write them to base64
	// let's use a chunk size of 80 for clarity
	return Base64ChunkedString(compressedInputBytesBuffer.Bytes(), 80), nil
}
