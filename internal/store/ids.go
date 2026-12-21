package store

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// idLength is the number of characters in a share identifier.
const idLength = 8

// idAlphabet is the base62 alphabet used for share identifiers.
const idAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// idAlphabetLen is rand.Int's bound for uniform draws over idAlphabet.
var idAlphabetLen = big.NewInt(int64(len(idAlphabet)))

// newID returns a random 8-character base62 identifier drawn from crypto/rand.
// Primary-key collisions are handled by the caller through insert retries.
func newID() (string, error) {
	out := make([]byte, idLength)
	for i := range out {
		n, err := rand.Int(rand.Reader, idAlphabetLen)
		if err != nil {
			return "", fmt.Errorf("generate share id: %w", err)
		}
		out[i] = idAlphabet[n.Int64()]
	}
	return string(out), nil
}
