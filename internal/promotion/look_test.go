package promotion

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
)

// says is a host with these conditions.
type says struct {
	producthost.Host
	found producthost.Conditions
	err   error
}

func (s says) Title() string { return "The host" }

func (s says) Conditions(context.Context, string, *gitclone.Clone) (producthost.Conditions, error) {
	return s.found, s.err
}

// TestConditions: what the host says is stored as it is, within the limits. The
// providers have the tests of what they look at.
func TestConditions(t *testing.T) {
	see := func(host producthost.Host) (look db.SetProductLookParams, err error) {
		err = (&Keeper{Name: "github", Host: host}).conditions(t.Context(), "acme/one", nil, &look)
		return look, err
	}
	look, err := see(says{})
	require.NoError(t, err)
	require.Len(t, look.Refusals, 3, "a provider that says nothing meets nothing")
	require.NotEmpty(t, look.Obstacles)
	require.NotEmpty(t, look.Lacks)
	require.False(t, look.RulesChangedAt.Valid)

	at := time.Now()
	var many []producthost.Finding
	for i := range 30 {
		many = append(many, producthost.Finding{Ability: producthost.Reach, State: producthost.Missing, Why: strings.Repeat("x", 500+i)})
	}
	look, err = see(says{found: producthost.Conditions{Private: true, RulesChanged: at, Findings: many}})
	require.NoError(t, err)
	require.True(t, look.Private)
	require.True(t, look.RulesChangedAt.Valid)
	require.Equal(t, at, look.RulesChangedAt.Time)
	require.Len(t, look.Obstacles, mostObstacles)
	require.LessOrEqual(t, len([]rune(look.Obstacles[mostObstacles-1])), obstacleText+1)

	_, err = see(says{err: &producthost.StatusError{Status: http.StatusForbidden, Text: "a text of the host"}})
	require.Error(t, err, "no answer is not a good one")
	require.Equal(t, "The host answered with the status 403", lookFailure(says{}, err))
	require.NotContains(t, lookFailure(says{}, errors.New("a text of the host")), "text of the host")

	look, err = see(forgejo.StandIn("http://forgejo/api/v1", "http://forgejo", "t"))
	require.NoError(t, err)
	require.Contains(t, look.Obstacles[0], "stand-in")
	require.Empty(t, look.Refusals)
	require.NotNil(t, look.Refusals, "NULL means that nobody has looked")
}
