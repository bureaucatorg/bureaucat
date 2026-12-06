# Releases run only via the GitHub Actions "Release" workflow.

# Show current version from latest git tag
version:
    @git describe --tags --abbrev=0 2>/dev/null || echo "no tags yet"

# Build the Bureaucat CLI binary locally (host go toolchain)
build-cli:
    go build -o ./bureaucat ./cmd/bureaucat

# Run Go unit tests
test *args:
    go test ./... {{args}}

# Run integration tests against throwaway Postgres, Mailpit and RustFS containers (needs a Docker-compatible runtime)
test-integration *args:
    go test -tags integration -count=1 -timeout 15m ./internal/integration/... {{args}}

# Run the Bureaucat CLI without building a binary first
cli *args:
    go run ./cmd/bureaucat {{args}}

# Capture README screenshots into docs/screenshots (needs the app on :1341 with DEMO_MODE=true)
generate-screenshots *args:
    mkdir -p docs/screenshots
    podman build -f scripts/screenshots.Dockerfile -t bureaucat-screenshots scripts
    podman run --rm --network host --user 0:0 -v "$PWD/docs/screenshots:/out:Z" -e DEMO_USER_EMAIL -e DEMO_USER_PASSWORD bureaucat-screenshots {{args}}
