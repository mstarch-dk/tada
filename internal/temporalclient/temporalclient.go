// Package temporalclient connects a service to Temporal with the certificate
// of that service. Temporal refuses a caller without one (threat T24).
package temporalclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.temporal.io/sdk/client"
)

// serverName is in the certificate of the server, whatever its address is.
const serverName = "temporal"

// Dial connects to TEMPORAL_ADDRESS with the files in the directory
// TEMPORAL_TLS: ca.crt, tls.crt and tls.key, from deploy/temporal-certs.sh.
// Both are required: there is no connection without a certificate.
func Dial(ctx context.Context) (client.Client, error) {
	options, err := options()
	if err != nil {
		return nil, err
	}
	return client.DialContext(ctx, options)
}

// NewLazy is Dial for a service that also has work while Temporal is down: it
// connects at the first call. A missing certificate is still an error at once.
func NewLazy() (client.Client, error) {
	options, err := options()
	if err != nil {
		return nil, err
	}
	return client.NewLazyClient(options)
}

func options() (client.Options, error) {
	address, dir := os.Getenv("TEMPORAL_ADDRESS"), os.Getenv("TEMPORAL_TLS")
	if address == "" || dir == "" {
		return client.Options{}, errors.New("TEMPORAL_ADDRESS and TEMPORAL_TLS must be set")
	}
	config, err := tlsConfig(dir)
	if err != nil {
		return client.Options{}, fmt.Errorf("certificate for Temporal: %w", err)
	}
	return client.Options{HostPort: address, ConnectionOptions: client.ConnectionOptions{TLS: config}}, nil
}

func tlsConfig(dir string) (*tls.Config, error) {
	pem, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificate in %s", filepath.Join(dir, "ca.crt"))
	}
	load := func() (*tls.Certificate, error) {
		certificate, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
		return &certificate, err
	}
	// Here, only to notice a mistake early.
	if _, err := load(); err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: serverName,
		RootCAs:    roots,
		// Read for each connection, so that a new certificate needs no restart.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return load() },
	}, nil
}
