package annual

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGenerateCorrectionNumber(t *testing.T) {
	t.Parallel()

	t.Run("empty registry counts from one", func(t *testing.T) {
		t.Parallel()

		registry := &Registry{}
		number := registry.GenerateCorrectionNumber(
			"KOR/{count}/{year}-{month}",
			time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local),
		)
		require.Equal(t, "KOR/1/2026-03", number)
	})

	t.Run("counts corrections across invoices, per month within the year", func(t *testing.T) {
		t.Parallel()

		registry := &Registry{
			invoices: []*Invoice{
				{
					RefNo: "FV/1",
					Corrections: []*Invoice{
						{GenerationTime: time.Date(2026, 3, 1, 0, 0, 0, 0, time.Local)},
						{GenerationTime: time.Date(2026, 3, 2, 0, 0, 0, 0, time.Local)},
					},
				},
				{
					RefNo: "FV/2",
					Corrections: []*Invoice{
						{GenerationTime: time.Date(2026, 2, 1, 0, 0, 0, 0, time.Local)},
					},
				},
			},
		}
		number := registry.GenerateCorrectionNumber(
			"KOR/{count}/{count-month}/{year}-{month}",
			time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local),
		)
		require.Equal(t, "KOR/4/3/2026-03", number)
	})
}

func TestAddCorrection(t *testing.T) {
	t.Parallel()

	t.Run("appends a correction entry to the original invoice", func(t *testing.T) {
		t.Parallel()

		registry := &Registry{
			invoices: []*Invoice{{RefNo: "FV/1"}},
		}
		generationTime := time.Date(2026, 3, 15, 10, 0, 0, 0, time.Local)
		err := registry.AddCorrection("FV/1", "KOR/1/2026", "serialized", "abc123", generationTime)
		require.NoError(t, err)
		require.Len(t, registry.invoices[0].Corrections, 1)
		require.Equal(t, "KOR/1/2026", registry.invoices[0].Corrections[0].RefNo)
		require.Equal(t, "serialized", registry.invoices[0].Corrections[0].Contents)
		require.True(t, registry.invoices[0].Corrections[0].Correction)
	})

	t.Run("unknown original returns an error", func(t *testing.T) {
		t.Parallel()

		registry := &Registry{}
		err := registry.AddCorrection("FV/unknown", "KOR/1/2026", "serialized", "abc123", time.Now())
		require.Error(t, err)
	})
}
