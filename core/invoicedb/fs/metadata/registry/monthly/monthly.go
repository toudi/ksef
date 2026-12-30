package monthly

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"ksef/core/invoicedb"
	"ksef/internal/utils"
)

const registryName = "registry.yaml"

type Registry struct {
	dbfile    string
	dir       string
	yearMonth invoicedb.YearMonth

	state   *state
	ordNums ordNums

	checksumIndex checksumIndex
	dirty         bool
}

func Open(root string, yearMonth invoicedb.YearMonth) (*Registry, error) {
	dir := filepath.Join(root, strconv.Itoa(yearMonth.Year), fmt.Sprintf("%02d", yearMonth.Month))
	dbFileName := filepath.Join(dir, registryName)

	registry := &Registry{
		dbfile:    dbFileName,
		dir:       dir,
		yearMonth: yearMonth,
		state:     &state{},
	}
	registry.checksumIndex = newChecksumIndex(registry.state)
	registry.ordNums = newOrdNums()

	dbFile, err := os.Open(dbFileName)
	if err != nil {
		if os.IsNotExist(err) {
			return registry, nil
		}
		return nil, err
	}
	defer dbFile.Close()

	if err := utils.ReadYAML(dbFile, registry.state); err != nil {
		return nil, err
	}

	savedOrdNums := len(registry.state.SavedOrdNums) > 0

	registry.checksumIndex.rebuild()

	if !savedOrdNums {
		for _, invoice := range registry.state.Invoices {
			invoice.OrdNum = registry.ordNums.next(invoice.Type)
		}
	}

	if savedOrdNums {
		registry.ordNums.restore(registry.state.SavedOrdNums)
	}

	return registry, nil
}
