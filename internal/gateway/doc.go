// Package gateway checks Authentik access tokens and passes requests on to a
// service with the same claims in a token of its own, marked as an access
// token (typ at+jwt, RFC 9068).
//
// Authentik marks its access tokens typ JWT
// (https://github.com/goauthentik/authentik/issues/22070), so services that
// check the type as RFC 9068 requires, such as XWiki, refuse them. The
// gateway sits in front of such a service and vouches for the token instead.
//
// It depends only on the standard library and the JWT libraries. The command
// package fetches Authentik's keys and wires the gateway up.
package gateway
