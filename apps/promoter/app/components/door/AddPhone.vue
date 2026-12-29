<script setup lang="ts">
import { Smartphone } from 'lucide-vue-next'
import { storeToRefs } from 'pinia'
import { renderSVG } from 'uqr'
import { useDoorStore } from '~/stores/door'
import type { ApiError } from '~/types/event'
import type { DoorDevice, DoorPairing } from '~/types/door'
import { addressProblem, pairLink } from '~/utils/doorInstall'
import { keyFingerprint } from '~/utils/sealed/keys'

/**
 * Staff side of pairing: a one-time QR code that sets up another phone for
 * this event, so nobody signs in to the admin on a door phone. The device
 * list is asked every few seconds until a phone shows up in it. Someone else
 * may have used the code first, so the manager confirms it is their phone.
 */
const props = defineProps<{ eventId: string, suggestedLabel: string }>()
const store = useDoorStore()
const { devices } = storeToRefs(store)
const uid = useId()

const POLL_MS = 10_000
const label = ref('')
const touched = ref(false)
watch(() => props.suggestedLabel, (l) => {
  if (!touched.value) label.value = l
}, { immediate: true })

const pairing = shallowRef<DoorPairing | null>(null)
const name = ref('')
/** The phone that used the code, until the manager says whose it is. */
const joined = shallowRef<DoorDevice | null>(null)
const done = ref('')
const error = ref('')
const busy = ref(false)
const expired = ref(false)
const problem = ref<ReturnType<typeof addressProblem>>(null)
const link = computed(() => (pairing.value ? pairLink(location.origin, pairing.value.code) : ''))
// Drawn in this browser; never sent to a QR service.
const qr = computed(() => (link.value ? renderSVG(link.value, { border: 2 }) : ''))
onMounted(() => (problem.value = addressProblem(new URL(location.href))))

let timer: ReturnType<typeof setInterval> | undefined
function stop() {
  clearInterval(timer)
}
onBeforeUnmount(stop)
watch(() => props.eventId, () => {
  stop()
  pairing.value = null
  joined.value = null
  done.value = ''
})

async function create() {
  busy.value = true
  error.value = ''
  done.value = ''
  try {
    pairing.value = await store.createPairing(label.value, props.eventId)
    name.value = label.value.trim()
    expired.value = false
    touched.value = false
    stop()
    timer = setInterval(check, POLL_MS)
  } catch (e) {
    const code = (e as ApiError).error
    error.value = code === 'event_purged'
      ? 'Guest names for this event were erased, so there is no list for the door.'
      : code === 'event_over'
        ? 'This event is over, so no more phones can be set up for it.'
        : 'Could not make a setup code. Check the name (1–80 characters) and try again.'
  } finally {
    busy.value = false
  }
}

async function check() {
  const p = pairing.value
  if (!p) return
  await store.fetchDevices().catch(() => undefined)
  if (pairing.value !== p) return
  const phone = devices.value.find(d => d.id === p.id)
  if (phone) {
    stop()
    pairing.value = null
    joined.value = phone
  } else if (Date.parse(p.expires_at) <= Date.now()) {
    stop()
    expired.value = true
  }
}

function accept() {
  joined.value = null
  done.value = `${name.value} is set up. It opens the guest list with the staff PIN.`
}

async function refuse() {
  const phone = joined.value
  if (!phone) return
  busy.value = true
  error.value = ''
  try {
    await store.revokeDevice(phone.id)
    joined.value = null
    done.value = `${phone.label} was revoked and cannot log in. Make a new code for your phone.`
  } catch {
    error.value = `Could not revoke ${phone.label}. Check the connection and try again.`
  } finally {
    busy.value = false
  }
}

async function cancel() {
  const p = pairing.value
  if (!p) return
  busy.value = true
  try {
    if (!expired.value) await store.revokeDevice(p.id) // cancels an unused code
    stop()
    pairing.value = null
  } catch {
    error.value = 'Could not cancel the code. It stops working by itself after 10 minutes.'
  } finally {
    busy.value = false
  }
}
const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
</script>

