package yaml

import (
	"bytes"
	"strings"
	"testing"

	"ksef/internal/sei"
	inputprocessors "ksef/internal/sei/input_processors"
	"ksef/internal/sei/tests/recorder"

	"github.com/stretchr/testify/require"
)

// correctionInvoiceYAML is a correction invoice where both "before" and
// "after" rows have data. The "before" row is negated, and the "after" row is added.
// This represents a partial correction (e.g., quantity reduced from 15 to 10).
const correctionInvoiceYAML = `
Faktura:
  Fa:
    Adnotacje:
      NoweSrodkiTransportu:
        P_22N: 1
      PMarzy:
        P_PMarzyN: 1
      Zwolnienie:
        P_19N: 1
    DaneFaKorygowanej:
      DataWystFaKorygowanej: "2026-05-04"
      NrFaKorygowanej: 2026/05/01
      NrKSeF: 1
      NrKSeFFaKorygowanej: 1112223344-20260503-AABBCCDD0000-FF
    FaWiersze:
      - FaWiersz:
          NrWierszaFa: 1
          StanPrzed: 1
          item: Doradztwo w sprawie karuzeli VAT
          quantity:
            decimal-places: 0
            value: 15
          unit-price-net:
            decimal-places: 0
            value: 238
          units: h
          vat-rate: "23"
      - FaWiersz:
          NrWierszaFa: 1
          item: Doradztwo w sprawie karuzeli VAT
          quantity:
            decimal-places: 0
            value: 10
          unit-price-net:
            decimal-places: 0
            value: 238
          units: h
          vat-rate: "23"
    KodWaluty: PLN
    P_1: "2026-05-04"
    P_1M: Mielno
    P_2: FK 2026/01
    RodzajFaktury: KOR
  Podmiot1:
    Adres:
      AdresL1: ul. Kwietniowa 3/14
      AdresL2: 01-234 Mielno
      KodKraju: PL
    DaneIdentyfikacyjne:
      NIP: "1112223344"
      Nazwa: Wytwórnia programów bezwartościowych
  Podmiot2:
    Adres:
      AdresL1: ul. Nieistniejaca 14/3
      AdresL2: 01-234 Stare Kiejkuty
    DaneIdentyfikacyjne:
      BrakID: 1
      Nazwa: Jan Kowalski
`

const expectedCorrectionInvoice = `
<?xml version="1.0" encoding="utf-8"?>
<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <Naglowek>
    <KodFormularza kodSystemowy="FA (3)" wersjaSchemy="1-0E">FA</KodFormularza>
    <WariantFormularza>3</WariantFormularza>
    <DataWytworzeniaFa>2026-04-14T16:00:00Z</DataWytworzeniaFa>
    <SystemInfo>WSI Pegasus</SystemInfo>
  </Naglowek>
  <Podmiot1>
    <DaneIdentyfikacyjne>
      <NIP>1112223344</NIP>
      <Nazwa>Wytwórnia programów bezwartościowych</Nazwa>
    </DaneIdentyfikacyjne>
    <Adres>
      <KodKraju>PL</KodKraju>
      <AdresL1>ul. Kwietniowa 3/14</AdresL1>
      <AdresL2>01-234 Mielno</AdresL2>
    </Adres>
  </Podmiot1>
  <Podmiot2>
    <DaneIdentyfikacyjne>
      <BrakID>1</BrakID>
      <Nazwa>Jan Kowalski</Nazwa>
    </DaneIdentyfikacyjne>
    <Adres>
      <KodKraju>PL</KodKraju>
      <AdresL1>ul. Nieistniejaca 14/3</AdresL1>
      <AdresL2>01-234 Stare Kiejkuty</AdresL2>
    </Adres>
    <JST>2</JST>
    <GV>2</GV>
  </Podmiot2>
  <Fa>
    <KodWaluty>PLN</KodWaluty>
    <P_1>2026-05-04</P_1>
    <P_1M>Mielno</P_1M>
    <P_2>FK 2026/01</P_2>
    <P_13_1>-1190.00</P_13_1>
    <P_14_1>-273.70</P_14_1>
    <P_15>-1463.7</P_15>
    <Adnotacje>
      <P_16>2</P_16>
      <P_17>2</P_17>
      <P_18>2</P_18>
      <P_18A>2</P_18A>
      <Zwolnienie>
        <P_19N>1</P_19N>
      </Zwolnienie>
      <NoweSrodkiTransportu>
        <P_22N>1</P_22N>
      </NoweSrodkiTransportu>
      <P_23>2</P_23>
      <PMarzy>
        <P_PMarzyN>1</P_PMarzyN>
      </PMarzy>
    </Adnotacje>
    <RodzajFaktury>KOR</RodzajFaktury>
    <DaneFaKorygowanej>
      <DataWystFaKorygowanej>2026-05-04</DataWystFaKorygowanej>
      <NrFaKorygowanej>2026/05/01</NrFaKorygowanej>
      <NrKSeF>1</NrKSeF>
      <NrKSeFFaKorygowanej>1112223344-20260503-AABBCCDD0000-FF</NrKSeFFaKorygowanej>
    </DaneFaKorygowanej>
    <FaWiersz>
      <NrWierszaFa>1</NrWierszaFa>
      <P_7>Doradztwo w sprawie karuzeli VAT</P_7>
      <P_8A>h</P_8A>
      <P_8B>15</P_8B>
      <P_9A>238</P_9A>
      <P_11>3570</P_11>
      <P_12>23</P_12>
      <StanPrzed>1</StanPrzed>
    </FaWiersz>
    <FaWiersz>
      <NrWierszaFa>1</NrWierszaFa>
      <P_7>Doradztwo w sprawie karuzeli VAT</P_7>
      <P_8A>h</P_8A>
      <P_8B>10</P_8B>
      <P_9A>238</P_9A>
      <P_11>2380</P_11>
      <P_12>23</P_12>
    </FaWiersz>
  </Fa>
</Faktura>
`

