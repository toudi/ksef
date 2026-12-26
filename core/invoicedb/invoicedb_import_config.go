package invoicedb

import inputprocessors "ksef/internal/sei/input_processors"

// ImportConfig carries everything the import path needs to parse a source
// file (CSV / XLSX / YAML / JSON) and store the resulting invoices.
// It is a plain struct: the cmd layer translates viper into it, so neither
// core nor the SEI stack depends on viper.
type ImportConfig struct {
	Offline bool
	// Confirm gates the parsed-source (CSV / XLSX / YAML / JSON) import:
	// when false, the source is parsed but nothing is stored (dry run).
	// The XML path ignores it, mirroring the legacy behaviour.
	Confirm bool
	// InputProcessorConfig holds the SEI input-processor settings:
	// CSV delimiter and encoding-conversion file, XLSX sheet name,
	// and the generator name.
	InputProcessorConfig inputprocessors.InputProcessorConfig
}
