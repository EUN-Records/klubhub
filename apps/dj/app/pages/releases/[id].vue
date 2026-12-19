<script setup lang="ts">
// /releases/[id] — one release: its workflow state, deadlines, platform links
// and the promo checklist.

import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useReleaseStore } from '~/stores/releases'
import { RELEASE_STATUS_LABELS, type ReleasePlatform, type ReleaseStatus } from '~/types/release'
import ReleaseStatusStepper from '~/components/release/ReleaseStatusStepper.vue'
import ReleaseDeadlineList from '~/components/release/ReleaseDeadlineList.vue'
import ReleaseLinkList from '~/components/release/ReleaseLinkList.vue'
import ReleaseChecklist from '~/components/release/ReleaseChecklist.vue'

const route = useRoute()
const store = useReleaseStore()
const { current, deadlines, links, checklist, error } = storeToRefs(store)

const busy = ref(false)
// The page's own load state: the store's `loading` also flips on list refreshes after a status
// change, and keying the editors on it would unmount them and drop their drafts.
const state = ref<'loading' | 'ready' | 'failed'>('loading')
const id = computed(() => String(route.params.id ?? ''))

async function load(): Promise<void> {
  state.value = 'loading'
  busy.value = true
  const release = await store.fetchRelease(id.value)
  const lists = release
    ? await Promise.all([
      store.fetchDeadlines(id.value),
      store.fetchLinks(id.value),
      store.fetchChecklist(id.value),
    ])
    : []
  state.value = release && lists.every((l) => l !== null) ? 'ready' : 'failed'
  busy.value = false
}

onMounted(load)

// Holds `busy` through a change and its refresh, so the controls stay disabled until the
// list on screen is the one that change produced.
async function run(change: () => Promise<unknown>): Promise<boolean> {
  busy.value = true
  try {
    const result = await change()
    return result !== null && result !== false
  } finally {
    busy.value = false
  }
}

const move = (status: ReleaseStatus) => run(() => store.transitionRelease(id.value, status))
const addDeadline = (name: string, dueDate: string) => run(() => store.addDeadline(id.value, name, dueDate))
const completeDeadline = (deadlineId: string) => run(() => store.completeDeadline(id.value, deadlineId))
const removeDeadline = (deadlineId: string) => run(() => store.removeDeadline(id.value, deadlineId))
const saveLink = (platform: ReleasePlatform, url: string) => run(() => store.setLink(id.value, platform, url))
const removeLink = (platform: ReleasePlatform) => run(() => store.removeLink(id.value, platform))
const addStep = (label: string) => run(() => store.addChecklistItem(id.value, label))
const toggleStep = (itemId: string, done: boolean) => run(() => store.toggleChecklistItem(id.value, itemId, done))
const removeStep = (itemId: string) => run(() => store.removeChecklistItem(id.value, itemId))
const saveAsDefault = () => run(() => store.saveChecklistAsTemplate(id.value))
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <header class="px-4 pt-6 pb-4 border-b border-outline/40">
      <h1 class="font-terminal text-lg tracking-terminal uppercase">
        {{ current?.title ?? 'Release' }}
      </h1>
      <p v-if="current" class="font-terminal text-[9px] uppercase tracking-terminal text-tertiary">
        {{ current.artists || 'no artists yet' }} · {{ RELEASE_STATUS_LABELS[current.status] }} ·
        {{ current.release_date }}
      </p>
    </header>

    <p v-if="error" class="px-4 py-2 text-[10px] uppercase tracking-terminal text-error">
      {{ error }}
    </p>

    <section v-if="state === 'loading'" class="px-4 py-6 font-terminal text-[10px] uppercase tracking-terminal text-tertiary">
      Loading release…
    </section>

    <section v-else-if="state === 'failed'" class="px-4 py-6">
      <button
        type="button"
        class="px-2 py-1 border border-primary text-primary font-terminal text-[9px] uppercase tracking-terminal"
        data-testid="release-retry"
        @click="load"
      >
        Retry
      </button>
    </section>

    <section v-else-if="current" class="px-4 py-4 space-y-4">
      <ReleaseStatusStepper :status="current.status" :busy="busy" @change="move" />

      <ReleaseDeadlineList
        :deadlines="deadlines"
        :busy="busy"
        @add="addDeadline"
        @complete="completeDeadline"
        @remove="removeDeadline"
      />

      <ReleaseLinkList :links="links" :busy="busy" @save="saveLink" @remove="removeLink" />

      <ReleaseChecklist
        :items="checklist"
        :busy="busy"
        @add="addStep"
        @toggle="toggleStep"
        @remove="removeStep"
        @save-as-default="saveAsDefault"
      />
    </section>
  </div>
</template>
