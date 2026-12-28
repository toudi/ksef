// Package yearmonth defines the year-month value shared by the storage
// layers. It is a leaf package so that packages depending on it (invoicedb,
// upload_session, their fs implementations) never create import cycles.
package yearmonth

type YearMonth struct {
	Year  int
	Month int
}
