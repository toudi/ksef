package generators

import (
	"fmt"

	"ksef/internal/interfaces"
	"ksef/internal/sei/generators/fa_3_1"
)

// registry maps a generator id to a factory, not an instance: each lookup
// builds a fresh generator seeded with the factory defaults. A shared
// instance would leak commonData (accumulated by LineHandler from `common:`
// blocks and issuer/header sections) into unrelated sources and tests.
var registry map[string]func() interfaces.Generator

func registerGenerator(name string, factory func() interfaces.Generator) {
	if registry == nil {
		registry = make(map[string]func() interfaces.Generator)
	}

	registry[name] = factory
}

func Generator(id string) (interfaces.Generator, error) {
	factory, exists := registry[id]
	if !exists {
		return nil, fmt.Errorf("unknown generator: %s", id)
	}

	return factory(), nil
}

func init() {
	registerGenerator("fa-3_1.0", fa_3_1.GeneratorFactory)
}
