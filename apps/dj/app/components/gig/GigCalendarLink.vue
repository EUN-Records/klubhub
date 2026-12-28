<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useGigStore } from '../../stores/gig'

const store = useGigStore()
const { calendarLink } = storeToRefs(store)
const busy = ref(false)
const message = ref('')
const failed = ref(false)

function say(text: string, isError = false) {
  message.value = text
  failed.value = isError
}

async function load() {
  say('')
  try {
    await store.fetchCalendarLink()
  } catch {
    say('Could not load the calendar link. Try again.', true)
  }
}
onMounted(load)

async function copy(path: string, done: string) {
  try {
    await navigator.clipboard.writeText(`${window.location.origin}${path}`)
    say(done)
  } catch {
    say('Could not copy the link. Allow clipboard access and try again.', true)
  }
}

async function renew() {
  if (!window.confirm('Make a new calendar link? Every calendar that uses an older link stops updating until you give it the new one.')) return
  busy.value = true
  try {
    await store.newCalendarLink()
    say('New link ready. Older links no longer work.')
  } catch {
    say('Could not make a new link. Any older link still works.', true)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="glass" aria-labelledby="cal-link-h" style="padding:14px 16px;margin-bottom:12px;">
    <h2 id="cal-link-h" class="section-lbl" style="margin:0 0 6px;">CALENDAR LINK</h2>
    <p style="margin:0 0 10px;font-size:13px;">
      Anyone with the full link can see where you play, when, your fee and the promoter's email.
      The busy-only link shows just the days you are taken. If a link got into the wrong hands, make a new one.
    </p>
    <div style="display:flex;gap:8px;flex-wrap:wrap;">
      <template v-if="calendarLink?.full">
        <button type="button" class="btn-hud btn-hud-ghost btn-hud-sm" @click="copy(calendarLink.busy, 'Busy-only link copied.')">COPY BUSY-ONLY LINK</button>
        <button type="button" class="btn-hud btn-hud-ghost btn-hud-sm" @click="copy(calendarLink.full, 'Full link copied.')">COPY FULL LINK</button>
      </template>
      <button v-if="calendarLink" type="button" class="btn-hud btn-hud-ghost btn-hud-sm" :disabled="busy" @click="renew">NEW LINK</button>
      <button v-else-if="failed" type="button" class="btn-hud btn-hud-ghost btn-hud-sm" @click="load">RETRY</button>
    </div>
    <p role="status" :style="{ margin: message ? '10px 0 0' : '0', fontSize: '13px', color: failed ? 'var(--color-error)' : undefined }">{{ message }}</p>
  </section>
</template>
