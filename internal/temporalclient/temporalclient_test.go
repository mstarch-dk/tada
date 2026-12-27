package temporalclient

import (
	"crypto/tls"
	"net"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// certificates makes a CA and the certificates of the server and of orchestrator-worker with
// the script that also makes the real ones.
func certificates(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tls")
	out, err := exec.Command("../../deploy/temporal-certs.sh", dir, "orchestrator-worker").CombinedOutput()
	require.NoError(t, err, "%s", out)
	return dir
}

// serve is a server that demands a client certificate of the CA in dir, as
// Temporal does. It returns its address.
func serve(t *testing.T, dir string) string {
	t.Helper()
	certificate, err := tls.LoadX509KeyPair(filepath.Join(dir, "temporal/tls.crt"), filepath.Join(dir, "temporal/tls.key"))
	require.NoError(t, err)
	config, err := tlsConfig(filepath.Join(dir, "orchestrator-worker"))
	require.NoError(t, err)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certificate},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: config.RootCAs,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				_, _ = conn.Write([]byte("x")) // does the handshake, and fails with it
				_ = conn.Close()
			}(conn)
		}
	}()
	return listener.Addr().String()
}

func connect(address string, config *tls.Config) error {
	conn, err := tls.Dial("tcp", address, config)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// With TLS 1.3, a refused certificate shows at the first read.
	_, err = conn.Read(make([]byte, 1))
	return err
}

func TestCertificates(t *testing.T) {
	ours, others := certificates(t), certificates(t)
	address := serve(t, ours)

	config, err := tlsConfig(filepath.Join(ours, "orchestrator-worker"))
	require.NoError(t, err)
	require.NoError(t, connect(address, config))

	anonymous := config.Clone()
	anonymous.GetClientCertificate = nil
	require.ErrorContains(t, connect(address, anonymous), "certificate required")

	stranger, err := tlsConfig(filepath.Join(others, "orchestrator-worker"))
	require.NoError(t, err)
	require.Error(t, connect(address, stranger), "a server of another CA")
	stranger.RootCAs = config.RootCAs
	require.Error(t, connect(address, stranger), "a client of another CA")
}

func TestNeedsACertificate(t *testing.T) {
	t.Setenv("TEMPORAL_ADDRESS", "127.0.0.1:1")
	t.Setenv("TEMPORAL_TLS", "")
	_, err := Dial(t.Context())
	require.ErrorContains(t, err, "must be set")
	t.Setenv("TEMPORAL_TLS", t.TempDir())
	_, err = Dial(t.Context())
	require.ErrorContains(t, err, "ca.crt")
}
