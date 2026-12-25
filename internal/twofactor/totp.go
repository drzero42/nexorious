package twofactor

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238's default, the one every authenticator app supports; HMAC does not need collision resistance
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	// step is how long one Authenticator code is current.
	step = 30 * time.Second
	// secretLen is the secret's length in bytes: the 160 bits RFC 4226
	// recommends.
	secretLen = 20
	issuer    = "Nexorious"
)

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func stepAt(t time.Time) int64 { return t.Unix() / int64(step/time.Second) }

// CodeAt returns the Authenticator code of a base32 secret at t: RFC 6238 with
// its defaults, SHA-1, 6 digits and 30-second steps.
func CodeAt(secret string, t time.Time) (string, error) {
	key, err := secretEncoding.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("twofactor: decode secret: %w", err)
	}
	mac := hmac.New(sha1.New, key)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(stepAt(t))) //nolint:gosec // a step since 1970 is never negative
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000), nil
}

// matchStep returns the step whose code is code, out of the current one, the
// previous and the next, when it is later than lastUsed.
func matchStep(secret, code string, now time.Time, lastUsed int64) (n int64, ok bool, err error) {
	for _, t := range []time.Time{now.Add(-step), now, now.Add(step)} {
		want, err := CodeAt(secret, t)
		if err != nil {
			return 0, false, err
		}
		if n := stepAt(t); n > lastUsed && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return n, true, nil
		}
	}
	return 0, false, nil
}

// setupURI is what the QR code holds, in the format authenticator apps read.
func setupURI(username, secret string) string {
	u := url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     "/" + issuer + ":" + username,
		RawQuery: url.Values{"secret": {secret}, "issuer": {issuer}}.Encode(),
	}
	return u.String()
}
