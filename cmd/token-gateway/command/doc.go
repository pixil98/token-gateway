// Package command reads token-gateway's settings from the environment,
// builds the gateway, and runs its two servers until the context ends: the
// API, which services call, and the key server, which the service behind the
// gateway reads the gateway's public key from.
//
// It is the composition root: it may depend on every package in the module.
package command
