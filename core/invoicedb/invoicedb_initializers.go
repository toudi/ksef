package invoicedb

import (
	"ksef/core/ksef"
)

// WithKSeFGateway returns an InvoiceDBInitializerFunc that sets the KSeF
// gateway configuration on the invoice database.
// KSeF gateway is required for:
// - importing invoices
// - downloading invoices
// because it keeps the base URL's for QRCode generation.
func WithKSeFGateway(gateway ksef.KSeFGatewayConfig) InvoiceDBInitializerFunc {
	return func(idb *InvoiceDB) {
		idb.ksefGateway = &gateway
	}
}
