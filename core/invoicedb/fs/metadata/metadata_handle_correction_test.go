package metadata

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
	"time"

	"ksef/core/invoicedb"
	"ksef/core/invoicedb/invoice/checksum"
	invoice "ksef/internal/invoice"
	seiconverter "ksef/internal/sei"
	inputprocessors "ksef/internal/sei/input_processors"

	"github.com/stretchr/testify/require"
)

type testYAMLInvoice struct {
	RefNo string
	Date  string // P_1 / P_6, time.DateOnly
	Price string // unit-price-net
}

const testYAMLTemplateText = `
common:
  Faktura:
    Podmiot1:
      DaneIdentyfikacyjne:
        NIP: 1112223344
        Nazwa: Wytwórnia programów bezwartościowych
      Adres:
        KodKraju: PL
        AdresL1: ul. Kwietniowa 3/14
        AdresL2: 01-234 Mielno
    Fa:
      Platnosc:
        FormaPlatnosci: 6
        RachunekBankowy:
          - NrRB: 1122334455
            NazwaBanku: mBank
invoices:
  - Faktura:
      Podmiot2:
        DaneIdentyfikacyjne:
          NIP: 2222222222
          Nazwa: Czesław Fikcyjny sp. j.
        Adres:
          KodKraju: PL
          AdresL1: ul. Czereśniowa 3/4
          AdresL2: 00-111 Chmielowo
      Fa:
        KodWaluty: PLN
        P_1: "{{.Date}}"
        P_1M: Mielno
        P_2: {{.RefNo}}
        P_6: "{{.Date}}"
        RodzajFaktury: VAT
        Adnotacje:
          P_16: 2
          P_17: 2
          P_18: 2
          P_18A: 2
          Zwolnienie.P_19N: 1
          NoweSrodkiTransportu.P_22N: 1
          P_23: 2
          PMarzy.P_PMarzyN: 1
        Platnosc:
          FormaPlatnosci: 6
        FaWiersze:
          - FaWiersz:
              item: Test item
              units: szt
              quantity: 1
              unit-price-net: {{.Price}}
              vat-rate: 23
`

var testYAMLTemplate = template.Must(
	template.New("testYAML").Parse(strings.TrimPrefix(testYAMLTemplateText, "\n")),
)

// testYAML renders a source document with a single invoice.
func testYAML(t *testing.T, inv testYAMLInvoice) string {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, testYAMLTemplate.Execute(&b, inv))
	return b.String()
}

