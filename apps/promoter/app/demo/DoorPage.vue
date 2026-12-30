<script setup lang="ts">
/** Replaces pages/door.vue in the browser demo (nuxt.config.ts, docs/DEMO.md). */
useHead({ title: 'Door' })
</script>

<template>
  <div>
    <div class="page-header">
      <div>
        <h1 class="page-title">DOOR</h1>
        <div class="page-sub">NOT IN THE DEMO</div>
      </div>
    </div>
    <div class="page-body">
      <section class="glass hud-card" style="padding:24px;max-width:720px;display:grid;gap:14px;font-family:var(--font-data);font-size:14px;">
        <p style="margin:0;">
          On the night, door staff open this page on their phones to scan tickets, find guests by name and count people in and out.
          It keeps working without signal and syncs when the connection is back.
        </p>
        <p style="margin:0;">It needs a camera, a second phone and a server, so it is not part of this browser demo.</p>
        <div style="display:flex;flex-wrap:wrap;gap:8px;">
          <NuxtLink to="/events/e-klubnacht-02/report" class="btn-hud btn-hud-cta" style="min-height:44px;">SEE A DOOR REPORT</NuxtLink>
          <a href="https://github.com/EUN-Records/klubhub" rel="noopener" target="_blank" class="btn-hud btn-hud-ghost" style="min-height:44px;">GET THE FULL APP</a>
        </div>
      </section>
    </div>
  </div>
</template>
