// Package service has what the programs in cmd/ do alike: read the settings that
// they need, serve until they are told to stop, and reach the object storage.
package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Env reads variables of the environment that must be set.
func Env(names ...string) (map[string]string, error) {
	env := map[string]string{}
	for _, name := range names {
		if env[name] = os.Getenv(name); env[name] == "" {
			return nil, fmt.Errorf("%s is not set", name)
		}
	}
	return env, nil
}

// Serve listens on the address of the server until ctx ends. Then it takes no
// new requests, and gives those that are under way the time grace to end.
func Serve(ctx context.Context, server *http.Server, grace time.Duration) error {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return err
	}
	return serve(ctx, server, listener, grace)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener, grace time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // when Serve fails, nothing waits for ctx any more
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
		defer cancel()
		if err := server.Shutdown(limited); err != nil {
			log.Printf("requests were cut off after %s: %v", grace, err)
		}
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped // Serve returns before Shutdown has waited
	return nil
}

// Objects is a client for the object storage, which is MinIO.
func Objects(endpoint, accessKey, secretKey string) *s3.Client {
	return s3.New(s3.Options{
		BaseEndpoint: aws.String(endpoint),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
		UsePathStyle: true, // the bucket is not part of the host name
	})
}
