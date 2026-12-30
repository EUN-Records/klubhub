<script setup lang="ts">
// /releases — the release planner (Phase 6): every planned release, ordered
// by release date, with the overdue ones flagged. The timeline strip shows
// the release dates and their deadlines on one row.

import { computed, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { Plus } from 'lucide-vue-next'
import { useReleaseStore } from '~/stores/releases'
import { isReleaseOverdue, type Deadline, type ReleaseInput } from '~/types/release'
import ReleaseFormDialog from '~/components/release/ReleaseFormDialog.vue'
import ReleaseListRow from '~/components/release/ReleaseListRow.vue'

useHead({ title: 'Releases: KlubHub DJ' })

const store = useReleaseStore()
const { releases, loading, error } = storeToRefs(store)

const formOpen = ref(false)
const timelineDeadlines = ref<Array<{ releaseId: string; releaseTitle: string; deadline: Deadline }>>([])

const overdueCount = computed(() => releases.value.filter((r) => isReleaseOverdue(r)).length)

// The timeline strip: the release dates and every deadline, soonest first.
const timelineItems = computed(() => {
  const releaseItems = releases.value.map((release) => ({
    key: `release-${release.id}`,
    date: release.release_date,
    label: release.title,
    to: `/releases/${release.id}`,
  }))
  const deadlineItems = timelineDeadlines.value.map(({ releaseId, releaseTitle, deadline }) => ({
    key: `deadline-${deadline.id}`,
    date: deadline.due_date,
    label: `${releaseTitle}: ${deadline.name}`,
    to: `/releases/${releaseId}`,
  }))
  return [...releaseItems, ...deadlineItems].sort((a, b) => a.date.localeCompare(b.date))
})

async function load(): Promise<void> {
  await store.fetchReleases()
  timelineDeadlines.value = await store.fetchDeadlineTimeline()
}

onMounted(load)

const create = async (input: ReleaseInput) => (await store.createRelease(input)) !== null
</script>

<template>
  <div class="min-h-screen bg-background text-foreground">
    <header class="px-4 pt-6 pb-4 border-b border-outline/40">
      <div class="flex items-center justify-between">
        <div>
          <h1 class="font-terminal text-lg tracking-terminal uppercase">Releases</h1>
          <p class="font-terminal text-[9px] uppercase tracking-terminal text-tertiary">
            {{ releases.length }} planned · {{ overdueCount }} overdue
          </p>
        </div>
        <button
          type="button"
          class="flex items-center gap-1 px-3 py-2 border border-primary text-primary text-[9px] uppercase tracking-terminal hover:bg-primary hover:text-background transition-colors"
          data-testid="new-release"
          @click="formOpen = true"
        >
          <Plus class="w-3 h-3" /> New
        </button>
      </div>
    </header>

    <p v-if="error" class="px-4 py-2 text-[10px] uppercase tracking-terminal text-error">
      {{ error }}
    </p>

    <section v-if="timelineItems.length" class="px-4 py-3 border-b border-outline/40">
      <p class="font-terminal text-[8px] uppercase tracking-terminal text-tertiary mb-2">
        timeline_view
      </p>
      <div class="flex gap-2 overflow-x-auto pb-1">
        <NuxtLink
          v-for="item in timelineItems"
          :key="item.key"
          :to="item.to"
          class="shrink-0 px-2 py-1 border border-outline/60 font-terminal text-[9px] uppercase tracking-terminal text-tertiary hover:text-primary hover:border-primary"
        >
          {{ item.date.slice(0, 10) }} · {{ item.label }}
        </NuxtLink>
      </div>
    </section>

    <section v-if="loading" class="px-4 py-6 font-terminal text-[10px] uppercase tracking-terminal text-tertiary">
      Loading releases…
    </section>

    <section v-else-if="!releases.length" class="px-4 py-6 font-terminal text-[10px] uppercase tracking-terminal text-tertiary">
      No releases yet. Plan your first one.
    </section>

    <section v-else class="divide-y divide-outline/30">
      <ReleaseListRow v-for="release in releases" :key="release.id" :release="release" />
    </section>

    <ReleaseFormDialog :open="formOpen" @save="create" @close="formOpen = false" />
  </div>
</template>
