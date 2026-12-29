package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
)

// Sign returns an HMAC-SHA256 of msg under a key derived from the encryption
// key for purpose, so a signature made for one purpose never verifies for
// another.
func (e *Encrypter) Sign(purpose string, msg []byte) []byte {
	return mac(mac(e.key[:], []byte("sign:"+purpose)), msg)
}

// Verify reports whether sig is Sign's for the same purpose and msg.
func (e *Encrypter) Verify(purpose string, msg, sig []byte) bool {
	return hmac.Equal(sig, e.Sign(purpose, msg))
}

func mac(key, msg []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return h.Sum(nil)
}
