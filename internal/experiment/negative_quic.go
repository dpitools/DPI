package experiment

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// RFC 9001 section 5.2: QUIC v1 initial_secret = HKDF-Extract(initial_salt, DCID).
// This secret is publicly derivable and is not a user's TLS session secret.
func quicInitialSecret(dcid []byte) []byte {
	salt, _ := hex.DecodeString("38762cf7f55934b34d179ae6a4c80cadccbb7f0a")
	mac := hmac.New(sha256.New, salt)
	mac.Write(dcid)
	return mac.Sum(nil)
}
func negativeQUIC() map[string]any {
	a := quicInitialSecret([]byte{1, 2, 3, 4, 5, 6, 7, 8})
	b := quicInitialSecret([]byte{1, 2, 3, 4, 5, 6, 7, 9})
	return negativeResult("QUIC Initial/DCID manipulation claim", "QUIC v1 initial-secret derivation changes when the DCID changes. Replacing a DCID alone does not preserve valid encrypted Initial data or disable inspection.", !bytes.Equal(a, b))
}
