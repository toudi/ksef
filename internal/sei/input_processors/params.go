package inputprocessors

import (
	"github.com/spf13/pflag"
)

type CSVConfig struct {
	Delimiter              string
	EncodingConversionFile string
}

type XLSXConfig struct {
	SheetName string
}

type InputProcessorConfig struct {
	CSV       CSVConfig
	XLSX      XLSXConfig
	Generator string
}

const (
	cfgKeyCSVDelimiter = "csv.delimiter"
	cfgKeyCSVEncoding  = "csv.encoding"
	cfgKeySheetName    = "xlsx.sheet"
	cfgKeyGenerator    = "generator"
)

// default values used when building an InputProcessorConfig without an
// explicit flag set (e.g. in tests or the new core/invoicedb import path).
const (
	defaultCSVDelimiter  = ","
	defaultCSVEncoding   = ""
	defaultXLSXSheetName = ""
	defaultGeneratorName = "fa-3_1.0"
)

func GeneratorFlags(flags *pflag.FlagSet) {
	flags.StringP(cfgKeyCSVDelimiter, "d", defaultCSVDelimiter, "łańcuch znaków rozdzielający pola (tylko dla CSV)")
	flags.StringP(cfgKeyCSVEncoding, "e", defaultCSVEncoding, "użyj pliku z konwersją znaków (tylko dla CSV)")
	flags.StringP(cfgKeySheetName, "s", defaultXLSXSheetName, "Nazwa skoroszytu do przetworzenia (tylko dla XLSX)")
	flags.StringP(cfgKeyGenerator, "g", defaultGeneratorName, "nazwa generatora")
}
