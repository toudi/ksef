package client

import (
	"context"
	"testing"
	"time"

	"ksef/core/ksef"

	"github.com/stretchr/testify/require"
)

type fakeTokenProvider struct{ token string }

func (f fakeTokenProvider) GetAuthorizationToken(_ ...time.Duration) (string, error) {
	return f.token, nil
}

func TestInit(t *testing.T) {
	t.Run("injected token provider is used and memoized", func(t *testing.T) {
		t.Parallel()

		c, err := Init(
			context.Background(),
			nil,
			nil,
			nil,
			ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
			"",
			HTTPConfig{},
			WithTokenProvider(fakeTokenProvider{token: "fake-token"}),
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })

		// An injected provider means no concrete token manager is constructed.
		require.Equal(t, fakeTokenProvider{token: "fake-token"}, c.tokenProvider)

		authed := c.authenticatedHTTPClient()
		require.NotNil(t, authed)
		require.NotNil(t, authed.AuthTokenRetrieverFunc)

		token, err := authed.AuthTokenRetrieverFunc()
		require.NoError(t, err)
		require.Equal(t, "fake-token", token)

		// authenticatedHTTPClient is memoized.
		require.Same(t, authed, c.authenticatedHTTPClient())
	})

	t.Run("restore-only token manager is constructed without a provider", func(t *testing.T) {
		t.Parallel()

		c, err := Init(
			context.Background(),
			nil,
			nil,
			nil,
			ksef.KSeFGatewayConfig{APIBaseURL: "https://example.invalid"},
			"1234567890",
			HTTPConfig{},
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })

		require.NotNil(t, c.tokenProvider)
	})
}
