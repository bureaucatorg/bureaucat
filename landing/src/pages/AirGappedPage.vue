<script setup lang="ts">
import ProsePage from "../components/ProsePage.vue";

const fetchBinary = `VERSION=v0.16.50
BASE=https://github.com/bureaucatorg/bureaucat/releases/download/$VERSION
curl -LO $BASE/bureaucat_linux_amd64.tar.gz
curl -LO $BASE/checksums.txt
sha256sum --ignore-missing -c checksums.txt`;

const fetchImages = `docker pull ghcr.io/bureaucatorg/bureaucat:v0.16.50
docker pull postgres:18.1-alpine3.23
docker pull dxflrs/garage:v2.2.0
docker save -o bureaucat-images.tar \\
  ghcr.io/bureaucatorg/bureaucat:v0.16.50 \\
  postgres:18.1-alpine3.23 \\
  dxflrs/garage:v2.2.0
sha256sum bureaucat-images.tar > bureaucat-images.tar.sha256`;

const inside = `sha256sum -c bureaucat-images.tar.sha256
docker load -i bureaucat-images.tar`;

const run = `tar -xzf bureaucat_linux_amd64.tar.gz
set -a; . ./.env; set +a
./bureaucat serve --migrate`;
</script>

<template>
  <ProsePage eyebrow="Air-gapped" title="Air-Gapped Project Management">
    <p>BureauCat is an open-source task manager that runs on networks with no internet access. It ships as one binary with the web app, database migrations and CLI built in, and sends no telemetry. Approval workflows, the audit log, SSO and the AI assistant are all part of the free, AGPL-3.0 release. There is no enterprise tier and no license file.</p>

    <h2>What you need inside the network</h2>
    <ul>
      <li><strong>The <code>bureaucat</code> binary</strong> for Linux or macOS (amd64 or arm64), or the <code>linux/amd64</code> container image</li>
      <li><strong>PostgreSQL</strong>: developed and tested against PostgreSQL 18</li>
      <li><strong>S3-compatible storage</strong> for attachments, such as <a href="https://garagehq.deuxfleurs.fr/">Garage</a> or <a href="https://rustfs.com/">RustFS</a>, running inside the network</li>
    </ul>

    <h2>1. Collect the files on a connected machine</h2>
    <p>Download a release and verify it against the published checksums:</p>
    <pre><code>{{ fetchBinary }}</code></pre>
    <p>Or, to run with Docker, save the images into a single archive and record its checksum:</p>
    <pre><code>{{ fetchImages }}</code></pre>

    <h2>2. Move them across and verify</h2>
    <p>Copy the files to the isolated network using your approved transfer process, then check them again before use:</p>
    <pre><code>{{ inside }}</code></pre>

    <h2>3. Configure and start</h2>
    <p>Create the <code>.env</code> described in the <a href="/self-hosting">self-hosting guide</a>, pointing <code>DATABASE_URL</code> and <code>S3_ENDPOINT</code> at your internal PostgreSQL and storage. Then start the server; pending migrations run before it accepts traffic.</p>
    <pre><code>{{ run }}</code></pre>
    <p>The first account created on a fresh database becomes the admin.</p>

    <h2>Sign-in without the internet</h2>
    <ul>
      <li><strong>Passwords</strong> work out of the box</li>
      <li><strong>OpenID Connect</strong> providers such as Zitadel, Authentik or Keycloak work when you host them inside the network</li>
      <li><strong>Google</strong> sign-in needs internet access, so leave it off</li>
    </ul>

    <h2>A local AI assistant</h2>
    <p>The built-in assistant can use any OpenAI-compatible endpoint, such as Ollama, vLLM or llama.cpp. Under <strong>Admin → Integrations → Assistant</strong>, pick <em>OpenAI-compatible</em>, set the base URL (for example <code>http://ollama.internal:11434/v1</code>) and choose a model that supports tool calling. The API key is optional. The assistant stays off until you configure it.</p>

    <h2>What connects to what</h2>
    <p>BureauCat sends no telemetry. Apart from optional update checks, every outbound connection is one you configure:</p>
    <ul>
      <li>PostgreSQL and the S3-compatible bucket</li>
      <li>SMTP for email digests, and a Mattermost server for DMs, both optional</li>
      <li>Your SSO provider and AI model endpoint, both optional</li>
    </ul>
    <p>Update checks look for new versions and the release notes shown under <strong>What's new</strong>. Offline, they are skipped quietly and nothing else is affected. You can switch them off under <strong>Admin → General</strong>.</p>

    <h2>Upgrading</h2>
    <p>Repeat steps 1 and 2 with the new version. Back up the PostgreSQL database and the attachment bucket, then swap the binary (or load the new image) and restart. Migrations run on start, and a failed migration stops startup instead of serving an outdated schema.</p>

    <h2>Need help?</h2>
    <p>Open an issue on <a href="https://github.com/bureaucatorg/bureaucat/issues">GitHub</a>, or see the <a href="/self-hosting">self-hosting guide</a> for every environment variable.</p>
  </ProsePage>
</template>
