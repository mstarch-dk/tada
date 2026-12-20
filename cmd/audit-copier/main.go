// Command audit-copier copies tada's audit log to write-once object storage, as
// the only service with rights there. `audit-copier verify` compares the copy
// with the database.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"tada/internal/auditlog"
)

// interval is how long an event exists only in the database, at most, when all
// works.
const interval = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "verify" {
		return errors.New("usage: audit-copier [verify]")
	}
	env := map[string]string{}
	for _, name := range []string{"DATABASE_URL", "S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	pool, err := auditlog.Connect(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	copier := auditlog.Copier{Pool: pool, Objects: s3.New(s3.Options{
		BaseEndpoint: aws.String(env["S3_ENDPOINT"]),
		Region:       "us-east-1", // MinIO's default; part of the signature
		Credentials:  credentials.NewStaticCredentialsProvider(env["S3_ACCESS_KEY"], env["S3_SECRET_KEY"], ""),
		UsePathStyle: true, // the bucket is not part of the host name
	})}
	if len(args) == 1 {
		return verify(ctx, &copier)
	}
	worked := time.Now()
	for ctx.Err() == nil {
		// An error does not end it: the events stay in the database, and the
		// next round copies them.
		copied, err := copier.Copy(ctx)
		if err == nil {
			worked = time.Now()
		} else if ctx.Err() == nil && (!auditlog.IsBusy(err) || time.Since(worked) > time.Minute) {
			log.Printf("the audit log is not copied: %v", err)
		}
		if copied > 0 {
			log.Printf("copied %d events", copied)
		}
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
	return nil
}

func verify(ctx context.Context, copier *auditlog.Copier) error {
	copied, differences, err := copier.Verify(ctx)
	for _, difference := range differences {
		fmt.Println(difference)
	}
	if err != nil {
		return err
	}
	if len(differences) > 0 {
		return fmt.Errorf("%d differences in %d copied events", len(differences), copied)
	}
	fmt.Printf("%d copied events equal those in the database\n", copied)
	return nil
}
