<script setup lang="ts">
/** Add the door to the home screen: a button where the browser offers one, else the steps by hand. */
const props = defineProps<{ prompt: { prompt: () => Promise<unknown> } | null, ios: boolean }>()
const emit = defineEmits<{ used: [] }>()
async function install() {
  // A prompt can be shown only once, whatever the answer.
  await props.prompt?.prompt().catch(() => undefined)
  emit('used')
}
</script>

<template>
  <section class="glass" style="padding:12px 14px;display:grid;gap:8px;" aria-label="Install" data-testid="door-install">
    <button v-if="prompt" type="button" class="btn-hud btn-hud-ghost" style="min-height:64px;font-size:15px;" @click="install">INSTALL THE DOOR APP</button>
    <p v-else style="margin:0;font-size:15px;color:var(--color-on-surface-variant);">
      <template v-if="ios">
        To keep the door on the home screen, tap <strong>Share</strong>, then <strong>Add to Home Screen</strong>. The app there needs its own setup code.
      </template>
      <template v-else>To keep the door on the home screen, open the browser menu and choose <strong>Install</strong> or <strong>Add to Home screen</strong>.</template>
    </p>
  </section>
</template>
