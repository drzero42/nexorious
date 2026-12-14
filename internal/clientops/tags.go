package clientops

import (
	"context"
	"fmt"
	"strings"

	"github.com/drzero42/nexorious/internal/cliclient"
)

// ResolveTagRef resolves a tag by id (UUID) or name (case-insensitive). There
// is no single-tag GET endpoint, so it matches against the tag list.
func ResolveTagRef(ctx context.Context, c *cliclient.Client, key, ref string) (*cliclient.Tag, error) {
	tags, err := c.ListTags(ctx, key)
	if err != nil {
		return nil, err
	}
	byID := LooksLikeUUID(ref)
	for i := range tags {
		if (byID && tags[i].ID == ref) || (!byID && strings.EqualFold(tags[i].Name, ref)) {
			return &tags[i], nil
		}
	}
	if byID {
		return nil, fmt.Errorf("no tag with id %s", ref)
	}
	return nil, fmt.Errorf("no tag named %q", ref)
}
