package docker

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFromEnv(t *testing.T) {
	env := map[string]string{}
	get := func(name string) string { return env[name] }
	_, ok, err := FromEnv(get)
	require.NoError(t, err)
	assert.False(t, ok)

	env = map[string]string{
		"SANDBOX_HOST": "unix:///x", "SANDBOX_NAMESPACE": "a", "SANDBOX_RUNTIME": "runsc", "SANDBOX_FORWARDER_IMAGE": "tada:1", "SANDBOX_NETWORK": "n",
		"SANDBOX_SERVICES": "forgejo:3000=10.0.0.2:80, model-gateway:8081=gateway:8080",
	}
	config, ok, err := FromEnv(get)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, Config{
		Host: "unix:///x", Namespace: "a", Runtime: "runsc", RequireGVisor: true, Image: "tada:1", Network: "n",
		Services: map[string]Service{"forgejo": {3000, "10.0.0.2:80"}, "model-gateway": {8081, "gateway:8080"}},
	}, config)
	env["SANDBOX_ALLOW_WITHOUT_GVISOR"] = "true"
	config, _, err = FromEnv(get)
	require.NoError(t, err)
	assert.False(t, config.RequireGVisor)
	for _, bad := range []string{"forgejo=x:1", "forgejo:3000", "forgejo:x=y:1", "forgejo:3000=y"} {
		env["SANDBOX_SERVICES"] = bad
		_, _, err = FromEnv(get)
		require.Error(t, err, bad)
	}
	env["SANDBOX_SERVICES"], env["SANDBOX_RUNTIME"] = "", ""
	_, _, err = FromEnv(get)
	require.Error(t, err)
}
