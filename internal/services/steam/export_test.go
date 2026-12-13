package steam

import (
	"time"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// NewAdapterForTests returns an Adapter with a custom rate-limit retry wait. Pass 0
// for instant retries to keep tests fast.
func NewAdapterForTests(client *Client, apiKey, steamID string, retryWait time.Duration) storefrontadapter.Adapter {
	return &Adapter{
		client:    client,
		apiKey:    apiKey,
		steamID:   steamID,
		retryWait: retryWait,
	}
}
