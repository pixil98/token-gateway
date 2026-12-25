package command

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/pixil98/token-gateway/internal/gateway"
)

// The environment variables token-gateway reads.
const (
	// The issuer the Authentik tokens must carry. Required.
	envUpstreamIssuer = "UPSTREAM_ISSUER"
	// Where Authentik publishes the keys it signs those tokens with. Required.
	envUpstreamJWKSURL = "UPSTREAM_JWKS_URL"
	// The audience the Authentik tokens must carry. Required.
	envAudience = "AUDIENCE"
	// The issuer of the tokens the gateway signs, as the service behind it is
	// told to expect. Required.
	envIssuer = "ISSUER"
	// Where services call the gateway.
	envListenAddr = "LISTEN_ADDR"
	// Where the service behind the gateway reads its public key. XWiki only
	// takes keys over plain HTTP from a loopback address.
	envKeysAddr = "KEYS_ADDR"
	// The service behind the gateway.
	envTargetURL = "TARGET_URL"
)

// Defaults for running in the pod of the service behind the gateway.
const (
	defaultListenAddr = ":8081"
	defaultKeysAddr   = "127.0.0.1:8082"
	defaultTargetURL  = "http://127.0.0.1:8080"
)

// config is token-gateway's settings.
type config struct {
	gateway         gateway.Config
	upstreamJWKSURL string
	listenAddr      string
	keysAddr        string
	target          *url.URL
}

// configFromEnv reads the settings with lookup, which works like
// os.LookupEnv, and reports every problem at once.
func configFromEnv(lookup func(string) (string, bool)) (config, error) {
	var errs []error
	required := func(name string) string {
		value, _ := lookup(name)
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is not set", name))
		}
		return value
	}
	optional := func(name, fallback string) string {
		if value, found := lookup(name); found && value != "" {
			return value
		}
		return fallback
	}

	cfg := config{
		gateway: gateway.Config{
			UpstreamIssuer: required(envUpstreamIssuer),
			Audience:       required(envAudience),
			Issuer:         required(envIssuer),
		},
		upstreamJWKSURL: required(envUpstreamJWKSURL),
		listenAddr:      optional(envListenAddr, defaultListenAddr),
		keysAddr:        optional(envKeysAddr, defaultKeysAddr),
	}
	targetURL := optional(envTargetURL, defaultTargetURL)
	target, err := url.Parse(targetURL)
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%s: %w", envTargetURL, err))
	case !target.IsAbs() || target.Host == "":
		errs = append(errs, fmt.Errorf("%s: %q is not an absolute URL", envTargetURL, targetURL))
	default:
		cfg.target = target
	}

	if err := errors.Join(errs...); err != nil {
		return config{}, err
	}
	return cfg, nil
}
