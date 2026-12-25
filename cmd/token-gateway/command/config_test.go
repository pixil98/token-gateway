package command

import (
	"strings"
	"testing"
)

// lookupFrom works like os.LookupEnv over a fixed environment.
func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, found := env[name]
		return value, found
	}
}

func requiredEnv() map[string]string {
	return map[string]string{
		envUpstreamIssuer:  "https://test-upstream.invalid/",
		envUpstreamJWKSURL: "https://test-upstream.invalid/jwks/",
		envAudience:        "test-audience",
		envIssuer:          "http://test-gateway.invalid",
	}
}

func TestConfigFromEnv(t *testing.T) {
	cases := map[string]struct {
		env            map[string]string
		expectedErrors []string
		expectedListen string
		expectedKeys   string
		expectedTarget string
	}{
		"uses the defaults for what isn't set": {
			env:            requiredEnv(),
			expectedListen: defaultListenAddr,
			expectedKeys:   defaultKeysAddr,
			expectedTarget: defaultTargetURL,
		},
		"uses the addresses and target it's given": {
			env: func() map[string]string {
				env := requiredEnv()
				env[envListenAddr] = ":9081"
				env[envKeysAddr] = "127.0.0.1:9082"
				env[envTargetURL] = "http://127.0.0.1:9080"
				return env
			}(),
			expectedListen: ":9081",
			expectedKeys:   "127.0.0.1:9082",
			expectedTarget: "http://127.0.0.1:9080",
		},
		"reports every missing variable at once": {
			env:            map[string]string{},
			expectedErrors: []string{envUpstreamIssuer, envUpstreamJWKSURL, envAudience, envIssuer},
		},
		"refuses a target that isn't an absolute URL": {
			env: func() map[string]string {
				env := requiredEnv()
				env[envTargetURL] = "test-not-a-url"
				return env
			}(),
			expectedErrors: []string{envTargetURL},
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := configFromEnv(lookupFrom(test.env))
			if len(test.expectedErrors) > 0 {
				if err == nil {
					t.Fatal("expected an error; received none")
				}
				for _, expected := range test.expectedErrors {
					if !strings.Contains(err.Error(), expected) {
						t.Errorf("error: expected it to mention %s; received: %v", expected, err)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error; received: %v", err)
			}
			if cfg.listenAddr != test.expectedListen {
				t.Errorf("listen address: expected: %q; received: %q", test.expectedListen, cfg.listenAddr)
			}
			if cfg.keysAddr != test.expectedKeys {
				t.Errorf("keys address: expected: %q; received: %q", test.expectedKeys, cfg.keysAddr)
			}
			if cfg.target.String() != test.expectedTarget {
				t.Errorf("target: expected: %q; received: %q", test.expectedTarget, cfg.target)
			}
		})
	}
}
