package invoice

import (
	"fmt"
)

type rowEntry struct {
	beforeCount int
	afterCount  int
}

// ValidateCorrectionInvoice checks that a correction invoice has properly paired
// StanPrzed rows: each NrWierszaFa must appear exactly twice — once with
// StanPrzed=1 (Before=true) and once with StanPrzed absent/false (Before=false).
func ValidateCorrectionInvoice(inv *Invoice) error {
	if inv.Type != "KOR" {
		return nil
	}

	rows := make(map[int]*rowEntry)

	for _, item := range inv.Items {
		entry, exists := rows[item.RowNo]
		if !exists {
			rows[item.RowNo] = &rowEntry{}
			entry = rows[item.RowNo]
		}
		if item.Before {
			entry.beforeCount++
		} else {
			entry.afterCount++
		}
	}

	for rowNo, entry := range rows {
		if entry.beforeCount != 1 {
			return fmt.Errorf("row %d: expected 1 StanPrzed=1, got %d", rowNo, entry.beforeCount)
		}
		if entry.afterCount != 1 {
			return fmt.Errorf("row %d: expected 1 StanPrzed=false, got %d", rowNo, entry.afterCount)
		}
	}

	return nil
}
