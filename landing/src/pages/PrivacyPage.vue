<script setup lang="ts">
import ProsePage from "../components/ProsePage.vue";
</script>

<template>
  <ProsePage eyebrow="Privacy" title="Privacy Policy" meta="Effective 30 November 2026">
    <p>BureauCat is open-source software. This policy explains what data the BureauCat project handles on the services it runs itself: this website (<code>www.bureaucat.org</code>) and the public demo instance linked from it. It does not cover copies of BureauCat that other people or organisations host.</p>

    <h2>Self-hosted instances</h2>
    <p>When you self-host BureauCat, all data stays on your infrastructure and the organisation running the instance is responsible for it. The software does not send analytics, telemetry, usage data or content back to the BureauCat project.</p>

    <h2>This website</h2>
    <p>The website is a static page. It uses Cloudflare Web Analytics, which is cookieless and does not track you across sites, to count page views. It uses no tracking cookies and no advertising; fonts are served from this domain. Your theme preference (light or dark) is stored in your browser's local storage and never leaves your device. Like most web servers, ours may record standard request logs (IP address, user agent, requested URL and time) for security and troubleshooting. These logs are kept for a limited time and are not used to profile visitors.</p>

    <h2>Demo instance</h2>
    <p>The demo instance signs you in to a shared demo account with one click, so you do not need to give us any personal information to try it. Everything you add there, including projects, tasks, comments and files, is visible to every other visitor using the demo account, and all data is wiped and reseeded every night at 12:00 AM IST. A sign-in cookie keeps you logged in; it is used only for authentication.</p>
    <p>If you choose to create your own account on the demo instance instead, we store what is needed to run it: your name, username, email address and a bcrypt hash of your password. If you sign in with a third-party provider such as Google, we receive your basic profile (name and email) from that provider. Email notifications are off unless you turn them on. Either way, the demo is for evaluation: do not store confidential or sensitive information in it.</p>

    <h2>Sharing</h2>
    <p>We do not sell, rent or share personal data with third parties for marketing. Data is disclosed only when required by law, or to the hosting providers that run the infrastructure.</p>

    <h2>Your rights</h2>
    <p>You can ask us to access, correct or delete the personal data we hold about you by emailing <a href="mailto:shenoy.ameya@gmail.com">shenoy.ameya@gmail.com</a>. Depending on where you live, you may have further rights under laws such as the GDPR or India's Digital Personal Data Protection Act, 2023.</p>

    <h2>Changes</h2>
    <p>If this policy changes, the updated version will be posted on this page with a new effective date. Questions? Email <a href="mailto:shenoy.ameya@gmail.com">shenoy.ameya@gmail.com</a>.</p>
  </ProsePage>
</template>
