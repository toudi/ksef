package monthly

// checksumIndex maps an invoice checksum to the position of the invoice in
// state.Invoices. It is the only place that owns that map: the Add*/Get*/
// Update paths go through its methods instead of touching the map directly.
type checksumIndex struct {
	state      *state
	byChecksum map[string]int
}

func newChecksumIndex(state *state) checksumIndex {
	return checksumIndex{
		state:      state,
		byChecksum: make(map[string]int),
	}
}

// lookup returns the invoice stored under checksum, or false if the index
// has no such entry or the recorded position is out of range.
func (idx *checksumIndex) lookup(checksum string) (*Invoice, bool) {
	index, exists := idx.byChecksum[checksum]
	if !exists || index < 0 || index >= len(idx.state.Invoices) {
		return nil, false
	}
	return idx.state.Invoices[index], true
}

// add records invoice in the index. The invoice must have just
// been appended to state.Invoices.
func (idx *checksumIndex) add(invoice *Invoice) {
	idx.byChecksum[invoice.Checksum] = len(idx.state.Invoices) - 1
}

// rebuild (re)builds the index from state.Invoices.
func (idx *checksumIndex) rebuild() {
	for index, invoice := range idx.state.Invoices {
		idx.byChecksum[invoice.Checksum] = index
	}
}

// ordNums tracks the last assigned ordinal number per invoice type.
type ordNums struct {
	counts map[InvoiceType]int
}

func newOrdNums() ordNums {
	return ordNums{counts: make(map[InvoiceType]int)}
}

// next increments the counter for invoiceType and returns the new value.
func (o *ordNums) next(invoiceType InvoiceType) int {
	o.counts[invoiceType]++
	return o.counts[invoiceType]
}

// restore replaces the counters with the persisted values.
func (o *ordNums) restore(saved OrdNums) {
	o.counts = saved.ToMap()
}

// snapshot returns the counters in the persisted form.
func (o *ordNums) snapshot() OrdNums {
	return ordNumsToSlice(o.counts)
}

// reindex moves the index entry for target from oldChecksum to newChecksum,
// keeping the invoice at its current position.
func (idx *checksumIndex) reindex(
	oldChecksum, newChecksum string,
	target *Invoice,
) {
	delete(idx.byChecksum, oldChecksum)
	for index, candidate := range idx.state.Invoices {
		if candidate == target {
			idx.byChecksum[newChecksum] = index
			break
		}
	}
}
