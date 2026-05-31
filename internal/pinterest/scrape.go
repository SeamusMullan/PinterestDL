package pinterest

import (
	"context"
	"fmt"
	"net/url"

	"github.com/tidwall/gjson"
)

// PinHandler receives each batch of pins as they are discovered, so the engine
// can start downloading before enumeration finishes.
type PinHandler func(pins []Pin)

// BoardLogger is an optional callback used by ScrapeProfile to report progress.
type BoardLogger func(board string)

// ScrapeBoard resolves a board by username/slug and streams all of its pins.
// limit <= 0 means no limit.
func (c *Client) ScrapeBoard(ctx context.Context, username, slug string, limit int, handle PinHandler) error {
	id, err := c.BoardID(ctx, username, slug)
	if err != nil {
		return err
	}
	sourceURL := fmt.Sprintf("/%s/%s/", username, slug)
	return c.feed(ctx, "BoardFeedResource", sourceURL, map[string]any{
		"board_id":  id,
		"page_size": 25,
	}, limit, handle)
}

// BoardID looks up a board's numeric id.
func (c *Client) BoardID(ctx context.Context, username, slug string) (string, error) {
	body, err := c.resource(ctx, "BoardResource", fmt.Sprintf("/%s/%s/", username, slug), map[string]any{
		"username":      username,
		"slug":          slug,
		"field_set_key": "detailed",
	})
	if err != nil {
		return "", err
	}
	id := gjson.GetBytes(body, "resource_response.data.id").String()
	if id == "" {
		return "", fmt.Errorf("could not resolve board %s/%s (private or not found)", username, slug)
	}
	return id, nil
}

// ScrapeProfile enumerates every board a user has and streams their pins.
func (c *Client) ScrapeProfile(ctx context.Context, username string, limit int, handle PinHandler, onBoard BoardLogger) error {
	boards, err := c.UserBoards(ctx, username)
	if err != nil {
		return err
	}
	if len(boards) == 0 {
		return fmt.Errorf("no boards found for %s", username)
	}
	var firstErr error
	for _, b := range boards {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if onBoard != nil {
			onBoard(b.Name)
		}
		source := b.URL
		if source == "" {
			source = fmt.Sprintf("/%s/%s/", username, b.Slug)
		}
		err := c.feed(ctx, "BoardFeedResource", source, map[string]any{
			"board_id":  b.ID,
			"page_size": 25,
		}, limit, handle)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// UserBoards lists all of a user's boards, following bookmark pagination.
func (c *Client) UserBoards(ctx context.Context, username string) ([]Board, error) {
	var boards []Board
	bookmark := ""
	for {
		if ctx.Err() != nil {
			return boards, ctx.Err()
		}
		opts := map[string]any{
			"username":       username,
			"sort":           "alphabetical",
			"field_set_key":  "profile_grid_item",
			"filter_stories": false,
			"page_size":      50,
		}
		if bookmark != "" {
			opts["bookmarks"] = []string{bookmark}
		}
		body, err := c.resource(ctx, "BoardsResource", fmt.Sprintf("/%s/_saved/", username), opts)
		if err != nil {
			return boards, err
		}
		root := gjson.ParseBytes(body)
		before := len(boards)
		root.Get("resource_response.data").ForEach(func(_, v gjson.Result) bool {
			id := v.Get("id").String()
			if id == "" {
				return true
			}
			boards = append(boards, Board{
				ID:       id,
				Name:     v.Get("name").String(),
				Slug:     v.Get("slug").String(),
				URL:      v.Get("url").String(),
				Owner:    username,
				PinCount: int(v.Get("pin_count").Int()),
			})
			return true
		})
		bookmark = root.Get("resource_response.bookmark").String()
		if bookmark == "" || bookmark == "-end-" || len(boards) == before {
			return boards, nil
		}
	}
}

// ScrapePin downloads a single pin by id.
func (c *Client) ScrapePin(ctx context.Context, pinID string, handle PinHandler) error {
	body, err := c.resource(ctx, "PinResource", "/pin/"+pinID+"/", map[string]any{
		"id":            pinID,
		"field_set_key": "detailed",
	})
	if err != nil {
		return err
	}
	pins := pinsFromResource(gjson.ParseBytes(body))
	if len(pins) == 0 {
		return fmt.Errorf("no downloadable media for pin %s", pinID)
	}
	handle(pins)
	return nil
}

// ScrapeSearch downloads pins matching a search query.
func (c *Client) ScrapeSearch(ctx context.Context, query string, limit int, handle PinHandler) error {
	sourceURL := "/search/pins/?q=" + url.QueryEscape(query) + "&rs=typed"
	return c.feed(ctx, "BaseSearchResource", sourceURL, map[string]any{
		"query":     query,
		"scope":     "pins",
		"page_size": 25,
	}, limit, handle)
}

// feed drives a bookmark-paginated resource until exhausted, the limit is hit,
// or the context is canceled.
func (c *Client) feed(ctx context.Context, resource, sourceURL string, baseOpts map[string]any, limit int, handle PinHandler) error {
	bookmark := ""
	total := 0
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		opts := make(map[string]any, len(baseOpts)+1)
		for k, v := range baseOpts {
			opts[k] = v
		}
		if bookmark != "" {
			opts["bookmarks"] = []string{bookmark}
		}

		body, err := c.resource(ctx, resource, sourceURL, opts)
		if err != nil {
			return err
		}
		root := gjson.ParseBytes(body)
		pins := pinsFromResource(root)
		if limit > 0 && total+len(pins) > limit {
			pins = pins[:limit-total]
		}
		if len(pins) > 0 {
			handle(pins)
			total += len(pins)
		}

		bookmark = root.Get("resource_response.bookmark").String()
		if bookmark == "" || bookmark == "-end-" {
			return nil
		}
		if limit > 0 && total >= limit {
			return nil
		}
		if len(pins) == 0 {
			// Defensive: bookmark advanced but no pins parsed. Stop to avoid loop.
			return nil
		}
	}
}
