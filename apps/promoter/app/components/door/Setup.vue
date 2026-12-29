<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useDoorStore } from '~/stores/door'
import type { ApiError } from '~/types/event'

/**
 * The phone's side of pairing: use a code from the event's DOOR tab. On an
 * iPhone a home-screen app does not share storage with Safari, so there the
 * app is added first and the code is typed inside it.
 */
const props = defineProps<{ code: string, installFirst: boolean }>()
const emit = defineEmits<{ done: [], keep: [] }>()
const store = useDoorStore()
const { device, queued } = storeToRefs(store)
const uid = useId()

const typed = ref('')
const here = ref(false)
watch(() => props.code, c => (typed.value = c), { immediate: true })
const busy = ref(false)
const error = ref('')
const ERRORS: Record<string, string> = {
  invalid_link: 'This code does not work. It may be mistyped, already used or older than 10 minutes. Ask the manager for a new one, and to revoke any phone that already used this one.',
  event_purged: 'Guest names for this event were erased, so there is no list for the door.',
  network_error: 'No connection. Setting up a phone needs the internet.',
}

async function pair() {
  if (queued.value && !window.confirm(`${queued.value} door actions on this phone have not synced yet and will be lost. Set it up again anyway?`)) return
  busy.value = true
  error.value = ''
  try {
    await store.pairDevice(typed.value.trim())
    emit('done')
  } catch (e) {
    const err = e as ApiError
    error.value = err.status === 429 ? 'Too many tries. Wait a minute, then try again.' : ERRORS[err.error] ?? 'Could not set up this phone. Try again.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="glass setup" :aria-labelledby="`${uid}-h`" data-testid="door-setup">
    <h2 :id="`${uid}-h`" class="section-lbl" style="margin:0;">SET UP THIS PHONE</h2>
    <template v-if="installFirst && code && !here">
      <ol class="steps">
        <li>Tap <strong>Share</strong>, then <strong>Add to Home Screen</strong>.</li>
        <li>Open <strong>Door</strong> from the home screen.</li>
        <li>Type this code there:</li>
      </ol>
      <p class="code">{{ code }}</p>
      <button type="button" class="btn-hud btn-hud-ghost big" @click="here = true">USE THE BROWSER INSTEAD</button>
    </template>
    <template v-else>
      <p v-if="device" class="txt">
        This phone is already the door device <strong>{{ device.label }}</strong> for <strong>{{ device.event.title }}</strong>. The new setup replaces it.
      </p>
      <form style="display:grid;gap:10px;" @submit.prevent="pair">
        <label :for="`${uid}-c`" class="section-lbl">SETUP CODE</label>
        <input
          :id="`${uid}-c`" v-model="typed" class="hud-input code-in" required maxlength="14" placeholder="XXXXX-XXXXX" autocomplete="off"
          autocapitalize="characters" autocorrect="off" spellcheck="false" :aria-describedby="error ? `${uid}-e` : undefined"
        >
        <p v-if="error" :id="`${uid}-e`" role="alert" class="err">{{ error }}</p>
        <button type="submit" class="btn-hud btn-hud-cta big" :disabled="busy || !typed.trim()">{{ busy ? 'SETTING UP…' : 'SET UP THIS PHONE' }}</button>
      </form>
      <button v-if="device" type="button" class="btn-hud btn-hud-ghost big" @click="emit('keep')">KEEP {{ device.label.toUpperCase() }}</button>
      <p class="txt">
        A manager gets the code at <strong>EVENTS → the night → DOOR → ADD A DOOR PHONE</strong>.
        You are the manager? <a href="/events">Open events</a>.
      </p>
    </template>
  </section>
</template>

<style scoped>
.setup {
  padding: 14px;
  display: grid;
  gap: 12px;
}
.txt, .err {
  margin: 0;
  font-size: 16px;
}
.txt {
  color: var(--color-on-surface-variant);
}
.txt a {
  color: var(--color-primary);
  text-decoration: underline;
}
.err {
  color: var(--color-error);
}
.steps {
  margin: 0;
  padding-left: 22px;
  display: grid;
  gap: 8px;
  font-size: 17px;
  list-style: decimal;
}
.code, .code-in {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-weight: 700;
  letter-spacing: .08em;
}
.code {
  margin: 0;
  font-size: 26px;
  text-align: center;
  color: var(--color-primary);
}
.code-in {
  min-height: 72px;
  font-size: 22px;
  text-transform: uppercase;
}
.big {
  min-height: 72px;
  height: auto;
  font-size: 16px;
  white-space: normal;
}
</style>
