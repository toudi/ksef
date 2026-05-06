package invoice

// Validate runs type-specific validation on the invoice.
func (i *Invoice) Validate() error {
	switch i.Type {
	case "KOR":
		return ValidateCorrectionInvoice(i)
	default:
		return nil
	}
}
