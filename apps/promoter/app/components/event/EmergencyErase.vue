<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { usePrivacyStore } from '~/stores/privacy'
import { useSessionStore } from '~/stores/session'
import type { ApiError, PromoterEvent } from '~/types/event'

/**
 * EMERGENCY ERASE for owners, on every tab of an event and at any time.
 * Back from SIGN IN AGAIN (?emergency=1) the dialog opens again.
 */
const props = defineProps<{ event: Pick<PromoterEvent, 'id' | 'title' | 'ends_at'> }>()

const store = usePrivacyStore()
const { events } = storeToRefs(store)
const { isOwner } = storeToRefs(useSessionStore())
const privacy = computed(() => events.value[props.event.id] ?? null)
const canErase = computed(() => isOwner.value && !privacy.value?.purged_at)

const open = ref(false)
const busy = ref(false)
const error = ref<ApiError | null>(null)

function start() {
  error.value = null
  open.value = true
  void store.fetchEvent(props.event.id)
}
// As in PrivacyBanner: dropping the query may remount the page, so the intent survives in useState.
const route = useRoute()
const router = useRouter()
const reopen = useState<string | null>('emergency-erase-reopen', () => null)
let unmounted = false
onBeforeUnmount(() => { unmounted = true })
onMounted(async () => {
  if (route.query.emergency === '1') {
    reopen.value = props.event.id
    const { emergency: _drop, ...query } = route.query
    await router.replace({ query, hash: route.hash })
  }
  if (unmounted || reopen.value !== props.event.id) return
  reopen.value = null
  if (canErase.value) start()
})

async function erase(typed: string) {
  busy.value = true
  error.value = null
  try {
    await store.emergencyErase(props.event.id, typed)
    // A full page load, so no guest names stay in this tab's memory.
    await navigateTo('/login?why=erased', { external: true, replace: true })
  } catch (e) {
    error.value = e as ApiError
    busy.value = false
  }
}
</script>

<template>
  <button v-if="canErase" type="button" class="btn-hud btn-hud-ghost" style="color:var(--color-error);min-height:44px;" data-testid="emergency-erase" @click="start">
    EMERGENCY ERASE
  </button>
  <EventEraseDialog
    v-if="canErase || open" v-model:open="open" emergency :title="event.title" :personal-rows="privacy?.personal_rows ?? null" :busy="busy" :error="error"
    :purge-on="null" :ends-at="event.ends_at" @confirm="erase"
  />
</template>
