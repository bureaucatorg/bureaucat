<script setup lang="ts">
import ProsePage from "../components/ProsePage.vue";
</script>

<template>
  <ProsePage eyebrow="About" title="About BureauCat">
    <p>BureauCat is an open-source, self-hosted task manager for teams whose work runs on requests and sign-offs. It ships as a single binary and runs on your own servers or on a fully air-gapped network. Purchase requests, access reviews, vendor renewals and everyday to-dos become numbered tasks, such as <code>DEVOPS-780</code>, that move through states you define. The default workflow includes <strong>Approval Pending</strong>, so a sign-off is a column on a board instead of an email thread.</p>

    <h2>What it does</h2>
    <ul>
      <li>Workspaces, projects and numbered tasks with priorities, assignees and followers</li>
      <li>Subtasks, kanban boards, cycles and modules for planning</li>
      <li>Comments with @mentions and attachments, and batched notifications in-app, by email digest or as Mattermost DMs</li>
      <li>An append-only audit log where each entry is SHA-256 hash-chained to the one before it, so tampering is detectable</li>
      <li>An AI assistant that works with cloud or local models, and an MCP server for Claude Code, Codex and other MCP clients</li>
      <li>Single sign-on with Google or any OpenID Connect provider, API tokens, a CLI and a documented REST API</li>
    </ul>

    <h2>Why it exists</h2>
    <p>Bureaucracy is not the problem; bureaucracy that stalls is. BureauCat keeps the useful parts of process, a clear owner, an explicit approval and a record of what happened, while making sure requests keep moving and nothing sits forgotten on someone's desk.</p>

    <h2>Who builds it</h2>
    <p>BureauCat is created and maintained by <a href="https://codingcoffee.dev">Ameya Shenoy</a>, with contributions from the open-source community. The source code, issue tracker and releases live on <a href="https://github.com/bureaucatorg/bureaucat">GitHub</a>.</p>

    <h2>License</h2>
    <p>BureauCat is free software licensed under the <a href="https://www.gnu.org/licenses/agpl-3.0.html">GNU Affero General Public License v3.0</a>. You can run it, study it, change it and share it. If you run a modified version as a network service, the AGPL requires you to offer its source to your users.</p>

    <p>Have a question? See the <a href="/contact">contact page</a>.</p>
  </ProsePage>
</template>
