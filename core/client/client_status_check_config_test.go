package client

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStatusCheckerConfig_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		config  StatusCheckerConfig
		wantErr error
	}{
		{
			name:   "no UPO download needs no destination",
			config: StatusCheckerConfig{},
		},
		{
			name:   "UPO download with a destination is valid",
			config: StatusCheckerConfig{UPODownload: true, UPODestDir: "/tmp/upo"},
		},
		{
			name:    "UPO download without a destination is invalid",
			config:  StatusCheckerConfig{UPODownload: true},
			wantErr: errUPODestDirNotSet,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, tt.config.Validate(), tt.wantErr)
		})
	}
}
