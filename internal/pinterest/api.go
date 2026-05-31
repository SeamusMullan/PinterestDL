package pinterest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/tidwall/gjson"
	"golang.org/x/oauth2"
)

const apiBase = "https://api.pinterest.com/v5"

// APIClient calls the official Pinterest v5 REST API on behalf of a logged-in
// user. It only exposes that user's own boards and pins.
type APIClient struct {
	http *http.Client
}

// NewAPIClient builds an authenticated v5 client from a token. The http.Client
// auto-refreshes the token as needed.
func NewAPIClient(ctx context.Context, clientID, clientSecret string, tok *oauth2.Token) *APIClient {
	conf := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     pinterestEndpoint,
	}
	return &APIClient{http: conf.Client(ctx, tok)}
}

func (a *APIClient) get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	u := apiBase + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitError{RetryAfter: parseRetryAfter(resp)}
	}
	if resp.StatusCode != http.StatusOK {
		return body, fmt.Errorf("api %s: HTTP %d", path, resp.StatusCode)
	}
	return body, nil
}

// MyBoards lists the authenticated user's boards.
func (a *APIClient) MyBoards(ctx context.Context) ([]Board, error) {
	var boards []Board
	bookmark := ""
	for {
		q := url.Values{}
		q.Set("page_size", "100")
		if bookmark != "" {
			q.Set("bookmark", bookmark)
		}
		body, err := a.get(ctx, "/boards", q)
		if err != nil {
			return boards, err
		}
		root := gjson.ParseBytes(body)
		root.Get("items").ForEach(func(_, v gjson.Result) bool {
			id := v.Get("id").String()
			if id == "" {
				return true
			}
			boards = append(boards, Board{
				ID:       id,
				Name:     v.Get("name").String(),
				PinCount: int(v.Get("pin_count").Int()),
			})
			return true
		})
		bookmark = root.Get("bookmark").String()
		if bookmark == "" {
			return boards, nil
		}
	}
}

// BoardPins streams pins from one of the user's boards.
func (a *APIClient) BoardPins(ctx context.Context, boardID string, handle PinHandler) error {
	bookmark := ""
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		q := url.Values{}
		q.Set("page_size", "100")
		if bookmark != "" {
			q.Set("bookmark", bookmark)
		}
		body, err := a.get(ctx, "/boards/"+boardID+"/pins", q)
		if err != nil {
			return err
		}
		root := gjson.ParseBytes(body)
		var pins []Pin
		root.Get("items").ForEach(func(_, v gjson.Result) bool {
			if p, ok := pinFromAPINode(v); ok {
				pins = append(pins, p)
			}
			return true
		})
		if len(pins) > 0 {
			handle(pins)
		}
		bookmark = root.Get("bookmark").String()
		if bookmark == "" {
			return nil
		}
	}
}

// pinFromAPINode parses a v5 pin object. The v5 media shape differs from the
// internal API: images are under media.images, carousels under media.items.
func pinFromAPINode(v gjson.Result) (Pin, bool) {
	id := v.Get("id").String()
	if id == "" {
		return Pin{}, false
	}
	p := Pin{
		ID:            id,
		Title:         v.Get("title").String(),
		Description:   v.Get("description").String(),
		Link:          v.Get("link").String(),
		BoardName:     v.Get("board_id").String(),
		DominantColor: v.Get("dominant_color").String(),
	}
	if imgs := v.Get("media.images"); imgs.Exists() {
		if m, thumb := bestImage(imgs); m.URL != "" {
			p.Media = append(p.Media, m)
			p.Thumb = thumb
		}
	}
	v.Get("media.items").ForEach(func(_, it gjson.Result) bool {
		if m, _ := bestImage(it.Get("images")); m.URL != "" {
			p.Media = append(p.Media, m)
		}
		return true
	})
	if len(p.Media) == 0 {
		return Pin{}, false
	}
	if p.Thumb == "" {
		p.Thumb = p.Media[0].URL
	}
	return p, true
}
