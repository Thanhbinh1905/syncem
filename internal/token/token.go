// Package token signs and verifies login tokens. The control signs; every node verifies.
package token

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// Claims is what a token says. The control signs it; every node verifies it.
type Claims struct {
	Cluster       string `json:"c"`
	Session       string `json:"s"`
	User          string `json:"u"`
	Kind          string `json:"k"`
	Expires       int64  `json:"e,omitempty"` // Unix seconds, 0 for never
	PolicyVersion int64  `json:"v,omitempty"`
}

const tokenPrefix = "v2."

// ErrInvalid means the token is malformed or its signature is wrong.
var ErrInvalid = errors.New("invalid token")

// Sign makes a token of the form v2.<base64 payload>.<base64 signature>.
func Sign(key ed25519.PrivateKey, c Claims) string {
	payload, _ := json.Marshal(c)
	head := tokenPrefix + base64.RawURLEncoding.EncodeToString(payload)
	return head + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(head)))
}

// Verify checks the signature and returns the claims. Expiry and revocation are
// checked by the caller against the policy.
func Verify(key ed25519.PublicKey, token string) (Claims, error) {
	if len(key) != ed25519.PublicKeySize || !strings.HasPrefix(token, tokenPrefix) {
		return Claims{}, ErrInvalid
	}
	i := strings.LastIndexByte(token, '.')
	if i <= len(tokenPrefix) {
		return Claims{}, ErrInvalid
	}
	head, sigEnc := token[:i], token[i+1:]
	sig, err := base64.RawURLEncoding.DecodeString(sigEnc)
	if err != nil || !ed25519.Verify(key, []byte(head), sig) {
		return Claims{}, ErrInvalid
	}
	return ReadClaims(token)
}

// ReadClaims decodes the payload without verifying it. Use only for local metadata.
func ReadClaims(token string) (Claims, error) {
	if !strings.HasPrefix(token, tokenPrefix) || len(token) > 4096 {
		return Claims{}, ErrInvalid
	}
	i := strings.LastIndexByte(token, '.')
	if i <= len(tokenPrefix) {
		return Claims{}, ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(token[len(tokenPrefix):i])
	if err != nil {
		return Claims{}, ErrInvalid
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil {
		return Claims{}, ErrInvalid
	}
	return c, nil
}
