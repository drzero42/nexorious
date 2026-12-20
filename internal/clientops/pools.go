package clientops

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/drzero42/nexorious/internal/cliclient"
)

// FindPoolsByRef returns every pool matching ref: a UUID is matched exactly; a
// name is matched case-insensitively (zero or more results). No cmd, no picker —
// callers own disambiguation.
func FindPoolsByRef(ctx context.Context, c *cliclient.Client, key, ref string) ([]cliclient.PoolListItem, error) {
	pools, err := c.ListPools(ctx, key)
	if err != nil {
		return nil, err
	}
	matches := matchPools(pools, ref)
	if len(matches) == 0 && LooksLikeUUID(ref) {
		return nil, fmt.Errorf("no pool with id %s", ref)
	}
	return matches, nil
}

// matchPools returns the pools ref names: the one with that id when ref is a
// UUID, else every pool with that name, case-insensitively.
func matchPools(pools []cliclient.PoolListItem, ref string) []cliclient.PoolListItem {
	byID := LooksLikeUUID(ref)
	var matches []cliclient.PoolListItem
	for i := range pools {
		if (byID && pools[i].ID == ref) || (!byID && strings.EqualFold(pools[i].Name, ref)) {
			matches = append(matches, pools[i])
		}
	}
	return matches
}

// SetPoolFacet adds the library's pool facet to params: an in_pool value for
// the pool each of refs names (a UUID or a case-insensitive name) and, with
// noPool, no_pool=true. The values OR together, as in the library's filter. A
// ref matching no pool is an error, and so is a name matching several, naming
// their ids; it never picks one.
func SetPoolFacet(ctx context.Context, c *cliclient.Client, key string, refs []string, noPool bool, params url.Values) error {
	if len(refs) > 0 {
		pools, err := c.ListPools(ctx, key)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			matches := matchPools(pools, ref)
			switch len(matches) {
			case 0:
				return fmt.Errorf("no pool matching %q", ref)
			case 1:
				params.Add("in_pool", matches[0].ID)
			default:
				ids := make([]string, len(matches))
				for i := range matches {
					ids[i] = matches[i].ID
				}
				return fmt.Errorf("%q matches %d pools; use one of these ids: %s", ref, len(matches), strings.Join(ids, ", "))
			}
		}
	}
	if noPool {
		params.Set("no_pool", "true")
	}
	return nil
}
