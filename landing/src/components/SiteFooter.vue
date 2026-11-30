<script setup lang="ts">
import CatLogo from "./CatLogo.vue";
</script>

<template>
  <footer class="border-t border-border/60">
    <div class="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 md:flex-row md:px-6">
      <div class="flex items-center gap-2">
        <CatLogo :size="20" />
        <span class="text-sm text-muted-foreground">BureauCat &copy; 2026</span>
      </div>
      <nav aria-label="Footer" class="flex flex-wrap justify-center gap-x-5 gap-y-2 text-sm text-muted-foreground">
        <a href="/about" class="transition-colors hover:text-foreground">About</a>
        <a href="/self-hosting" class="transition-colors hover:text-foreground">Self-hosting</a>
        <a href="/air-gapped" class="transition-colors hover:text-foreground">Air-gapped</a>
        <a href="/developers" class="transition-colors hover:text-foreground">Developers</a>
        <a href="/contact" class="transition-colors hover:text-foreground">Contact</a>
        <a href="/privacy" class="transition-colors hover:text-foreground">Privacy</a>
      </nav>
      <p class="text-center text-sm text-muted-foreground">
        Crafted by
        <a
          href="https://codingcoffee.dev"
          target="_blank"
          rel="noopener noreferrer"
          class="underline underline-offset-4 transition-colors hover:text-foreground"
        >Ameya Shenoy</a>
      </p>
    </div>
  </footer>
</template>
