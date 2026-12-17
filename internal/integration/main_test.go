//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"bureaucat/internal/database"
	"bureaucat/internal/server"
)

// env is shared by every test; tests isolate themselves by creating their own users and projects.
var env struct {
	baseURL string
	mailpit string
	dbURL   string
	admin   *client
}

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	stack, err := startStack(ctx)
	if stack != nil {
		defer stack.terminate(ctx)
	}
	if err != nil {
		log.Printf("integration: start containers: %v", err)
		return 1
	}

	migrations, err := filepath.Abs("../../migrations")
	if err != nil {
		log.Printf("integration: resolve migrations: %v", err)
		return 1
	}
	migrator, err := database.NewMigrator(stack.dbURL, migrations)
	if err != nil {
		log.Printf("integration: migrator: %v", err)
		return 1
	}
	if err := migrator.Up(); err != nil {
		log.Printf("integration: migrate: %v", err)
		return 1
	}

	for k, v := range map[string]string{
		"S3_ENDPOINT":                    stack.s3Endpoint,
		"S3_REGION":                      s3Region,
		"FILES_BUCKET_NAME":              s3Bucket,
		"FILES_BUCKET_ACCESS_KEY_ID":     s3AccessKey,
		"FILES_BUCKET_SECRET_ACCESS_KEY": s3SecretKey,
		"SMTP_CA_FILE":                   stack.caFile,
		"NOTIFICATION_WINDOW":            "2s",
		"NOTIFICATION_EMAIL_INTERVAL":    "500ms",
	} {
		os.Setenv(k, v)
	}

	srv, err := server.New(false, stack.dbURL, server.AuthConfig{
		JWTSecret:              randomHex(32),
		AccessTokenExpiryMins:  60,
		RefreshTokenExpiryDays: 1,
	}, nil)
	if err != nil {
		log.Printf("integration: server: %v", err)
		return 1
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.Echo())
	defer ts.Close()
	env.baseURL = ts.URL
	env.mailpit = stack.mailpitURL
	env.dbURL = stack.dbURL

	if env.admin, err = bootstrapAdmin(); err != nil {
		log.Printf("integration: bootstrap admin: %v", err)
		return 1
	}
	if err := configureSMTP(stack); err != nil {
		log.Printf("integration: configure smtp: %v", err)
		return 1
	}
	if status, body := env.admin.call(http.MethodPut, "/admin/settings/webhooks", map[string]any{
		"allow_http": true, "allowed_internal_cidrs": []string{"127.0.0.0/8"},
	}); status != http.StatusOK {
		log.Printf("integration: configure webhooks: %d %s", status, body)
		return 1
	}

	return m.Run()
}

// bootstrapAdmin signs up the first user, who becomes the global admin.
func bootstrapAdmin() (*client, error) {
	c := &client{}
	status, body := c.call(http.MethodPost, "/signup", map[string]string{
		"username":   "admin",
		"email":      "admin@example.test",
		"password":   testPassword,
		"first_name": "Ada",
		"last_name":  "Admin",
	})
	if status != http.StatusOK {
		return nil, fmt.Errorf("signup: %d %s", status, body)
	}
	if err := c.setAuth(body); err != nil {
		return nil, err
	}
	if c.User.UserType != "admin" {
		return nil, fmt.Errorf("first user is %q, want admin", c.User.UserType)
	}
	return c, nil
}

func configureSMTP(stack *stack) error {
	status, body := env.admin.call(http.MethodPut, "/admin/settings/smtp", map[string]any{
		"enabled":      true,
		"host":         stack.smtpHost,
		"port":         stack.smtpPort,
		"from_address": "bureaucat@example.test",
		"from_name":    "Bureaucat",
		"tls_mode":     "starttls",
		"app_url":      env.baseURL,
		"embed_logo":   false,
	})
	if status != http.StatusOK {
		return fmt.Errorf("%d %s", status, body)
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
