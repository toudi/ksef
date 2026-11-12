package downloaderinterface

import (
	"bytes"
	"context"

	"ksef/core/downloader"
	"ksef/core/invoicedb"
	"ksef/core/ksef"
)

// InvoiceHashChecker is the minimal storage lookup the InvoiceDownloader needs.
type InvoiceHashChecker interface {
	ContainsHash(ctx context.Context, yearMonth invoicedb.YearMonth, checksum string) (bool, error)
}

// InvoiceDownloader defines formalized way of fetching the invoices.
// By carefully observing the code you will realize that the params are actually used twice and that's a
// rather ugly compromise. basically the old code (that I am rewriting right now) used a new downloader
// instance per each registry. However then I thought that the downloader could be shared. but of course
// then I need to pass information about the date ranges and so on which just happens to be on the
// downloader config.
//
// I suppose I could just extract the boolean flags that instruct what kind of a downloader to use and
// somehow decouple that from the downloader.Config but .. as always - desperate times and all that.
type InvoiceDownloader interface {
	Download(
		ctx context.Context,
		params downloader.Config,
		invoiceReady func(
			subjectType ksef.SubjectType,
			invoice ksef.InvoiceMetadata,
			content bytes.Buffer,
		) error,
	) error

	Close() error
}
