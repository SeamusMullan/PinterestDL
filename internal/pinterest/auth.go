package pinterest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"math/big"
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

const (
	// callbackPort is fixed so RedirectURI is stable and can be registered in
	// the Pinterest app dashboard, which requires an exact redirect-URI match.
	callbackPort = 8973

	// RedirectURI is the HTTPS loopback URL the user must add as a redirect URI
	// in their Pinterest app at developers.pinterest.com. Pinterest rejects
	// non-HTTPS redirect URIs, so the local callback server is served over TLS
	// with a self-signed certificate. Keep the port in sync with callbackPort.
	RedirectURI = "https://localhost:8973/callback"
)

// DefaultScopes are the read-only scopes needed to list and read the user's own
// boards and pins.
var DefaultScopes = []string{"boards:read", "pins:read", "user_accounts:read"}

// OAuthLogin runs the authorization-code + PKCE flow against a temporary
// loopback HTTP server, opening the user's browser, and returns the token.
func OAuthLogin(ctx context.Context, clientID, clientSecret string) (*oauth2.Token, error) {
	if clientID == "" || clientSecret == "" {
		return nil, fmt.Errorf("OAuth client ID and secret are required (create an app at developers.pinterest.com)")
	}
	cert, err := selfSignedCert()
	if err != nil {
		return nil, fmt.Errorf("generate TLS cert: %w", err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", callbackPort))
	if err != nil {
		return nil, fmt.Errorf("listen on %d (close any other app using it): %w", callbackPort, err)
	}
	defer ln.Close()

	conf := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     pinterestEndpoint,
		RedirectURL:  RedirectURI,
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
	srv := &http.Server{
		Handler:   mux,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
	}
	// Empty cert/key paths => use the in-memory certificate from TLSConfig.
	go srv.ServeTLS(ln, "", "")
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

// selfSignedCert builds an in-memory TLS certificate valid for the loopback
// callback host. Pinterest requires an HTTPS redirect URI; the browser will
// show a one-time "not trusted" warning the user must accept to complete login.
func selfSignedCert() (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{"PinterestDL"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, nil
}
