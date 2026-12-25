package gateway

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

const (
	headerAuthorization   = "Authorization"
	headerWWWAuthenticate = "WWW-Authenticate"
	bearerScheme          = "Bearer"

	// RFC 6750 section 3: no error code when the request has no token.
	challengeMissing = bearerScheme
	challengeInvalid = bearerScheme + ` error="invalid_token"`

	claimIssuer = "iss"

	jwtHeaderType  = "typ"
	jwtHeaderKeyID = "kid"
	// RFC 9068 section 2.1.
	typeAccessToken = "at+jwt"

	logKeyMethod = "method"
	logKeyPath   = "path"
	logKeyError  = "error"
)

// Authentik signs with RS256 unless a provider is set to use an EC key.
var upstreamMethods = []string{jwt.SigningMethodRS256.Alg()}

var errNoSubject = errors.New("token has no subject")

// Config is what a Handler checks tokens against, and the issuer it signs
// its own tokens as.
type Config struct {
	// UpstreamIssuer is the issuer the Authentik tokens must carry.
	UpstreamIssuer string
	// Audience is the audience the Authentik tokens must carry. The new
	// token keeps it.
	Audience string
	// Issuer is the issuer of the tokens the gateway signs, as the service
	// behind it is told to expect.
	Issuer string
}

// Validate reports every empty field.
func (c Config) Validate() error {
	var errs []error
	if c.UpstreamIssuer == "" {
		errs = append(errs, errors.New("upstream issuer is empty"))
	}
	if c.Audience == "" {
		errs = append(errs, errors.New("audience is empty"))
	}
	if c.Issuer == "" {
		errs = append(errs, errors.New("issuer is empty"))
	}
	return errors.Join(errs...)
}

// Handler checks each request's Authentik token and passes the request on
// to the target with a token of its own. It refuses a request without a
// valid token with 401, and never passes it on.
type Handler struct {
	upstreamKeys  jwt.Keyfunc
	parserOptions []jwt.ParserOption
	issuer        string
	key           *SigningKey
	proxy         *httputil.ReverseProxy
}

// NewHandler returns a Handler that checks tokens against cfg and Authentik's
// keys, signs with key, and passes requests on to target.
func NewHandler(cfg Config, upstreamKeys jwt.Keyfunc, key *SigningKey, target *url.URL) (*Handler, error) {
	errs := []error{cfg.Validate()}
	if upstreamKeys == nil {
		errs = append(errs, errors.New("upstreamKeys is nil"))
	}
	if key == nil {
		errs = append(errs, errors.New("key is nil"))
	}
	if target == nil {
		errs = append(errs, errors.New("target is nil"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return &Handler{
		upstreamKeys: upstreamKeys,
		parserOptions: []jwt.ParserOption{
			jwt.WithValidMethods(upstreamMethods),
			jwt.WithIssuer(cfg.UpstreamIssuer),
			jwt.WithAudience(cfg.Audience),
			jwt.WithExpirationRequired(),
			// Keeps numeric claims as they were written.
			jwt.WithJSONNumber(),
		},
		issuer: cfg.Issuer,
		key:    key,
		proxy: &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(target)
				// XWiki builds the links in its answers from the host, so they
				// point back through the gateway.
				r.Out.Host = r.In.Host
			},
		},
	}, nil
}

// ServeHTTP passes the request on with the gateway's token, or refuses it.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, found := bearerToken(r)
	if !found {
		w.Header().Set(headerWWWAuthenticate, challengeMissing)
		http.Error(w, "missing bearer token", http.StatusUnauthorized)
		return
	}
	token, err := h.reissue(raw)
	if err != nil {
		slog.Info("refused a token", logKeyMethod, r.Method, logKeyPath, r.URL.Path, logKeyError, err)
		w.Header().Set(headerWWWAuthenticate, challengeInvalid)
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}
	r.Header.Set(headerAuthorization, bearerScheme+" "+token)
	h.proxy.ServeHTTP(w, r)
}

// reissue checks an Authentik token and returns a token with the same
// claims, signed by the gateway, marked as an access token, with the gateway
// as its issuer. The expiry stays the same.
func (h *Handler) reissue(raw string) (string, error) {
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(raw, claims, h.upstreamKeys, h.parserOptions...); err != nil {
		return "", err
	}
	// XWiki identifies the user by issuer and subject.
	if subject, err := claims.GetSubject(); err != nil || subject == "" {
		return "", errors.Join(errNoSubject, err)
	}
	claims[claimIssuer] = h.issuer

	token := jwt.NewWithClaims(signingMethod, claims)
	token.Header[jwtHeaderType] = typeAccessToken
	token.Header[jwtHeaderKeyID] = h.key.id
	signed, err := token.SignedString(h.key.private)
	if err != nil {
		return "", fmt.Errorf("signing: %w", err)
	}
	return signed, nil
}

// bearerToken returns the token of an Authorization header that uses the
// Bearer scheme, which is case-insensitive.
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get(headerAuthorization), " ")
	if !found || !strings.EqualFold(scheme, bearerScheme) {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}
