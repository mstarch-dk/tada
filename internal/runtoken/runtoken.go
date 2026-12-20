// Package runtoken has the signed tokens with which a run identifies itself to
// tada's own services (ADR-0019).
package runtoken

import (
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Issuer is the only service that signs run tokens.
const Issuer = "orchestrator-worker"

// ModelGateway is the audience of the token for models. Each service has its
// own, and refuses the tokens of the others.
const ModelGateway = "model-gateway"

// Modes of model-gateway for a run. They equal run_manifests.gateway_mode.
const (
	Live   = "live"   // a provider answers
	Record = "record" // a provider answers, and the contents are stored
	Fake   = "fake"   // a script answers
	Replay = "replay" // the recording of an earlier run answers
)

// Claims is what a token says. Budget and data level are not in it, because
// they can change during the run.
type Claims struct {
	RunID  uuid.UUID `json:"run_id"`
	StepID uuid.UUID `json:"step_id"`
	Models []string  `json:"models,omitempty"`
	// Mode is empty for Live. The gateway must allow it too, so a wrong setting
	// on one side is not enough to run without a model.
	Mode        string    `json:"mode,omitempty"`
	Script      string    `json:"script,omitempty"`      // only for Fake: which script answers
	RecordedRun uuid.UUID `json:"recorded_run,omitzero"` // only for Replay: whose recording answers
	jwt.RegisteredClaims
}

// Sign returns a token for one service that expires after the lifetime.
func Sign(key *rsa.PrivateKey, audience string, lifetime time.Duration, c Claims) (string, error) {
	now := time.Now()
	c.RegisteredClaims = jwt.RegisteredClaims{
		Issuer:    Issuer,
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(key)
}

// Verify checks the signature, the issuer, the audience and the expiry. The
// file has one or more public keys in PEM format, so that the signing key can
// be changed while runs are active. It is read each time for the same reason.
func Verify(publicKeys, audience, token string) (Claims, error) {
	keys, err := readKeys(publicKeys)
	if err != nil {
		return Claims{}, err
	}
	var c Claims
	_, err = jwt.ParseWithClaims(token, &c,
		func(*jwt.Token) (any, error) { return keys, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(Issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired())
	if err != nil {
		return Claims{}, err
	}
	if c.RunID == uuid.Nil || c.StepID == uuid.Nil {
		return Claims{}, errors.New("the token names no run or no step")
	}
	return c, nil
}

func readKeys(file string) (jwt.VerificationKeySet, error) {
	var set jwt.VerificationKeySet
	data, err := os.ReadFile(file)
	if err != nil {
		return set, err
	}
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		key, err := jwt.ParseRSAPublicKeyFromPEM(pem.EncodeToMemory(block))
		if err != nil {
			return set, fmt.Errorf("%s: %w", file, err)
		}
		set.Keys = append(set.Keys, key)
	}
	if len(set.Keys) == 0 {
		return set, fmt.Errorf("%s has no public key", file)
	}
	return set, nil
}
