<script setup lang="ts">
import ProsePage from "../components/ProsePage.vue";

const env = `DATABASE_URL=postgres://bureaucat:change-me@postgres:5432/bureaucat?sslmode=disable
JWT_SECRET=paste-output-of-openssl-rand-hex-32

S3_ENDPOINT=http://garage:3900
FILES_BUCKET_NAME=bureaucat
FILES_BUCKET_ACCESS_KEY_ID=your-access-key-id
FILES_BUCKET_SECRET_ACCESS_KEY=your-secret-access-key`;

const compose = `services:
  app:
    image: ghcr.io/bureaucatorg/bureaucat:latest
    restart: unless-stopped
    ports:
      - 127.0.0.1:1341:1341
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy

  postgres:
    image: postgres:18.1-alpine3.23
    restart: unless-stopped
    environment:
      POSTGRES_USER: bureaucat
      POSTGRES_PASSWORD: change-me
      POSTGRES_DB: bureaucat
    volumes:
      - ./postgres-data:/var/lib/postgresql/18/docker
    healthcheck:
      test: pg_isready -U bureaucat -d bureaucat
      interval: 10s
      retries: 5`;

const binary = `curl -LO https://github.com/bureaucatorg/bureaucat/releases/latest/download/bureaucat_linux_amd64.tar.gz
curl -LO https://github.com/bureaucatorg/bureaucat/releases/latest/download/checksums.txt
sha256sum --ignore-missing -c checksums.txt
tar -xzf bureaucat_linux_amd64.tar.gz
set -a; . ./.env; set +a
./bureaucat serve --migrate`;

const upgrade = `docker compose pull
docker compose up -d`;
</script>

<template>
  <ProsePage eyebrow="Self-hosting" title="Self Hosting BureauCat">
    <p>BureauCat ships as one binary with the web app and database migrations built in. You bring PostgreSQL and an S3-compatible bucket for attachments; everything else is served from a single port. Running on a network with no internet access? See the <a href="/air-gapped">air-gapped install guide</a>.</p>

    <h2>What you need</h2>
    <ul>
      <li><strong>PostgreSQL</strong>: the app is developed and tested against PostgreSQL 18</li>
      <li><strong>S3-compatible storage</strong> such as Amazon S3, or an open-source alternative like <a href="https://rustfs.com/">RustFS</a> or <a href="https://garagehq.deuxfleurs.fr/">Garage</a>, with the bucket already created. The server checks the bucket on startup and will not start without it.</li>
      <li><strong>A reverse proxy with HTTPS</strong> in front of port 1341. Sign-in cookies are marked <code>Secure</code>, so plain HTTP will not keep you signed in. For live canvases, the proxy must pass WebSocket upgrades and the original <code>Host</code> header.</li>
    </ul>

    <h2>1. Configure</h2>
    <p>Create a <code>.env</code> file. Generate the JWT secret with <code>openssl rand -hex 32</code> and keep the file out of version control.</p>
    <pre><code>{{ env }}</code></pre>

    <h2>2a. Run with Docker Compose</h2>
    <p>The <code>ghcr.io/bureaucatorg/bureaucat</code> image (<code>linux/amd64</code>) runs <code>bureaucat serve --migrate</code> by default, so migrations apply on every start. Pin a release tag such as <code>v0.16.47</code> instead of <code>latest</code> for predictable upgrades.</p>
    <pre><code>{{ compose }}</code></pre>

    <h2>2b. Or run the binary</h2>
    <p>Release archives are published for Linux and macOS on amd64 and arm64, with a <code>checksums.txt</code> to verify them.</p>
    <pre><code>{{ binary }}</code></pre>

    <h2>3. Create the admin account</h2>
    <p>Open the app and sign up. The first account created on a fresh database becomes the admin. From the admin panel you can then set up:</p>
    <ul>
      <li>Single sign-on with Google or any OpenID Connect provider, optionally limited to your email domains</li>
      <li>SMTP for email digests, and a Mattermost bot for DM notifications</li>
      <li>Default projects and role for new users, and custom branding</li>
      <li>The AI assistant's provider, model and API key, including a local OpenAI-compatible endpoint such as Ollama</li>
    </ul>

    <h2>Environment variables</h2>
    <ul>
      <li><code>DATABASE_URL</code> (required): PostgreSQL connection string</li>
      <li><code>JWT_SECRET</code> (required): signing key, 32+ characters</li>
      <li><code>S3_ENDPOINT</code>, <code>FILES_BUCKET_NAME</code>, <code>FILES_BUCKET_ACCESS_KEY_ID</code>, <code>FILES_BUCKET_SECRET_ACCESS_KEY</code> (required): attachment storage</li>
      <li><code>S3_REGION</code>: signing region, default <code>garage</code>; set e.g. <code>us-east-1</code> for RustFS</li>
      <li><code>MAX_UPLOAD_SIZE</code>: max attachment size in bytes, default 10 MB</li>
      <li><code>API_PORT</code> / <code>API_HOST</code>: listen address, default <code>0.0.0.0:1341</code></li>
      <li><code>ACCESS_TOKEN_EXPIRY_MINS</code> / <code>REFRESH_TOKEN_EXPIRY_DAYS</code>: session lifetimes, default 5 minutes and 7 days</li>
    </ul>

    <h2>Upgrading and backups</h2>
    <p>Pull the new image (or swap the binary) and restart; pending migrations run before the server accepts traffic, and a failed migration stops startup instead of serving an outdated schema.</p>
    <pre><code>{{ upgrade }}</code></pre>
    <p>Back up two things: the PostgreSQL database (for example with <code>pg_dump</code>) and the attachment bucket. Migrations are tested before every release, but we still recommend taking a backup before you upgrade.</p>

    <h2>Need help?</h2>
    <p>Open an issue on <a href="https://github.com/bureaucatorg/bureaucat/issues">GitHub</a>, or see the <a href="/developers">developer guide</a> for the API and CLI.</p>
  </ProsePage>
</template>