<template>
  <section class="hud-card glass add" :aria-labelledby="`${uid}-h`" data-testid="door-add-phone">
    <h2 :id="`${uid}-h`" class="section-lbl" style="margin:0;"><Smartphone class="ic" aria-hidden="true" /> ADD A DOOR PHONE</h2>
    <p v-if="problem" class="warn" data-testid="door-address-problem">
      <template v-if="problem === 'local'">Phones can't open this address (it only works on this computer). </template>
      <template v-else>The door needs an https:// address for the camera and for working offline. </template>
      Open KlubHub at its public https:// address, then add the phone from there.
    </p>
    <p v-if="done" role="status" class="ok">{{ done }}</p>
    <p v-if="error" role="alert" class="err">{{ error }}</p>

    <div v-if="joined" class="joined" data-testid="door-joined">
      <p role="status" class="txt">
        <strong>A phone used the code for {{ joined.label }}. Is it yours?</strong>
        <template v-if="joined.public_key"> Your phone shows this key fingerprint below the PIN pad:</template>
        <template v-else> Your phone now asks for the door PIN.</template>
      </p>
      <p v-if="joined.public_key" class="fp" data-testid="door-joined-fp">{{ keyFingerprint(joined.public_key) }}</p>
      <p class="txt">If your phone says the code does not work, or shows something else, another phone got in first: revoke it.</p>
      <div class="row">
        <button type="button" class="btn-hud btn-hud-cta" style="min-height:44px;" :disabled="busy" @click="accept">YES, IT'S MY PHONE</button>
        <button type="button" class="btn-hud btn-hud-ghost" style="min-height:44px;color:var(--color-error);" :disabled="busy" @click="refuse">NO, REVOKE IT</button>
      </div>
    </div>
    <form v-else-if="!pairing" class="row" @submit.prevent="create">
      <div style="display:grid;gap:4px;min-width:0;flex:1;">
        <label :for="`${uid}-l`" class="section-lbl">PHONE NAME</label>
        <input :id="`${uid}-l`" v-model="label" class="hud-input" maxlength="80" required @input="touched = true">
      </div>
      <button type="submit" class="btn-hud btn-hud-cta" style="min-height:44px;align-self:end;" :disabled="busy || !label.trim()">SHOW SETUP CODE</button>
    </form>
    <template v-else-if="expired">
      <p role="status" class="txt">The code for {{ name }} expired.</p>
      <div class="row">
        <button type="button" class="btn-hud btn-hud-cta" style="min-height:44px;" :disabled="busy" @click="create">NEW CODE</button>
        <button type="button" class="btn-hud btn-hud-ghost" style="min-height:44px;" @click="cancel">CLOSE</button>
      </div>
    </template>
    <div v-else class="pair">
      <!-- eslint-disable-next-line vue/no-v-html -- SVG drawn by uqr from our own link -->
      <div class="qr" role="img" :aria-label="`QR code that sets up ${name}`" v-html="qr" />
      <div style="display:grid;gap:8px;align-content:start;min-width:0;">
        <p class="txt"><strong>Scan this with the camera of {{ name }}</strong> and follow the steps on the phone.</p>
        <p class="txt">Or open <span class="mono">/door</span> on the phone and type:</p>
        <p class="code" data-testid="door-pair-code">{{ pairing.code }}</p>
        <p class="txt">Works for one phone, until {{ clock(pairing.expires_at) }}. The phone still needs the staff PIN, and works for this event only.</p>
        <div class="row">
          <ExportCopyButton :text="link" label="Copy the setup link" caption="COPY LINK" />
          <button type="button" class="btn-hud btn-hud-ghost btn-hud-sm" style="min-height:44px;" :disabled="busy" @click="cancel">CANCEL</button>
        </div>
        <p role="status" class="txt">Waiting for the phone…</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.add {
  padding: 14px;
  display: grid;
  gap: 10px;
  min-width: 0;
}
.ic {
  width: 14px;
  height: 14px;
  display: inline;
  vertical-align: -2px;
}
.txt {
  margin: 0;
  font-size: 13px;
  color: var(--color-on-surface-variant);
}
.row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.pair {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
}
.pair > :last-child {
  flex: 1 1 240px;
}
.qr {
  width: 200px;
  height: 200px;
  background: #fff;
}
.joined {
  display: grid;
  gap: 10px;
}
.fp {
  margin: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: .06em;
  overflow-wrap: anywhere;
}
.code {
  margin: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: .08em;
  color: var(--color-primary);
}
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.ok, .err, .warn {
  margin: 0;
  padding: 8px 10px;
  font-size: 13px;
  border-left: 3px solid var(--color-primary);
  background: var(--color-surface-container);
}
.err {
  border-left-color: var(--color-error);
}
.warn {
  border-left-color: var(--color-status-archived);
}
</style>
