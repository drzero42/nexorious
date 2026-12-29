package playstationstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// Adapter wraps a Client with a pre-configured NPSSO token and implements storefrontadapter.Adapter.
type Adapter struct {
	client     *Client
	npssoToken string
}

// NewAdapter returns a storefrontadapter.Adapter for PSN.
func NewAdapter(client *Client, npssoToken string) storefrontadapter.Adapter {
	return &Adapter{client: client, npssoToken: npssoToken}
}

func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	err := a.client.GetLibrary(ctx, a.npssoToken, batchSize, onBatch)
	if errors.Is(err, ErrInvalidNPSSOToken) || errors.Is(err, ErrPSNGraphQLSchemaChanged) {
		return fmt.Errorf("%w: %v", storefrontadapter.ErrCredentials, err)
	}
	return err
}

// GetOwnedExtras implements storefrontadapter.ExtraLister.
func (a *Adapter) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	extras, err := a.client.GetOwnedExtras(ctx, a.npssoToken)
	if errors.Is(err, ErrInvalidNPSSOToken) {
		return nil, fmt.Errorf("%w: %v", storefrontadapter.ErrCredentials, err)
	}
	return extras, err
}
