package invoicedb

import (
	"context"
	"errors"

	"ksef/core/certsdb"
	"ksef/core/ksef"
)

type InvoiceDB struct {
	dataStorage     InvoiceDataStorage
	metadataStorage InvoiceMetadataStorage
	maxMonthsLookup uint8
	ksefGateway     *ksef.KSeFGatewayConfig
	certsDB         *certsdb.CertsDB
}

type InvoiceDBInitializerFunc func(*InvoiceDB)

func NewInvoiceDB(
	metadataStorage InvoiceMetadataStorage,
	dataStorage InvoiceDataStorage,
	initializers ...InvoiceDBInitializerFunc,
) (*InvoiceDB, error) {
	invoiceDB := &InvoiceDB{
		dataStorage:     dataStorage,
		metadataStorage: metadataStorage,
		maxMonthsLookup: 12,
	}

	for _, initializer := range initializers {
		initializer(invoiceDB)
	}

	return invoiceDB, nil
}

func (i *InvoiceDB) Close(ctx context.Context) error {
	return errors.Join(
		i.dataStorage.Close(ctx),
		i.metadataStorage.Close(ctx),
	)
}
