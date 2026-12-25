# token-gateway

Lets services call a service that only accepts RFC 9068 access tokens, such
as XWiki, with Authentik access tokens.

RFC 9068 says a resource server must check that a JWT access token's header
has `typ: at+jwt`, so it can't mistake an ID token for an access token.
XWiki's OIDC authenticator (2.32.0) does that check. Authentik (2026.11.1)
marks its access tokens `typ: JWT` and has no setting to change it
([goauthentik/authentik#22070](https://github.com/goauthentik/authentik/issues/22070)),
so XWiki refuses them.

The gateway runs as a sidecar in the service's pod. For each request, it:

1. checks the Authentik token: signed with one of the provider's keys
   (RS256), the expected issuer and audience, an expiry that hasn't passed,
   and a subject
2. copies its claims into a new token marked `at+jwt`, with the same expiry
   and the gateway as its issuer, signed with an ES256 key the gateway makes
   when it starts and keeps only in memory
3. passes the request on to the service with the new token

The service reads the gateway's public key from a loopback address that only
the pod can reach. A request without a valid token gets a 401 with a
plain-text body and never reaches the service.

Once Authentik can send `at+jwt`, the service can take Authentik's tokens
directly and the gateway can go.

## Settings

All from the environment.

| Variable | Default | What |
|---|---|---|
| `UPSTREAM_ISSUER` | required | The issuer the Authentik tokens must carry, such as `https://auth.example.com/application/o/<provider>/` |
| `UPSTREAM_JWKS_URL` | required | Where Authentik publishes that provider's keys, such as `https://auth.example.com/application/o/<provider>/jwks/` |
| `AUDIENCE` | required | The audience the Authentik tokens must carry: the provider's client ID. The new token keeps it |
| `ISSUER` | required | The issuer of the gateway's own tokens, as the service is told to expect |
| `LISTEN_ADDR` | `:8081` | Where services call the gateway |
| `KEYS_ADDR` | `127.0.0.1:8082` | Where the service reads the gateway's public key. Keep it on loopback |
| `TARGET_URL` | `http://127.0.0.1:8080` | The service, in the same pod |

The gateway reads Authentik's keys when it starts, every hour, and when a
token names a key it doesn't have (at most once every 5 minutes).

## XWiki

Point XWiki's external token settings at the gateway:

```properties
oidc.externalToken.enabled=true
oidc.externalToken.jwksURI=http://127.0.0.1:8082/jwks
oidc.externalToken.issuer=<ISSUER>
oidc.externalToken.audience=<AUDIENCE>
oidc.externalToken.algorithms=ES256
# Record Authentik as the users' issuer, so they stay the same users once
# XWiki takes Authentik's tokens directly.
oidc.externalToken.userIssuer=<UPSTREAM_ISSUER>
```

XWiki only accepts plain HTTP for keys from a loopback address. Going by
the plugin's source, it fetches the gateway's key again when it sees a token
signed with a key it doesn't know, as after the gateway restarts. That
hasn't been seen in practice yet.

## What it can't do

- **Tell Authentik's ID tokens from its access tokens.** They carry the same
  claims, which is the problem `at+jwt` exists to solve. Use an Authentik
  provider just for machine-to-machine calls (`client_credentials`), and its
  client ID as `AUDIENCE`, so tokens people get from logging in to other
  applications don't fit.
- **Revoke a token early.** Like any service that checks tokens itself, it
  accepts a token until it expires. Keep the provider's access token
  lifetime short.

Anything that can reach `LISTEN_ADDR` can try a token, so don't expose it
outside the cluster.

## Development

```sh
go test -race ./...
golangci-lint run
```

CI runs both, then builds and pushes `ghcr.io/pixil98/token-gateway` for
every push to `main` (tags `main` and `sha-<commit>`) and every `v*` tag.
