package pinterest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/pkg/browser"
	"golang.org/x/oauth2"
)

// pinterestEndpoint is the official v5 OAuth endpoint. AuthStyleInHeader: the
// token endpoint requires HTTP Basic auth with the app credentials.
var pinterestEndpoint = oauth2.Endpoint{
	AuthURL:   "https://www.pinterest.com/oauth/",
	TokenURL:  "https://api.pinterest.com/v5/oauth/token",
	AuthStyle: oauth2.AuthStyleInHeader,
}

// DefaultScopes are the read-only scopes needed to list and read the user's own
// boards and pins.
var DefaultScopes = []string{"boards:read", "pins:read", "user_accounts:read"}

// OAuthLogin runs the authorization-code + PKCE flow against a temporary
// loopback HTTP server, opening the user's browser, and returns the token.
func OAuthLogin(ctx context.Context, clientID, clientSecret string) (*oauth2.Token, error) {
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("OAuth client ID and secret are required (create an app at developers.pinterest.com)")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port)

	conf := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     pinterestEndpoint,
		RedirectURL:  redirect,
		Scopes:       DefaultScopes,
	}
	verifier := oauth2.GenerateVerifier()
	state := randState()
	authURL := conf.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)

	type result struct {
		code string
		err  error
	}
	resCh := make(chan result, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><body style='font-family:sans-serif;background:#111;color:#eee;text-align:center;padding-top:80px'><h2>PinterestDL connected.</h2><p>You can close this window and return to the app.</p></body></html>")
		switch {
		case q.Get("error") != "":
			resCh <- result{err: fmt.Errorf("authorization failed: %s", q.Get("error"))}
		case q.Get("state") != state:
			resCh <- result{err: fmt.Errorf("state mismatch (possible CSRF)")}
		default:
			resCh <- result{code: q.Get("code")}
		}
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	if err := browser.OpenURL(authURL); err != nil {
		return nil, fmt.Errorf("open browser: %w", err)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-resCh:
		if res.err != nil {
			return nil, res.err
		}
		exCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return conf.Exchange(exCtx, res.code, oauth2.VerifierOption(verifier))
	case <-time.After(5 * time.Minute):
		return nil, fmt.Errorf("login timed out")
	}
}

func randState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
