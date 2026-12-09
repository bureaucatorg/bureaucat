<script setup lang="ts">
import ProsePage from "../components/ProsePage.vue";
import { appLink } from "../lib/config";

const quickstart = `# Who am I?
curl -H "Authorization: Bearer $BUREAUCAT_TOKEN" \\
  ${appLink("/api/v1/me")}

# Tasks assigned to me
curl -H "Authorization: Bearer $BUREAUCAT_TOKEN" \\
  ${appLink("/api/v1/me/tasks")}

# Projects I can see
curl -H "Authorization: Bearer $BUREAUCAT_TOKEN" \\
  ${appLink("/api/v1/projects")}`;

const cli = `bureaucat login --url ${appLink("")} --token $BUREAUCAT_TOKEN
bureaucat mytasks
bureaucat projects
bureaucat task create DEVOPS --title "Renew vendor contract"
bureaucat comment DEVOPS-780 "Approved, go ahead"`;
</script>

<template>
  <ProsePage eyebrow="Developers" title="BureauCat for developers">
    <p>Everything in BureauCat is available over a documented REST API. Use it to file tasks from scripts, sync work from other tools, or let an AI agent read and update tasks on your behalf.</p>

    <h2>Resources</h2>
    <ul>
      <li><a :href="appLink('/docs')">API reference</a>: interactive docs for every endpoint</li>
      <li><a href="/openapi.json">OpenAPI spec</a>: machine-readable spec of the REST API (<code>/api/v1/openapi.json</code> on any instance)</li>
      <li><a href="https://github.com/bureaucatorg/bureaucat/releases">Releases</a>: <code>bureaucat</code> binaries for Linux and macOS (amd64, arm64)</li>
      <li><a href="/llms.txt">llms.txt</a>: a summary of BureauCat for AI agents</li>
    </ul>

    <h2>Authentication</h2>
    <p>Create a personal access token under <a :href="appLink('/settings')">Settings</a> in the app. Tokens start with <code>bcat_</code> and are fine-grained: each area (tasks, pages, cycles, modules, views, project settings and more) gets <strong>none</strong>, <strong>read</strong> or <strong>read &amp; write</strong>, and a token can be limited to selected projects. A token never exceeds your own role. Send the token as a Bearer token. All routes live under <code>/api/v1/</code>, and errors come back as JSON with a <code>message</code> field.</p>

    <h2>Quickstart</h2>
    <pre><code>{{ quickstart }}</code></pre>

    <h2>CLI</h2>
    <p>The <code>bureaucat</code> binary is both the server and a command-line client. Download it from <a href="https://github.com/bureaucatorg/bureaucat/releases">GitHub releases</a>, then:</p>
    <pre><code>{{ cli }}</code></pre>

    <h2>Self-hosting</h2>
    <p>Run the binary or the <code>ghcr.io/bureaucatorg/bureaucat</code> container image with PostgreSQL. Set <code>DATABASE_URL</code> and <code>JWT_SECRET</code> (32+ characters), then start it with <code>bureaucat serve --migrate</code>. The web app and API are served from one port (default 1341). See the <a href="/self-hosting">self-hosting guide</a> for the full setup.</p>
  </ProsePage>
</template>