func writeTestSource(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestGenerateCorrectionInvoice(t *testing.T) {
	// Subtests stay serial: the SEI generator registry's single shared
	// fa-3_1.0 generator mutates state in LineHandler, so parallel
	// parses race.
	today := time.Now().Format(time.DateOnly)
	yearMonth := invoicedb.YearMonth{Year: time.Now().Year(), Month: int(time.Now().Month())}

	// store an original invoice and mark it as submitted to KSeF. The
	// work happens inside the SEI ready handler, because the converter
	// reuses the parsed invoice after the handler returns.
	storage := NewFSInvoiceMetadataStorage(t.TempDir(), "1112223344")
	var originalChecksum string
	converter, err := seiconverter.SEI_Init(
		inputprocessors.InputProcessorConfig{Generator: "fa-3_1.0"},
		seiconverter.WithInvoiceReadyFunc(func(p *seiconverter.ParsedInvoice) error {
			var content bytes.Buffer
			if err := p.ToXML(time.Time{}, &content); err != nil {
				return err
			}
			originalChecksum = checksum.Sum256(content.Bytes()).ToHex()
			_, created, err := storage.AddIssuedInvoice(
				context.Background(),
				invoicedb.InvoiceMetadata{
					RefNo:          "FV 00/11/31",
					IssueDate:      p.Invoice.Issued,
					Checksum:       originalChecksum,
					GenerationTime: p.Invoice.GenerationTime,
				},
				p.Invoice,
				true,
			)
			if err != nil {
				return err
			}
			if !created {
				return fmt.Errorf("original invoice was not created")
			}
			return nil
		}),
	)
	require.NoError(t, err)
	require.NoError(t, converter.ProcessSourceFile(writeTestSource(
		t, "invoices.yaml",
		testYAML(t, testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: "123"}),
	)))

	require.NoError(t, storage.SetUploadResult(
		context.Background(),
		yearMonth,
		originalChecksum,
		invoicedb.UploadResult{KSeFRefNo: "5261/0001/1/1"},
	))

	stored, err := storage.GetInvoiceByRefNo(
		context.Background(), yearMonth, "FV 00/11/31",
	)
	require.NoError(t, err)
	require.Equal(t, "5261/0001/1/1", stored.Invoice.KSeFRefNo)

	// generateCorrectionInvoiceFor parses the given source and runs
	// GenerateCorrectionInvoice on the parsed invoice inside the ready handler.
	generateCorrectionInvoiceFor := func(
		t *testing.T,
		inv testYAMLInvoice,
		autoCorrection invoicedb.AutoCorrectionConfig,
	) (*invoice.Invoice, []byte, error) {
		t.Helper()
		var correctionInvoice *invoice.Invoice
		var content []byte
		var handleErr error
		converter, err := seiconverter.SEI_Init(
			inputprocessors.InputProcessorConfig{Generator: "fa-3_1.0"},
			seiconverter.WithInvoiceReadyFunc(func(p *seiconverter.ParsedInvoice) error {
				correctionInvoice, content, handleErr = storage.GenerateCorrectionInvoice(
					context.Background(), p, stored, autoCorrection,
				)
				return nil
			}),
		)
		require.NoError(t, err)
		require.NoError(t, converter.ProcessSourceFile(writeTestSource(
			t, "invoices.yaml", testYAML(t, inv),
		)))
		return correctionInvoice, content, handleErr
	}

	t.Run("changed item generates a correction", func(t *testing.T) {
		correctionInvoice, content, err := generateCorrectionInvoiceFor(
			t,
			testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: "124"},
			invoicedb.AutoCorrectionConfig{
				Enabled: true,
				Scheme:  "KOR/{count}/{year}",
			},
		)
		require.NoError(t, err)
		require.NotNil(t, correctionInvoice)
		require.Equal(t, "KOR/1/"+time.Now().Format("2006"), correctionInvoice.Number)
		require.NotEmpty(t, content)
		require.Contains(t, string(content), "<Faktura")
	})

	t.Run("unchanged re-import is a no-op", func(t *testing.T) {
		correctionInvoice, content, err := generateCorrectionInvoiceFor(
			t,
			testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: "123"},
			invoicedb.AutoCorrectionConfig{
				Enabled: true,
				Scheme:  "KOR/{count}/{year}",
			},
		)
		require.NoError(t, err)
		require.Nil(t, correctionInvoice)
		require.Nil(t, content)
	})

	t.Run("changed item fails when auto-correction is disabled", func(t *testing.T) {
		_, _, err := generateCorrectionInvoiceFor(
			t,
			testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: "124"},
			invoicedb.AutoCorrectionConfig{
				Enabled: false,
				Scheme:  "KOR/{count}/{year}",
			},
		)
		require.ErrorIs(t, err, invoicedb.ErrAutoCorrectDisabled)
	})

	t.Run("second correction is relative to the first correction", func(t *testing.T) {
		// fresh storage: original with price 123, submitted, then
		// corrected to 124 and stored, then corrected again to 125.
		storage := NewFSInvoiceMetadataStorage(t.TempDir(), "1112223344")
		var originalChecksum string
		converter, err := seiconverter.SEI_Init(
			inputprocessors.InputProcessorConfig{Generator: "fa-3_1.0"},
			seiconverter.WithInvoiceReadyFunc(func(p *seiconverter.ParsedInvoice) error {
				var content bytes.Buffer
				if err := p.ToXML(time.Time{}, &content); err != nil {
					return err
				}
				originalChecksum = checksum.Sum256(content.Bytes()).ToHex()
				_, created, err := storage.AddIssuedInvoice(
					context.Background(),
					invoicedb.InvoiceMetadata{
						RefNo:          "FV 00/11/31",
						IssueDate:      p.Invoice.Issued,
						Checksum:       originalChecksum,
						GenerationTime: p.Invoice.GenerationTime,
					},
					p.Invoice,
					true,
				)
				if err != nil {
					return err
				}
				if !created {
					return fmt.Errorf("original invoice was not created")
				}
				return nil
			}),
		)
		require.NoError(t, err)
		require.NoError(t, converter.ProcessSourceFile(writeTestSource(
			t, "invoices.yaml",
			testYAML(t, testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: "123"}),
		)))
		require.NoError(t, storage.SetUploadResult(
			context.Background(), yearMonth, originalChecksum,
			invoicedb.UploadResult{KSeFRefNo: "5261/0001/1/1"},
		))
		stored, err := storage.GetInvoiceByRefNo(
			context.Background(), yearMonth, "FV 00/11/31",
		)
		require.NoError(t, err)

		generate := func(price string) (*invoice.Invoice, []byte, error) {
			var correctionInvoice *invoice.Invoice
			var content []byte
			var handleErr error
			converter, err := seiconverter.SEI_Init(
				inputprocessors.InputProcessorConfig{Generator: "fa-3_1.0"},
				seiconverter.WithInvoiceReadyFunc(func(p *seiconverter.ParsedInvoice) error {
					correctionInvoice, content, handleErr = storage.GenerateCorrectionInvoice(
						context.Background(), p, stored,
						invoicedb.AutoCorrectionConfig{
							Enabled: true,
							Scheme:  "KOR/{count}/{year}",
						},
					)
					return nil
				}),
			)
			require.NoError(t, err)
			require.NoError(t, converter.ProcessSourceFile(writeTestSource(
				t, "invoices.yaml",
				testYAML(t, testYAMLInvoice{RefNo: "FV 00/11/31", Date: today, Price: price}),
			)))
			return correctionInvoice, content, handleErr
		}

		// first correction: 123 -> 124
		firstCorrection, firstContent, err := generate("124")
		require.NoError(t, err)
		require.NotNil(t, firstCorrection)
		require.Len(t, firstCorrection.Items, 2)
		require.True(t, firstCorrection.Items[0].Before)
		require.Equal(t, 123, firstCorrection.Items[0].UnitPrice.Amount)
		require.False(t, firstCorrection.Items[1].Before)
		require.Equal(t, 124, firstCorrection.Items[1].UnitPrice.Amount)

		// store the first correction as an issued invoice, linked to
		// the original in the annual registry
		_, created, err := storage.AddIssuedInvoice(
			context.Background(),
			invoicedb.InvoiceMetadata{
				RefNo:          firstCorrection.Number,
				IssueDate:      firstCorrection.Issued,
				Checksum:       checksum.Sum256(firstContent).ToHex(),
				GenerationTime: firstCorrection.GenerationTime,
				CorrectionOf:   "FV 00/11/31",
			},
			firstCorrection,
			true,
		)
		require.NoError(t, err)
		require.True(t, created)

		// second correction: 124 -> 125, relative to the first
		// correction's state, not to the original
		secondCorrection, _, err := generate("125")
		require.NoError(t, err)
		require.NotNil(t, secondCorrection)
		require.Equal(t, "KOR/2/"+time.Now().Format("2006"), secondCorrection.Number)
		require.Len(t, secondCorrection.Items, 2)
		require.True(t, secondCorrection.Items[0].Before)
		require.Equal(t, 124, secondCorrection.Items[0].UnitPrice.Amount)
		require.False(t, secondCorrection.Items[1].Before)
		require.Equal(t, 125, secondCorrection.Items[1].UnitPrice.Amount)
	})
}
