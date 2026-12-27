package annual

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"ksef/core/invoicedb"
	"ksef/internal/logging"
	"ksef/internal/utils"
)

const registryName = "invoices.yaml"

var (
	openedRegistries map[string]map[int]*Registry
	mu               sync.Mutex
)

func init() {
	openedRegistries = make(map[string]map[int]*Registry)
}

type Registry struct {
	dbfile string

	invoices      []*Invoice
	checksumIndex map[string]int
	dirty         bool
}

func Open(root string, yearMonth invoicedb.YearMonth) (*Registry, error) {
	// root is only the prefix - i.e. data/{prod,demo,test}/{nip}
	mu.Lock()
	defer mu.Unlock()
	if registry, exists := openedRegistries[root][yearMonth.Year]; exists {
		logging.InvoicesDBLogger.Debug("found annual registry in cache - reusing", "root", root, "year", yearMonth.Year)
		return registry, nil
	}

	dbFileName := filepath.Join(root, strconv.Itoa(yearMonth.Year), registryName)
	registry := &Registry{dbfile: dbFileName}

	dbFile, err := os.Open(dbFileName)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	} else {
		defer dbFile.Close()
		var invoices []*Invoice
		if err := utils.ReadYAML(dbFile, &invoices); err != nil {
			return nil, err
		}
		registry.invoices = invoices
	}

	registry.checksumIndex = make(map[string]int, len(registry.invoices))
	for index, invoice := range registry.invoices {
		registry.checksumIndex[invoice.Checksum] = index
	}

	if openedRegistries[root] == nil {
		openedRegistries[root] = make(map[int]*Registry)
	}
	openedRegistries[root][yearMonth.Year] = registry
	logging.InvoicesDBLogger.Debug("set annual registry to cache", "root", root, "year", yearMonth.Year)

	return registry, nil
}

func (r *Registry) Close() error {
	if !r.dirty {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(r.dbfile), 0o755); err != nil {
		return err
	}
	if err := utils.SaveYAML(r.invoices, r.dbfile); err != nil {
		return fmt.Errorf("unable to save annual registry: %w", err)
	}

	r.dirty = false
	return nil
}
