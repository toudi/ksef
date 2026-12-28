package invoicedb

import (
	"context"
	"errors"

	"ksef/core/certsdb"
	"ksef/core/ksef"
	"ksef/core/upload_session"
)

type InvoiceDB struct {
	dataStorage     InvoiceDataStorage
	metadataStorage InvoiceMetadataStorage
	sessionStorage  upload_session.UploadSessionStorage
	maxMonthsLookup uint8
	ksefGateway     *ksef.KSeFGatewayConfig
	certsDB         *certsdb.CertsDB
}

type InvoiceDBInitializerFunc func(*InvoiceDB)

func NewInvoiceDB(
	metadataStorage InvoiceMetadataStorage,
	dataStorage InvoiceDataStorage,
	sessionStorage upload_session.UploadSessionStorage,
	initializers ...InvoiceDBInitializerFunc,
) (*InvoiceDB, error) {
	invoiceDB := &InvoiceDB{
		dataStorage:     dataStorage,
		metadataStorage: metadataStorage,
		sessionStorage:  sessionStorage,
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
		i.sessionStorage.Close(ctx),
	)
}
