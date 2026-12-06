//go:build integration

package integration

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	postgresImage = "postgres:18.1-alpine3.23"
	mailpitImage  = "axllent/mailpit:v1.31.3"
	rustfsImage   = "rustfs/rustfs:latest"

	s3Region    = "us-east-1"
	s3Bucket    = "bureaucat"
	s3AccessKey = "bureaucat-test"
	s3SecretKey = "bureaucat-test-secret"
)

type stack struct {
	containers []testcontainers.Container
	certDir    string

	dbURL      string
	s3Endpoint string
	mailpitURL string
	smtpHost   string
	smtpPort   int
	caFile     string
}

func (s *stack) terminate(ctx context.Context) {
	for _, c := range s.containers {
		_ = c.Terminate(ctx)
	}
	if s.certDir != "" {
		os.RemoveAll(s.certDir)
	}
}

// startStack starts Postgres, Mailpit (STARTTLS with a throwaway CA) and RustFS with a bucket.
func startStack(ctx context.Context) (*stack, error) {
	s := &stack{}

	pg, err := postgres.Run(ctx, postgresImage,
		postgres.WithDatabase("bureaucat"),
		postgres.WithUsername("bureaucat"),
		postgres.WithPassword("bureaucat"),
		postgres.BasicWaitStrategies(),
	)
	if pg != nil {
		s.containers = append(s.containers, pg)
	}
	if err != nil {
		return s, fmt.Errorf("postgres: %w", err)
	}
	if s.dbURL, err = pg.ConnectionString(ctx, "sslmode=disable"); err != nil {
		return s, err
	}

	if s.certDir, err = os.MkdirTemp("", "bureaucat-it-certs-"); err != nil {
		return s, err
	}
	if err := writeCerts(s.certDir); err != nil {
		return s, fmt.Errorf("certs: %w", err)
	}
	s.caFile = filepath.Join(s.certDir, "ca.pem")

	mp, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        mailpitImage,
			ExposedPorts: []string{"1025/tcp", "8025/tcp"},
			Env: map[string]string{
				"MP_SMTP_TLS_CERT":        "/certs/cert.pem",
				"MP_SMTP_TLS_KEY":         "/certs/key.pem",
				"MP_SMTP_AUTH_ACCEPT_ANY": "1",
			},
			Files: []testcontainers.ContainerFile{
				{HostFilePath: filepath.Join(s.certDir, "cert.pem"), ContainerFilePath: "/certs/cert.pem", FileMode: 0o644},
				{HostFilePath: filepath.Join(s.certDir, "key.pem"), ContainerFilePath: "/certs/key.pem", FileMode: 0o644},
			},
			WaitingFor: wait.ForHTTP("/livez").WithPort("8025/tcp").WithStartupTimeout(time.Minute),
		},
		Started: true,
	})
	if mp != nil {
		s.containers = append(s.containers, mp)
	}
	if err != nil {
		return s, fmt.Errorf("mailpit: %w", err)
	}
	if s.mailpitURL, err = mp.PortEndpoint(ctx, "8025/tcp", "http"); err != nil {
		return s, err
	}
	smtpAddr, err := mp.PortEndpoint(ctx, "1025/tcp", "")
	if err != nil {
		return s, err
	}
	host, port, err := net.SplitHostPort(smtpAddr)
	if err != nil {
		return s, err
	}
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return s, fmt.Errorf("mailpit is reachable at %q, but the test certificate only covers localhost", host)
	}
	s.smtpHost = host
	if s.smtpPort, err = strconv.Atoi(port); err != nil {
		return s, err
	}

	fs, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        rustfsImage,
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{
				"RUSTFS_ACCESS_KEY": s3AccessKey,
				"RUSTFS_SECRET_KEY": s3SecretKey,
				"RUSTFS_VOLUMES":    "/data",
				"RUSTFS_ADDRESS":    ":9000",
			},
			WaitingFor: wait.ForHTTP("/").WithPort("9000/tcp").
				WithStatusCodeMatcher(func(int) bool { return true }).
				WithStartupTimeout(time.Minute),
		},
		Started: true,
	})
	if fs != nil {
		s.containers = append(s.containers, fs)
	}
	if err != nil {
		return s, fmt.Errorf("rustfs: %w", err)
	}
	if s.s3Endpoint, err = fs.PortEndpoint(ctx, "9000/tcp", "http"); err != nil {
		return s, err
	}
	if err := createBucket(ctx, s.s3Endpoint); err != nil {
		return s, fmt.Errorf("create bucket: %w", err)
	}

	return s, nil
}

// createBucket retries because RustFS can answer HTTP before its storage is ready.
func createBucket(ctx context.Context, endpoint string) error {
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(endpoint),
		Region:       s3Region,
		Credentials:  credentials.NewStaticCredentialsProvider(s3AccessKey, s3SecretKey, ""),
		UsePathStyle: true,
	})
	var err error
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if _, err = client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(s3Bucket)}); err == nil {
			return nil
		}
	}
	return err
}

// writeCerts creates a throwaway CA and a localhost server cert signed by it.
func writeCerts(dir string) error {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "bureaucat integration CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return err
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}

	return errors.Join(
		writePEM(filepath.Join(dir, "ca.pem"), "CERTIFICATE", caDER),
		writePEM(filepath.Join(dir, "cert.pem"), "CERTIFICATE", leafDER),
		writePEM(filepath.Join(dir, "key.pem"), "EC PRIVATE KEY", keyDER),
	)
}

func writePEM(path, typ string, der []byte) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o644)
}
