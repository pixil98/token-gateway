package gateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"

	"github.com/MicahParks/jwkset"
	"github.com/golang-jwt/jwt/v5"
)

// The gateway signs with ES256, which XWiki accepts.
var signingMethod = jwt.SigningMethodES256

const (
	keyIDBytes = 16

	headerContentType = "Content-Type"
	contentTypeJSON   = "application/json"
)

// SigningKey is the key the gateway signs its tokens with. It lives only in
// memory: a restart makes a new one, and a service that checks the tokens
// fetches the new public key when it sees a token signed with a key it
// doesn't know.
type SigningKey struct {
	private *ecdsa.PrivateKey
	id      string
	// The public key as a JSON Web Key Set.
	publicSet []byte
}

// NewSigningKey generates a signing key with a random key ID.
func NewSigningKey(ctx context.Context) (*SigningKey, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating the signing key: %w", err)
	}
	idBytes := make([]byte, keyIDBytes)
	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(idBytes)
	id := base64.RawURLEncoding.EncodeToString(idBytes)

	// Only the public half goes into the set.
	jwk, err := jwkset.NewJWKFromKey(&private.PublicKey, jwkset.JWKOptions{
		Metadata: jwkset.JWKMetadataOptions{
			ALG: jwkset.ALG(signingMethod.Alg()),
			KID: id,
			USE: jwkset.UseSig,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("making the public key set: %w", err)
	}
	set := jwkset.NewMemoryStorage()
	if err := set.KeyWrite(ctx, jwk); err != nil {
		return nil, fmt.Errorf("making the public key set: %w", err)
	}
	publicSet, err := set.JSONPublic(ctx)
	if err != nil {
		return nil, fmt.Errorf("making the public key set: %w", err)
	}
	return &SigningKey{private: private, id: id, publicSet: publicSet}, nil
}

// ServeHTTP serves the public key as a JSON Web Key Set, at any path.
func (k *SigningKey) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set(headerContentType, contentTypeJSON)
	_, _ = w.Write(k.publicSet)
}
