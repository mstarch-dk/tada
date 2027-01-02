package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"tada/internal/producthost"
	"tada/internal/producthost/rest"
)

// Tokens gives the credential for one repository. It is an App, except in tests.
type Tokens interface {
	Token(ctx context.Context, repository string) (string, error)
	// Reader gives a credential that can read what CI says about a commit, and do
	// nothing else. producthost.ErrNoChecks: it was never given that right.
	Reader(ctx context.Context, repository string) (string, error)
}

// App is a GitHub App (ADR-0025). Its key makes tokens that end after an hour,
// each for one repository and with only the rights that a promotion needs.
type App struct {
	API          string
	ID           string // the client id, or the number of the app
	Installation string // number
	// Key returns the private key in PEM. It is called for each token, so a new
	// key needs no restart.
	Key func() ([]byte, error)

	mu     sync.Mutex
	tokens map[string]appToken
	// refused says when GitHub last refused a token for CI, by repository.
	refused map[string]time.Time
}

type appToken struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expires_at"`
}

// permissions of a token. Not workflows and not administration, also if the app
// has more by mistake.
var permissions = map[string]string{"contents": "write", "pull_requests": "write"}

// readChecks are the permissions of the token that reads CI. It is another one, so
// that promotions go on where nobody has given the app these rights yet: GitHub
// refuses a token as a whole if one of its permissions is missing.
var readChecks = map[string]string{"checks": "read", "actions": "read", "statuses": "read"}

var errNoChecks = fmt.Errorf("the GitHub App %w: it needs Checks, Actions and Commit statuses, each to read", producthost.ErrNoChecks)

// Token implements Tokens.
func (a *App) Token(ctx context.Context, repository string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.token(ctx, repository, repository, permissions)
}

// Reader implements Tokens. After a refusal, it asks again in ten minutes.
func (a *App) Reader(ctx context.Context, repository string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.refused[repository]) < 10*time.Minute {
		return "", errNoChecks
	}
	token, err := a.token(ctx, repository, "checks of "+repository, readChecks)
	var status *producthost.StatusError
	if errors.As(err, &status) && (status.Status == http.StatusUnprocessableEntity || status.Status == http.StatusForbidden) {
		if a.refused == nil {
			a.refused = map[string]time.Time{}
		}
		a.refused[repository] = time.Now()
		return "", errNoChecks
	}
	return token, err
}

// token returns the one that is known by this key, or a new one.
func (a *App) token(ctx context.Context, repository, key string, permissions map[string]string) (string, error) {
	if known := a.tokens[key]; time.Until(known.Expires) > 10*time.Minute {
		return known.Token, nil
	}
	signed, err := a.sign()
	if err != nil {
		return "", err
	}
	_, name, _ := strings.Cut(repository, "/")
	var answer appToken
	if err := rest.Call(ctx, "Bearer "+signed, http.MethodPost, a.API+"/app/installations/"+a.Installation+"/access_tokens",
		map[string]any{"repositories": []string{name}, "permissions": permissions}, &answer); err != nil {
		return "", err
	}
	if answer.Token == "" {
		return "", errors.New("GitHub gave no token")
	}
	if a.tokens == nil {
		a.tokens = map[string]appToken{}
	}
	a.tokens[key] = answer
	return answer.Token, nil
}

// sign makes the short proof that the app is the owner of its key.
func (a *App) sign() (string, error) {
	pem, err := a.Key()
	if err != nil {
		return "", err
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		return "", errors.New("the key of the GitHub App cannot be read") // without a part of it
	}
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer: a.ID, IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}).SignedString(key)
}

// Check says why the app cannot work now: GitHub does not answer, refuses the
// key, or the installation is suspended.
func (a *App) Check(ctx context.Context) error {
	signed, err := a.sign()
	if err != nil {
		return err
	}
	var installation struct {
		SuspendedAt *time.Time `json:"suspended_at"`
	}
	if err := rest.Call(ctx, "Bearer "+signed, http.MethodGet, a.API+"/app/installations/"+a.Installation, nil, &installation); err != nil {
		return err
	}
	if installation.SuspendedAt != nil {
		return fmt.Errorf("the installation of the app is suspended since %s", installation.SuspendedAt.Format(time.RFC3339))
	}
	return nil
}
