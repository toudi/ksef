package types

import "ksef/core/ksef"

type Invoice struct {
	// Name is the file name under which the invoice is stored inside a
	// batch archive. It carries no path information.
	Name     string
	Content  []byte
	Checksum string
	Offline  bool
}

type UploadPayload map[ksef.InvoiceFormCode][]Invoice
