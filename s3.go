package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"local-tools/internal/s3/app"
	"local-tools/internal/s3/in/web"
	"local-tools/internal/s3/out/minio"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

const (
	bucketTimeout = 10 * time.Second // per attempt to create the bucket
	bucketRetry   = 5 * time.Second
)

type s3Config struct {
	minio.Config
	CreateBucket bool
	MaxUploadMB  int64
	Protected    string
}

// mountS3 adds the S3 section to mux. With missing or invalid settings it adds a page that lists
// them instead, so that the rest of the app keeps working.
func mountS3(ctx context.Context, mux *http.ServeMux, shell *ui.Shell, log zerolog.Logger, getenv func(string) string) error {
	cfg, problems := loadS3Config(getenv)

	var (
		store       *minio.Store
		application *app.Application
		err         error
	)

	if len(problems) == 0 {
		if store, err = minio.New(cfg.Config); err != nil {
			problems = append(problems, "S3_ENDPOINT is not a valid host")
		}
	}

	if application, err = app.NewApplication(store, cfg.Protected); err != nil {
		problems = append(problems, fmt.Sprintf("PROTECTED_PREFIXES: %v", err))
	}

	if len(problems) > 0 {
		log.Warn().Str("problems", strings.Join(problems, "; ")).Msg("S3 section unavailable")

		handler, err := shell.Unavailable(web.Section, problems)
		if err != nil {
			return err
		}

		mux.Handle(web.Section.Path, handler)

		return nil
	}

	handler, err := web.New(application, shell, log, cfg.MaxUploadMB<<20)
	if err != nil {
		return err
	}

	handler.Mount(mux)
	log.Info().Msg("S3 section ready")

	if cfg.CreateBucket {
		go createBucket(ctx, store, log)
	}

	return nil
}

// createBucket creates the bucket when it is missing. S3 may not be reachable yet, so it runs in the
// background and keeps trying.
func createBucket(ctx context.Context, store *minio.Store, log zerolog.Logger) {
	for attempt := 1; ; attempt++ {
		tryCtx, cancel := context.WithTimeout(ctx, bucketTimeout)
		err := store.EnsureBucket(tryCtx)

		cancel()

		if err == nil || ctx.Err() != nil {
			return
		}

		if attempt == 1 {
			log.Warn().Err(err).Msg("could not create the bucket, will keep trying")
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(bucketRetry):
		}
	}
}

// loadS3Config reads the S3 settings and describes what is wrong with them. The descriptions name
// the settings but not their values, which could be credentials.
func loadS3Config(getenv func(string) string) (cfg s3Config, problems []string) {
	required := func(name string) string {
		value := getenv(name)
		if value == "" {
			problems = append(problems, name+" is missing")
		}

		return value
	}

	cfg.Endpoint = required("S3_ENDPOINT")
	cfg.Bucket = required("S3_BUCKET")
	cfg.AccessKeyID = required("S3_ACCESS_KEY_ID")
	cfg.SecretAccessKey = required("S3_SECRET_ACCESS_KEY")
	cfg.Region = getenv("S3_REGION")
	cfg.Protected = getenv("PROTECTED_PREFIXES")

	boolean := func(name string, fallback bool) bool {
		raw := getenv(name)
		if raw == "" {
			return fallback
		}

		value, err := strconv.ParseBool(raw)
		if err != nil {
			problems = append(problems, name+" must be true or false")
		}

		return value
	}

	cfg.UseSSL = boolean("S3_USE_SSL", true)
	cfg.CreateBucket = boolean("S3_CREATE_BUCKET", false)
	cfg.MaxUploadMB = 1024

	if raw := getenv("MAX_UPLOAD_MB"); raw != "" {
		var err error
		if cfg.MaxUploadMB, err = strconv.ParseInt(raw, 10, 64); err != nil || cfg.MaxUploadMB <= 0 {
			problems = append(problems, "MAX_UPLOAD_MB must be a positive whole number")
		}
	}

	if err := splitScheme(&cfg.Config); err != nil {
		problems = append(problems, err.Error())
	}

	return cfg, problems
}

// splitScheme accepts "https://host" as well as "host" as the endpoint: the scheme, when given,
// decides whether to use TLS.
func splitScheme(cfg *minio.Config) error {
	if !strings.Contains(cfg.Endpoint, "://") {
		return nil
	}

	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" {
		return errors.New("S3_ENDPOINT is not a valid address")
	}

	cfg.Endpoint = u.Host
	cfg.UseSSL = u.Scheme == "https"

	return nil
}
