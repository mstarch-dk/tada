// Package runtoken has the signed tokens with which a run identifies itself to
// tada's own services (ADR-0019).
package runtoken

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Issuer is the only service that signs run tokens.
const Issuer = "orchestrator-worker"

// The audiences. Each service has its own, and refuses the tokens of the others.
const (
	ModelGateway = "model-gateway"
	Artifacts    = "artifacts"   // artifact.Handler
	MCPGateway   = "mcp-gateway" // agentgateway checks it, and mcp-gateway decides
)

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
	// PlanningID is there instead of the two above in a token for work on the
	// backlog itself, outside of runs (internal/planning). Only ModelGateway accepts it.
	PlanningID uuid.UUID `json:"planning_id,omitzero"`
	Models     []string  `json:"models,omitempty"`
	// Mode is empty for Live. The gateway must allow it too, so a wrong setting
	// on one side is not enough to run without a model.
	Mode        string    `json:"mode,omitempty"`
	Script      string    `json:"script,omitempty"`      // only for Fake: which script answers
	RecordedRun uuid.UUID `json:"recorded_run,omitzero"` // only for Replay: whose recording answers
	// Tools is the allowlist from the definition of the agent, as server/tool,
	// and only in a token for MCPGateway. Without it, nothing is allowed.
	Tools []string `json:"tools,omitempty"`
	jwt.RegisteredClaims
}

// MaxLifetime is the second barrier, after the check that the run is active.
const MaxLifetime = 2 * time.Hour

// ReadSigningKey reads a private key in PEM format. Read it for each token, so
// that the key can be changed without a restart.
func ReadSigningKey(file string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return key, nil
}

// Sign returns a token for one service that expires after the lifetime.
func Sign(key *rsa.PrivateKey, audience string, lifetime time.Duration, c Claims) (string, error) {
	if lifetime > MaxLifetime {
		return "", fmt.Errorf("a run token lasts at most %s, not %s", MaxLifetime, lifetime)
	}
	now := time.Now()
	c.RegisteredClaims = jwt.RegisteredClaims{
		Issuer:    Issuer,
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	token.Header["kid"] = keyID(&key.PublicKey)
	return token.SignedString(key)
}

// keyID names a key by its contents, so that nobody has to give it a name.
// agentgateway finds the key with it; Verify tries them all.
func keyID(key *rsa.PublicKey) string {
	sum := sha256.Sum256(x509.MarshalPKCS1PublicKey(key))
	return hex.EncodeToString(sum[:16])
}

// KeySet returns the public keys in the format of a JSON Web Key Set, which
// agentgateway reads. The file is that of Verify.
func KeySet(publicKeys string) ([]byte, error) {
	keys, err := readKeys(publicKeys)
	if err != nil {
		return nil, err
	}
	type jwk struct {
		Type      string `json:"kty"`
		Use       string `json:"use"`
		Algorithm string `json:"alg"`
		ID        string `json:"kid"`
		N         string `json:"n"`
		E         string `json:"e"`
	}
	set := struct {
		Keys []jwk `json:"keys"`
	}{}
	for _, key := range keys.Keys {
		public, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("%s has a key that is not RSA", publicKeys)
		}
		set.Keys = append(set.Keys, jwk{
			Type: "RSA", Use: "sig", Algorithm: jwt.SigningMethodRS256.Alg(), ID: keyID(public),
			N: base64.RawURLEncoding.EncodeToString(public.N.Bytes()),
			E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes()),
		})
	}
	return json.Marshal(set)
}

// Verify checks the signature, the issuer, the audience and the expiry. The
// file has one or more public keys in PEM format, so that the signing key can
// be changed while runs are active (docs/runbooks/change-run-token-key.md). It is
// read each time for the same reason.
//
// The caller must also ask the database whether run and step, or the planning
// work, are active, as
// model-gateway does, and must not keep the answer for more than 10 seconds.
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
	if c.PlanningID != uuid.Nil {
		if audience != ModelGateway || c.RunID != uuid.Nil || c.StepID != uuid.Nil {
			return Claims{}, errors.New("a token for planning is only for model-gateway, and names no run")
		}
		return c, nil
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
