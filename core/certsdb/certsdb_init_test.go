package certsdb

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	tests := []struct {
		name    string
		env     string
		wantErr error
		wantEnv string
	}{
		// An empty gateway id would match no certificate and silently
		// degrade to the "*" authentication sentinel (which then becomes
		// a bogus filename).
		{"empty environment is rejected", "", ErrEnvironmentRequired, ""},
		{"environment is stored", "demo", nil, "demo"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			db, err := Init(test.env, nil, nil)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				require.Nil(t, db)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.wantEnv, db.env)
		})
	}
}
