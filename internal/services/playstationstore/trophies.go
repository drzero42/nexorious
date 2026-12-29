package playstationstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/drzero42/nexorious/internal/logging"
)

// trophyBatchSize is the most title ids Sony's title → trophy-title mapping
// takes in one request; more is a 400.
const trophyBatchSize = 5

// maxTrophyFailuresInARow is how many trophy requests may fail one after
// another before the rest are not asked: an endpoint that has gone costs a
// few requests rather than one per trophyBatchSize titles.
const maxTrophyFailuresInARow = 3

// sonyUnknownTitleCode is the error code in the body of Sony's 404 to a
// trophy request naming a title id it does not know. Only a 404 carrying it
// means an unknown title; any other 404 is a failed request.
const sonyUnknownTitleCode = 2240525

// errTitleNotFound is Sony's answer to a trophy request naming a title id it
// does not know.
var errTitleNotFound = errors.New("psn: trophies: title not found")

// errTrophiesRateLimited is Sony's 429 to a trophy request. It is not
// storefrontadapter.ErrRateLimited, which fails the sync: a rate-limited
// trophy request only stops the trophy requests.
var errTrophiesRateLimited = errors.New("psn: trophies: rate limited")

// errTrophiesRefused is Sony's 401 or 403 to a trophy request: the access
// token will not be accepted for the rest of the sync either.
var errTrophiesRefused = errors.New("psn: trophies: access refused")

// trophyCount is a title's trophy progress: trophies of every grade,
// platinum included, over all of the title's trophy lists.
type trophyCount struct {
	earned, defined int
}

type trophyGrades struct {
	Bronze   int `json:"bronze"`
	Silver   int `json:"silver"`
	Gold     int `json:"gold"`
	Platinum int `json:"platinum"`
}

func (g trophyGrades) total() int { return g.Bronze + g.Silver + g.Gold + g.Platinum }

type titleTrophiesResponse struct {
	Titles []struct {
		NpTitleID    string `json:"npTitleId"`
		TrophyTitles []struct {
			EarnedTrophies  trophyGrades `json:"earnedTrophies"`
			DefinedTrophies trophyGrades `json:"definedTrophies"`
		} `json:"trophyTitles"`
	} `json:"titles"`
}

// fetchTrophyCounts returns the trophy progress of each title in titleIDs
// the player has earned a trophy in. Sony's summary of a trophy list already
// counts its DLC groups. A title with no trophy list, or none earned, is
// left out, as is every title of a request that fails: trophies never fail
// a sync. The rest are not asked once Sony rate-limits a request or refuses
// the access token, or after maxTrophyFailuresInARow failed requests.
func (c *Client) fetchTrophyCounts(ctx context.Context, accessToken string, titleIDs []string) map[string]trophyCount {
	result := make(map[string]trophyCount)
	failed, inARow := 0, 0
	var firstErr error
	for i := 0; i < len(titleIDs); i += trophyBatchSize {
		err := c.addTrophyCounts(ctx, accessToken, titleIDs[i:min(i+trophyBatchSize, len(titleIDs))], result)
		if err == nil {
			inARow = 0
			continue
		}
		failed++
		inARow++
		if firstErr == nil {
			firstErr = err
		}
		if errors.Is(err, errTrophiesRateLimited) || errors.Is(err, errTrophiesRefused) ||
			inARow >= maxTrophyFailuresInARow || ctx.Err() != nil {
			break
		}
	}
	if firstErr != nil {
		slog.WarnContext(ctx, "psn: trophy progress incomplete, the titles it misses keep their stored counts",
			logging.KeySource, psnSource,
			"failed_requests", failed, "titles_with_trophies", len(result),
			logging.KeyErr, firstErr, logging.Cat(logging.CategoryExternalAPI))
	}
	return result
}

// addTrophyCounts adds the trophy progress of titleIDs to result. Sony
// answers a request naming one title id it does not know with a 404 for the
// whole request, so a 404 is asked again one title at a time; an unknown
// title on its own has no progress and is no error.
func (c *Client) addTrophyCounts(ctx context.Context, accessToken string, titleIDs []string, result map[string]trophyCount) error {
	body, err := c.fetchTitleTrophies(ctx, accessToken, titleIDs)
	if errors.Is(err, errTitleNotFound) {
		if len(titleIDs) == 1 {
			return nil
		}
		for _, id := range titleIDs {
			if err := c.addTrophyCounts(ctx, accessToken, []string{id}, result); err != nil {
				return err
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	for _, t := range body.Titles {
		var count trophyCount
		for _, list := range t.TrophyTitles {
			count.earned += list.EarnedTrophies.total()
			count.defined += list.DefinedTrophies.total()
		}
		if count.earned > 0 {
			result[t.NpTitleID] = count
		}
	}
	return nil
}

// fetchTitleTrophies asks Sony for the trophy lists of up to trophyBatchSize
// titles.
func (c *Client) fetchTitleTrophies(ctx context.Context, accessToken string, titleIDs []string) (*titleTrophiesResponse, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	u := fmt.Sprintf("%s/api/trophy/v1/users/me/titles/trophyTitles?npTitleIds=%s",
		c.gamelistURL, url.QueryEscape(strings.Join(titleIDs, ",")))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("psn: trophies request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("psn: trophies fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNotFound:
		var sonyErr struct {
			Error struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&sonyErr) == nil && sonyErr.Error.Code == sonyUnknownTitleCode {
			return nil, errTitleNotFound
		}
		return nil, fmt.Errorf("psn: trophies HTTP %d", resp.StatusCode)
	case http.StatusTooManyRequests:
		return nil, errTrophiesRateLimited
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("%w: HTTP %d", errTrophiesRefused, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("psn: trophies HTTP %d", resp.StatusCode)
	}
	var body titleTrophiesResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("psn: trophies decode: %w", err)
	}
	return &body, nil
}
