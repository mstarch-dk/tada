package runtoken

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func newKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func TestVerify(t *testing.T) {
	oldKey, oldPEM := newKey(t)
	key, keyPEM := newKey(t)
	stranger, _ := newKey(t)
	file := filepath.Join(t.TempDir(), "public.pem")
	if err := os.WriteFile(file, append(oldPEM, keyPEM...), 0o600); err != nil {
		t.Fatal(err)
	}
	claims := Claims{RunID: uuid.New(), StepID: uuid.New(), Models: []string{"m"}}
	sign := func(key *rsa.PrivateKey, audience string, lifetime time.Duration, c Claims) string {
		token, err := Sign(key, audience, lifetime, c)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}

	for name, k := range map[string]*rsa.PrivateKey{"old key": oldKey, "new key": key} {
		got, err := Verify(file, ModelGateway, sign(k, ModelGateway, time.Hour, claims))
		if err != nil || got.RunID != claims.RunID || got.StepID != claims.StepID || len(got.Models) != 1 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	// The public key is no secret, so it must not work as one.
	symmetric, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	other := claims
	other.Issuer, other.Audience = "dex", jwt.ClaimStrings{ModelGateway}
	other.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	issuer, err := jwt.NewWithClaims(jwt.SigningMethodRS256, other).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	other.Issuer, other.ExpiresAt = Issuer, nil
	forever, err := jwt.NewWithClaims(jwt.SigningMethodRS256, other).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{
		"empty": "", "unsigned": unsigned, "signed with the public key": symmetric,
		"other issuer": issuer, "no expiry": forever,
		"unknown key":   sign(stranger, ModelGateway, time.Hour, claims),
		"other service": sign(key, "tools", time.Hour, claims),
		"expired":       sign(key, ModelGateway, -time.Second, claims),
		"no run":        sign(key, ModelGateway, time.Hour, Claims{StepID: uuid.New()}),
		"no step":       sign(key, ModelGateway, time.Hour, Claims{RunID: uuid.New()}),
	} {
		if _, err := Verify(file, ModelGateway, token); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSignRefusesLongLifetime(t *testing.T) {
	key, _ := newKey(t)
	if _, err := Sign(key, ModelGateway, MaxLifetime+time.Second, Claims{}); err == nil {
		t.Error("a token for more than two hours was signed")
	}
}
