package types

import "ksef/core/ksef"

type Invoice struct {
	Filename string
	Checksum string
	Offline  bool
}

type UploadPayload map[ksef.InvoiceFormCode][]Invoice
