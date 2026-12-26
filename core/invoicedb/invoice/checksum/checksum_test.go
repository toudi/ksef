package checksum_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"ksef/core/invoicedb/invoice/checksum"
)

var (
	// sha256("") — a well-known fixed test vector.
	emptySHA256Hex    = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	emptySHA256URL    = "47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU="
	emptySHA256RawURL = "47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU"
	sha256Hex         = "28986796a80d864a0dd2c604779ab4eb8be5ad15bd020a2c342566741512c177"
	sha256URL         = "KJhnlqgNhkoN0sYEd5q064vlrRW9AgosNCVmdBUSwXc="
	sha256RawURL      = "KJhnlqgNhkoN0sYEd5q064vlrRW9AgosNCVmdBUSwXc"
	zeroRawURL        = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	zeroURL           = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
)

func mustSha256(t *testing.T, hexString string) checksum.Sha256 {
	t.Helper()
	bytes, err := hex.DecodeString(hexString)
	require.NoError(t, err)
	require.Len(t, bytes, 32)
	var checksum checksum.Sha256
	copy(checksum[:], bytes)
	return checksum
}

func mustHexBytes(t *testing.T, hexString string) []byte {
	t.Helper()
	bytes, err := hex.DecodeString(hexString)
	require.NoError(t, err)
	return bytes
}

func TestFromHexString(t *testing.T) {
	valid := mustSha256(t, emptySHA256Hex)
	second := mustSha256(t, sha256Hex)
	tests := []struct {
		name    string
		input   string
		want    checksum.Sha256
		wantErr error
	}{
		{"valid lowercase hex", emptySHA256Hex, valid, nil},
		{"valid uppercase hex", strings.ToUpper(emptySHA256Hex), valid, nil},
		{"valid mixed-case hex", "e3B0c44298fc1c149afbf4c8996FB92427ae41E4649b934ca495991b7852b855", valid, nil},
		{"second known vector", sha256Hex, second, nil},
		{"empty string", "", checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
		{"invalid hex characters", "zz" + strings.Repeat("0", 62), checksum.Sha256{}, checksum.ErrInvalidHexString},
		{"odd-length hex", emptySHA256Hex[:63], checksum.Sha256{}, checksum.ErrInvalidHexString},
		{"too short (16 bytes)", strings.Repeat("ab", 16), checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
		{"too long (64 bytes)", strings.Repeat("ab", 64), checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
		{"0x prefix", "0x" + emptySHA256Hex, checksum.Sha256{}, checksum.ErrInvalidHexString},
		{"surrounding whitespace", " " + emptySHA256Hex + " ", checksum.Sha256{}, checksum.ErrInvalidHexString},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := checksum.FromHexString(test.input)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func TestFromBytes(t *testing.T) {
	valid, err := hex.DecodeString(emptySHA256Hex)
	require.NoError(t, err)
	require.Len(t, valid, 32)
	var expected checksum.Sha256
	copy(expected[:], valid)
	longer := make([]byte, 33)
	copy(longer, valid)
	longer[32] = 0x42
	tests := []struct {
		name    string
		input   []byte
		want    checksum.Sha256
		wantErr error
	}{
		{"32-byte input", valid, expected, nil},
		{"empty input", []byte{}, checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
		{"31-byte input", valid[:31], checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
		{"33-byte input", longer, checksum.Sha256{}, checksum.ErrInvalidChecksumLength},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := checksum.FromBytes(test.input)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func TestFromBytesDoesNotRetainInput(t *testing.T) {
	input := make([]byte, 32)
	for i := range input {
		input[i] = byte(i)
	}

	checksumValue, err := checksum.FromBytes(input)
	require.NoError(t, err)
	input[0] = 0xff

	// mutating the source slice must not change the checksum
	require.Equal(t, byte(0), checksumValue[0])
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	for _, hexString := range []string{emptySHA256Hex, sha256Hex} {
		t.Run(hexString, func(t *testing.T) {
			t.Parallel()

			original := mustSha256(t, hexString)

			fromHex, err := checksum.FromHexString(original.ToHex())
			require.NoError(t, err)
			require.Equal(t, original, fromHex)

			fromBytes, err := checksum.FromBytes(mustHexBytes(t, hexString))
			require.NoError(t, err)
			require.Equal(t, original, fromBytes)
		})
	}

	t.Run("zero checksum", func(t *testing.T) {
		t.Parallel()

		original := checksum.Sha256{}

		fromHex, err := checksum.FromHexString(original.ToHex())
		require.NoError(t, err)
		require.Equal(t, original, fromHex)

		fromBytes, err := checksum.FromBytes(make([]byte, 32))
		require.NoError(t, err)
		require.Equal(t, original, fromBytes)
	})
}

func TestSum256(t *testing.T) {
	t.Parallel()

	binaryHex := "630dcd2966c4336691125448bbb25b4ff412a49c732db2c8abc1b8581bd710dd"
	tests := []struct {
		name    string
		content []byte
		want    string
	}{
		{"empty content", []byte{}, emptySHA256Hex},
		{"nil content", nil, emptySHA256Hex},
		{"known text vector", []byte("invoice-xml-content"), sha256Hex},
		{"binary content", ascendingBytes(), binaryHex},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := checksum.Sum256(test.content)
			require.Equal(t, test.want, got.ToHex())
		})
	}

	t.Run("binary content matches stdlib", func(t *testing.T) {
		t.Parallel()

		binary := ascendingBytes()
		require.Equal(t, stdlibSum256Hex(t, binary), checksum.Sum256(binary).ToHex())
	})
}

func ascendingBytes() []byte {
	binary := make([]byte, 32)
	for i := range binary {
		binary[i] = byte(i)
	}
	return binary
}

func stdlibSum256Hex(t *testing.T, content []byte) string {
	t.Helper()
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func TestToHex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input checksum.Sha256
		want  string
	}{
		{"known vector", mustSha256(t, emptySHA256Hex), emptySHA256Hex},
		{"second known vector", mustSha256(t, sha256Hex), sha256Hex},
		{"zero checksum", checksum.Sha256{}, strings.Repeat("0", 64)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, test.input.ToHex())
		})
	}
}

func TestToBase64URL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input checksum.Sha256
		want  string
	}{
		{"known vector", mustSha256(t, emptySHA256Hex), emptySHA256URL},
		{"second known vector", mustSha256(t, sha256Hex), sha256URL},
		{"zero checksum", checksum.Sha256{}, zeroURL},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, test.input.ToBase64URL())
		})
	}
}

func TestToBase64RawURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input checksum.Sha256
		want  string
	}{
		{"known vector", mustSha256(t, emptySHA256Hex), emptySHA256RawURL},
		{"second known vector", mustSha256(t, sha256Hex), sha256RawURL},
		{"zero checksum", checksum.Sha256{}, zeroRawURL},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, test.want, test.input.ToBase64RawURL())
		})
	}
}

func TestBase64FormatsDiffer(t *testing.T) {
	t.Parallel()

	c := mustSha256(t, sha256Hex)
	require.True(t, strings.HasSuffix(c.ToBase64URL(), "="))
	require.False(t, strings.HasSuffix(c.ToBase64RawURL(), "="))
	require.NotEqual(t, c.ToBase64URL(), c.ToBase64RawURL())
}
