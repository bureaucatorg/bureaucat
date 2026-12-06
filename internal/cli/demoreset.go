package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"bureaucat/internal/demo"
	"bureaucat/internal/uploads"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/urfave/cli/v3"
)

// seedUploadPrefix marks bulk-seeded uploads that have no object in S3.
const seedUploadPrefix = "seed-"

type seedOptions struct {
	dbURL         string
	demoEmail     string
	demoPassword  string
	adminPassword string
	tasks         int
}

func seedFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "database-url",
			Usage:   "Database connection URL",
			Sources: cli.EnvVars("DATABASE_URL"),
		},
		&cli.StringFlag{
			Name:    "demo-user-email",
			Usage:   "Email for the demo user (a regular user, project admin in seeded projects)",
			Sources: cli.EnvVars("DEMO_USER_EMAIL"),
		},
		&cli.StringFlag{
			Name:    "demo-user-password",
			Usage:   "Password for the demo user",
			Sources: cli.EnvVars("DEMO_USER_PASSWORD"),
		},
		&cli.StringFlag{
			Name:    "admin-password",
			Usage:   "Password for admin@example.com",
			Sources: cli.EnvVars("SEED_ADMIN_PASSWORD"),
		},
		&cli.IntFlag{
			Name:    "tasks",
			Usage:   "Number of bulk-generated tasks on top of the curated ones (0 to skip)",
			Sources: cli.EnvVars("SEED_TASKS"),
			Value:   100000,
		},
	}
}

func seedOptionsFrom(cmd *cli.Command, defaultAdminPassword string) seedOptions {
	o := seedOptions{
		dbURL:         cmd.String("database-url"),
		demoEmail:     cmd.String("demo-user-email"),
		demoPassword:  cmd.String("demo-user-password"),
		adminPassword: cmd.String("admin-password"),
		tasks:         int(cmd.Int("tasks")),
	}
	if o.adminPassword == "" {
		o.adminPassword = defaultAdminPassword
	}
	return o
}

func DemoResetCommand() *cli.Command {
	return &cli.Command{
		Name:  "demoreset",
		Usage: "Wipe all data except settings and re-seed the demo dataset (requires DEMO_MODE=true)",
		Flags: seedFlags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if !demo.Enabled() {
				return fmt.Errorf("refusing to reset: DEMO_MODE is not true")
			}
			if !cmd.Bool("yes") {
				return fmt.Errorf("this deletes all data; re-run as `bureaucat --yes demoreset` to confirm")
			}
			o := seedOptionsFrom(cmd, "")
			if o.dbURL == "" {
				return fmt.Errorf("database-url is required (use --database-url or DATABASE_URL env var)")
			}
			if o.adminPassword == "" {
				b := make([]byte, 12)
				if _, err := rand.Read(b); err != nil {
					return err
				}
				o.adminPassword = hex.EncodeToString(b)
			}
			if err := wipeDatabase(ctx, o.dbURL); err != nil {
				return err
			}
			return populate(ctx, o)
		},
	}
}

// wipeDatabase deletes uploaded objects and truncates every table except
// migrations and settings, so branding/SSO/assistant config survive a reset.
func wipeDatabase(ctx context.Context, dbURL string) error {
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer pool.Close()

	fmt.Println("Deleting uploaded files...")
	svc, err := uploads.NewService(uploads.Config{
		S3Endpoint:  os.Getenv("S3_ENDPOINT"),
		BucketName:  os.Getenv("FILES_BUCKET_NAME"),
		AccessKeyID: os.Getenv("FILES_BUCKET_ACCESS_KEY_ID"),
		SecretKey:   os.Getenv("FILES_BUCKET_SECRET_ACCESS_KEY"),
		Region:      os.Getenv("S3_REGION"),
	})
	if err != nil {
		return fmt.Errorf("failed to create upload service: %w", err)
	}
	names, err := queryStrings(ctx, pool, `SELECT stored_name FROM uploads WHERE stored_name NOT LIKE $1`, seedUploadPrefix+"%")
	if err != nil {
		return fmt.Errorf("failed to list uploads: %w", err)
	}
	for _, n := range names {
		if err := svc.DeleteFile(n); err != nil {
			fmt.Printf("  Warning: %v\n", err)
		}
	}

	fmt.Println("Truncating tables...")
	tables, err := queryStrings(ctx, pool, `SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename NOT IN ('schema_migrations', 'settings')`)
	if err != nil {
		return fmt.Errorf("failed to list tables: %w", err)
	}
	quoted := make([]string, len(tables))
	for i, t := range tables {
		quoted[i] = pgx.Identifier{t}.Sanitize()
	}
	if _, err := pool.Exec(ctx, "TRUNCATE "+strings.Join(quoted, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
		return fmt.Errorf("failed to truncate tables: %w", err)
	}
	// new_user_defaults points at project IDs that no longer exist.
	if _, err := pool.Exec(ctx, `DELETE FROM settings WHERE key = 'new_user_defaults'`); err != nil {
		return fmt.Errorf("failed to clear new user defaults: %w", err)
	}
	return nil
}

func queryStrings(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) ([]string, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
