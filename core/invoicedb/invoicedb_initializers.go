package invoicedb

import (
	"ksef/core/certsdb"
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

// WithCertsDB returns an InvoiceDBInitializerFunc that sets the certificate
// database on the invoice database. It is required to generate offline QR
// codes for invoices imported in offline mode (the offline QR code is
// signed with the offline certificate).
func WithCertsDB(certsDB *certsdb.CertsDB) InvoiceDBInitializerFunc {
	return func(idb *InvoiceDB) {
		idb.certsDB = certsDB
	}
}
