package invoice

import (
	"strconv"
	"time"

	"ksef/internal/money"
)

type VAT struct {
	Rate        int
	Description string
	Except      bool
}

type Price struct {
	money.MonetaryValue
	IsGross bool
	Vat     VAT
}

type Amount struct {
	// these ints indicate amounts in groszy's (1/100'ths of 1PLN)
	Net   int
	Gross int
	VAT   int
}

func (a *Amount) Add(other Amount) {
	a.Gross += other.Gross
	a.Net += other.Net
	a.VAT += other.VAT
}

type KSeFFlags struct {
	Offline bool
}

func (kf *KSeFFlags) Load(data map[string]string) {
	if isOfflineStr, exists := data["offline"]; exists {
		if isOffline, err := strconv.ParseBool(isOfflineStr); err == nil {
			kf.Offline = isOffline
		}
	}
}

type CorrectionInfo struct {
	OriginalIssueDate time.Time
	RefNo             string
	KSeFRefNo         string
}

type Issuer struct {
	NIP  string
	Name string
}

type Invoice struct {
	Type             string
	Correction       *CorrectionInfo
	Issuer           Issuer
	RecipientName    string
	GenerationTime   time.Time
	Number           string
	Issued           time.Time
	Items            []*InvoiceItem
	TotalPerVATRate  map[string]Amount
	Total            Amount
	Attributes       map[string]string
	ArrayElements    map[string][]map[string]string
	Meta             map[string]any
	BasedOnNetPrices bool
	KSeFFlags        *KSeFFlags
}

// ShouldUseOfflineMode reports whether the invoice should be treated as
// generated in offline mode: either the source itself marks it offline
// (KSeFFlags.Offline), or it was issued before the start of the current
// day (today truncated to the start of the day, local time).
func (i *Invoice) ShouldUseOfflineMode() bool {
	if i.KSeFFlags != nil && i.KSeFFlags.Offline {
		return true
	}
	return i.Issued.Before(time.Now().Local().Truncate(24 * time.Hour))
}

func (i *Invoice) Clear() {
	i.Items = make([]*InvoiceItem, 0)
	i.TotalPerVATRate = make(map[string]Amount)
	i.Attributes = make(map[string]string)
	i.ArrayElements = make(map[string][]map[string]string)
	i.Meta = make(map[string]any)
	i.Total = Amount{}
	i.KSeFFlags = &KSeFFlags{}
}
