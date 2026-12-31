package fa

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ksef/internal/invoice"
	"ksef/internal/sei/generators/fa/mnemonics"
	"ksef/internal/utils"
)

const (
	invoiceHeaderSection = "faktura.fa"
	invoiceMetaSection   = "meta"
	issuerDataSection    = "faktura.podmiot1.daneidentyfikacyjne"
	recipientDataSection = "faktura.podmiot2.daneidentyfikacyjne"
	ksefSection          = "ksef"
)

func (fg *FAGenerator) LineHandler(
	inv *invoice.Invoice,
	commonMarker bool,
	section string,
	data map[string]string,
	invoiceReady func() error,
) error {
	var err error

	if strings.ToLower(section) == invoiceMetaSection {
		decodedMeta, err := utils.ReconstructMapFromDottedNotation(data)
		if err != nil {
			return errors.Join(errors.New("error reconstructing map from dotted notation"), err)
		}
		inv.Meta = decodedMeta
		return nil
	}

	if strings.ToLower(section) == ksefSection {
		inv.KSeFFlags.Load(data)
		return nil
	}

	if strings.HasPrefix(strings.ToLower(section), recipientDataSection) {
		inv.RecipientName = data["Nazwa"]
	}

	if strings.HasPrefix(strings.ToLower(section), issuerDataSection) {
		inv.Issuer.NIP = data["NIP"]
		inv.Issuer.Name = data["Nazwa"]
	}

	if strings.ToLower(section) == invoiceHeaderSection {
		inv.Number = data["P_2"]
		inv.Issued, err = time.Parse(time.DateOnly, data["P_1"])
		if err != nil {
			return err
		}
		if rodzaj, ok := data["RodzajFaktury"]; ok {
			inv.Type = rodzaj
		}
	}

	if commonMarker || fg.isCommonData(section) {
		if isArray := fg.arrayElements[section]; isArray {
			if _, exists := fg.commonArrayData[section]; !exists {
				fg.commonArrayData[section] = make([]map[string]string, 0)
			}
			tmpMap := make(map[string]string)
			for key, value := range data {
				tmpMap[key] = value
			}
			fg.commonArrayData[section] = append(fg.commonArrayData[section], tmpMap)
			return nil
		}
		for key, value := range data {
			fg.commonData[section+"."+key] = value
		}
		return nil
	}

	if isArray := fg.arrayElements[section]; isArray {
		if _, exists := inv.ArrayElements[section]; !exists {
			inv.ArrayElements[section] = make([]map[string]string, 0)
		}
		tmpMap := make(map[string]string)
		for key, value := range data {
			tmpMap[key] = value
		}
		inv.ArrayElements[section] = append(inv.ArrayElements[section], tmpMap)
		return nil
	}

	if fg.isItemSection(section) {
		item := &invoice.InvoiceItem{Attributes: make(map[string]string)}

		for field, value := range data {
			field_lowercase := strings.ToLower(field)
			switch field_lowercase {
			case mnemonics.Item.Name, mnemonics.Item.Mnemonic:
				item.Description = value
			case mnemonics.Units.Name, mnemonics.Units.Mnemonic:
				item.Unit = value
			case mnemonics.Quantity.Name, mnemonics.Quantity.Mnemonic:
				if err = item.Quantity.LoadFromString(value); err != nil {
					return fmt.Errorf("cannot parse item quantity: %v", err)
				}
			case mnemonics.UnitPriceNet.Name, mnemonics.UnitPriceNet.Mnemonic:
				if err = item.UnitPrice.LoadFromString(value); err != nil {
					return fmt.Errorf("cannot parse item net price: %v", err)
				}
			case mnemonics.UnitPriceGross.Name, mnemonics.UnitPriceGross.Mnemonic:
				if err = item.UnitPrice.LoadFromString(value); err != nil {
					return fmt.Errorf("cannot parse item gross price: %v", err)
				}
				item.UnitPrice.IsGross = true
			case mnemonics.VatRate.Name, mnemonics.VatRate.Mnemonic:
				if value == "np" {
					value = "np II"
				}
				item.UnitPrice.Vat.Description = value
				if vatRate, err := strconv.ParseInt(value, 10, 32); err == nil {
					item.UnitPrice.Vat.Rate = int(vatRate)
				}
			case "vat-rate.except", "p_12.except":
				// old mnemonic for FA_2
				if value == "1" {
					item.UnitPrice.Vat.Description = "np I"
				}
			case "stanprzed":
				if value == "1" || value == "true" {
					item.Before = true
				}
			case "nrwierszafa":
				if rowNo, err := strconv.Atoi(value); err == nil {
					item.RowNo = rowNo
				}
			default:
				item.Attributes[field] = value
			}
		}
		if err = inv.AddItem(item); err != nil {
			return err
		}
	} else {
		for key, value := range data {
			inv.Attributes[section+"."+key] = value
		}
	}
	return nil
}
