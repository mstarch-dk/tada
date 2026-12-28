package runtoken

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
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

// agentgateway reads the keys in this format, and finds the right one with kid.
func TestKeySet(t *testing.T) {
	_, oldPEM := newKey(t)
	key, keyPEM := newKey(t)
	file := filepath.Join(t.TempDir(), "public.pem")
	if err := os.WriteFile(file, append(oldPEM, keyPEM...), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := KeySet(file)
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Keys []struct{ Kid, N, E, Alg string }
	}
	if err := json.Unmarshal(data, &set); err != nil || len(set.Keys) != 2 {
		t.Fatalf("%s: %v", data, err)
	}
	token, err := Sign(key, MCPGateway, time.Hour, Claims{RunID: uuid.New(), StepID: uuid.New(), Tools: []string{"a/b"}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _, err := jwt.NewParser().ParseUnverified(token, &Claims{})
	if err != nil {
		t.Fatal(err)
	}
	got := set.Keys[1]
	n, err := base64.RawURLEncoding.DecodeString(got.N)
	if err != nil || parsed.Header["kid"] != got.Kid || got.Kid == set.Keys[0].Kid || new(big.Int).SetBytes(n).Cmp(key.N) != 0 || got.E != "AQAB" || got.Alg != "RS256" {
		t.Errorf("%+v for %v: %v", got, parsed.Header, err)
	}
	if _, err := KeySet(file + ".missing"); err == nil {
		t.Error("a missing file gives keys")
	}
}

// TestWrongKeyFiles: no token counts, and none is made, with a file that has
// something else than the keys.
func TestWrongKeyFiles(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	key, good := newKey(t)
	token, err := Sign(key, MCPGateway, time.Hour, Claims{RunID: uuid.New(), StepID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	other := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	for name, content := range map[string][]byte{
		"empty": nil, "text": []byte("hello"), "another kind of key": other, "a good key and another kind": append(good, other...),
	} {
		file := filepath.Join(t.TempDir(), "public.pem")
		if err := os.WriteFile(file, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Verify(file, MCPGateway, token); err == nil {
			t.Errorf("%s: the token counts", name)
		}
		if _, err := KeySet(file); err == nil {
			t.Errorf("%s: gives keys", name)
		}
	}
	file := filepath.Join(t.TempDir(), "private.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSigningKey(file); err == nil {
		t.Error("signs with another kind of key")
	}
}

// A token for planning names no run, and opens nothing but model-gateway.
func TestVerifyPlanning(t *testing.T) {
	key, public := newKey(t)
	file := filepath.Join(t.TempDir(), "public.pem")
	if err := os.WriteFile(file, public, 0o600); err != nil {
		t.Fatal(err)
	}
	work := uuid.New()
	verify := func(audience string, c Claims) (Claims, error) {
		token, err := Sign(key, audience, time.Minute, c)
		if err != nil {
			t.Fatal(err)
		}
		return Verify(file, audience, token)
	}
	if got, err := verify(ModelGateway, Claims{PlanningID: work}); err != nil || got.PlanningID != work {
		t.Errorf("%+v, %v", got, err)
	}
	for _, audience := range []string{Artifacts, MCPGateway} {
		if _, err := verify(audience, Claims{PlanningID: work}); err == nil {
			t.Errorf("%s accepts it", audience)
		}
	}
	if _, err := verify(ModelGateway, Claims{PlanningID: work, RunID: uuid.New(), StepID: uuid.New()}); err == nil {
		t.Error("it names a run too")
	}
}
