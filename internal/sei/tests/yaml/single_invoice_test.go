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

const inputSubject3YAML = `
Faktura:
  Fa:
    Adnotacje:
      NoweSrodkiTransportu:
        P_22N: 1
      PMarzy:
        P_PMarzyN: 1
      Zwolnienie:
        P_19N: 1
    FaWiersze:
    - FaWiersz:
        item: Test item
        quantity:
          decimal-places: 0
          value: 17
        unit-price-net:
          decimal-places: 1
          value: 2719
        units: h
        vat-rate: "23"
    KodWaluty: PLN
    P_1: "2026-05-21"
    P_1M: Mielno
    P_2: PF 2026/01
    P_6: "2026-05-21"
    Platnosc:
      FormaPlatnosci: 6
      RachunekBankowy:
      - NazwaBanku: mBank
        NrRB: 1122334455
        SWIFT: TESTPLPW
      TerminPlatnosci:
      - Termin: "2026-06-20"
    RodzajFaktury: VAT
  Podmiot1:
    Adres:
      AdresL1: ul. Kwietniowa 3/14
      AdresL2: 01-234 Mielno
    DaneIdentyfikacyjne:
      NIP: "1112223344"
      Nazwa: Wytwórnia programów bezwartościowych
  Podmiot2:
    Adres:
      AdresL1: ul. Czereśniowa 3/4
      AdresL2: 00-111 Chmielowo
    DaneIdentyfikacyjne:
      NIP: "2222222222"
      Nazwa: Czesław Fikcyjny sp. j.
    JST: 1
  Podmiot3:
    Adres:
      AdresL1: ul. Wiśniowa 3/4
      AdresL2: 11-222 Chlebowo
    DaneIdentyfikacyjne:
      IDWew: 1112223344-00001
      Nazwa: ABW
    Rola: 8
`

const expectedInvoiceSubject3 = `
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
      <AdresL1>ul. Kwietniowa 3/14</AdresL1>
      <AdresL2>01-234 Mielno</AdresL2>
    </Adres>
  </Podmiot1>
  <Podmiot2>
    <DaneIdentyfikacyjne>
      <NIP>2222222222</NIP>
      <Nazwa>Czesław Fikcyjny sp. j.</Nazwa>
    </DaneIdentyfikacyjne>
    <Adres>
      <KodKraju>PL</KodKraju>
      <AdresL1>ul. Czereśniowa 3/4</AdresL1>
      <AdresL2>00-111 Chmielowo</AdresL2>
    </Adres>
    <JST>1</JST>
    <GV>2</GV>
  </Podmiot2>
  <Podmiot3>
    <DaneIdentyfikacyjne>
      <IDWew>1112223344-00001</IDWew>
      <Nazwa>ABW</Nazwa>
    </DaneIdentyfikacyjne>
    <Adres>
      <AdresL1>ul. Wiśniowa 3/4</AdresL1>
      <AdresL2>11-222 Chlebowo</AdresL2>
    </Adres>
    <Rola>8</Rola>
  </Podmiot3>
  <Fa>
    <KodWaluty>PLN</KodWaluty>
    <P_1>2026-05-21</P_1>
    <P_1M>Mielno</P_1M>
    <P_2>PF 2026/01</P_2>
    <P_6>2026-05-21</P_6>
    <P_13_1>4622.30</P_13_1>
    <P_14_1>1063.13</P_14_1>
    <P_15>5685.43</P_15>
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
    <RodzajFaktury>VAT</RodzajFaktury>
    <FaWiersz>
      <NrWierszaFa>1</NrWierszaFa>
      <P_7>Test item</P_7>
      <P_8A>h</P_8A>
      <P_8B>17</P_8B>
      <P_9A>271.9</P_9A>
      <P_11>4622.3</P_11>
      <P_12>23</P_12>
    </FaWiersz>
    <Platnosc>
      <TerminPlatnosci>
        <Termin>2026-06-20</Termin>
      </TerminPlatnosci>
      <FormaPlatnosci>6</FormaPlatnosci>
      <RachunekBankowy>
        <NrRB>1122334455</NrRB>
        <SWIFT>TESTPLPW</SWIFT>
        <NazwaBanku>mBank</NazwaBanku>
      </RachunekBankowy>
    </Platnosc>
  </Fa>
</Faktura>
`

func TestParsingInvoiceWithSubject3FromYAML(t *testing.T) {
	// Serial: SEI_Init hands out the single shared fa-3_1.0 generator
	// from the registry, and its LineHandler mutates shared state.
	t.Run("invoice with Podmiot3 renders the expected XML", func(t *testing.T) {
		recorder := recorder.NewRecorder()
		sei, err := sei.SEI_Init(
			inputprocessors.InputProcessorConfig{
				Generator: "fa-3_1.0",
			},
			sei.WithInvoiceReadyFunc(recorder.Ready),
		)
		require.NoError(t, err)

		reader := bytes.NewReader([]byte(inputSubject3YAML))

		err = sei.ProcessReader(reader, "dummy.yaml")
		require.NoError(t, err)
		require.Len(t, recorder.Invoices, 1)
		require.Equal(t, strings.TrimLeft(expectedInvoiceSubject3, " \n"), recorder.XMLInvoices[0])
	})
}