func TestParsingCorrectionInvoice(t *testing.T) {
	recorder := recorder.NewRecorder()
	sei, err := sei.SEI_Init(
		inputprocessors.InputProcessorConfig{
			Generator: "fa-3_1.0",
		},
		sei.WithInvoiceReadyFunc(recorder.Ready),
	)
	require.NoError(t, err)

	reader := bytes.NewReader([]byte(correctionInvoiceYAML))

	err = sei.ProcessReader(reader, "dummy.yaml")
	require.NoError(t, err)
	require.Len(t, recorder.Invoices, 1)

	require.Equal(t, strings.TrimLeft(expectedCorrectionInvoice, " \n"), recorder.XMLInvoices[0])
}

const missingPairYAML = `
Faktura:
  Fa:
    RodzajFaktury: KOR
    DaneFaKorygowanej:
      DataWystFaKorygowanej: "2026-05-04"
      NrFaKorygowanej: 2026/05/01
      NrKSeF: 1
      NrKSeFFaKorygowanej: 1112223344-20260503-AABBCCDD0000-FF
    KodWaluty: PLN
    P_1: "2026-05-04"
    P_1M: Mielno
    P_2: FK 2026/02
    FaWiersze:
      - FaWiersz:
          NrWierszaFa: 1
          StanPrzed: 1
          item: Test item
          quantity:
            decimal-places: 0
            value: 10
          unit-price-net:
            decimal-places: 0
            value: 100
          units: szt
          vat-rate: "23"
  Podmiot1:
    Adres:
      AdresL1: ul. Kwietniowa 3/14
      AdresL2: 01-234 Mielno
      KodKraju: PL
    DaneIdentyfikacyjne:
      NIP: "1112223344"
      Nazwa: Wytwórnia programów bezwartościowych
  Podmiot2:
    Adres:
      AdresL1: ul. Klienta 2
      AdresL2: 00-002 Klientowo
    DaneIdentyfikacyjne:
      BrakID: 1
      Nazwa: Klient Testowy
`

// TestParsingCorrectionInvoiceMissingPair verifies that a correction invoice
// with a missing "after" row (no StanPrzed row) is rejected.
func TestParsingCorrectionInvoiceMissingPair(t *testing.T) {
	recorder := recorder.NewRecorder()
	sei, err := sei.SEI_Init(
		inputprocessors.InputProcessorConfig{
			Generator: "fa-3_1.0",
		},
		sei.WithInvoiceReadyFunc(recorder.Ready),
	)
	require.NoError(t, err)

	// YAML with only a "before" row, no "after" row
	reader := bytes.NewReader([]byte(missingPairYAML))

	err = sei.ProcessReader(reader, "dummy.yaml")
	require.Error(t, err)
	require.Contains(t, err.Error(), "correction invoice validation failed")
	require.Contains(t, err.Error(), "row 1: expected 1 StanPrzed=false")
}
