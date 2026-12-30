<script setup lang="ts">
// Creates a release, or edits the one passed in (REL-01).

import { computed, reactive, ref, useId, watch } from 'vue'
import { useModalA11y } from '~/composables/useModalA11y'
import { RELEASE_FORMAT_LABELS, type Release, type ReleaseInput } from '~/types/release'

const props = defineProps<{
  open: boolean
  release?: Release | null
  // A prop, not an emit, so the form can await the save and keep the text if it fails.
  onSave: (input: ReleaseInput) => Promise<boolean>
}>()
const emit = defineEmits<{ close: [] }>()

const titleId = useId()
const panel = ref<HTMLElement | null>(null)
const saving = ref(false)
const saveError = ref('')

const values = (r?: Release | null): Required<ReleaseInput> => ({
  title: r?.title ?? '',
  artists: r?.artists ?? '',
  label: r?.label ?? '',
  distributor: r?.distributor ?? '',
  release_date: r?.release_date.slice(0, 10) ?? '',
  format: r?.format ?? 'digital',
  notes: r?.notes ?? '',
})
const form = reactive(values())
let opened = ''

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, values(props.release))
  opened = JSON.stringify(form)
  saveError.value = ''
}, { immediate: true })

const valid = computed(() => Boolean(form.title.trim() && form.release_date))

function close(): void {
  if (saving.value) return
  if (JSON.stringify(form) !== opened && !window.confirm('Discard your unsaved changes to this release?')) return
  emit('close')
}
useModalA11y(() => props.open, panel, close)

async function save(): Promise<void> {
  if (!valid.value || saving.value) return
  saving.value = true
  saveError.value = ''
  const saved = await props.onSave({ ...form })
  saving.value = false
  if (saved) emit('close')
  else saveError.value = 'Could not save the release. Your text is still here; try again.'
}

const labelClass = 'font-terminal text-[9px] uppercase tracking-terminal text-tertiary'
const inputClass = 'w-full mt-1 px-2 py-1 bg-background border border-outline/60 font-terminal text-xs'
</script>

<template>
  <!-- In the page itself, the phone's bottom navigation would cover the buttons. -->
  <Teleport to="body">
    <div
      v-if="open"
      class="kh-modal fixed inset-0 z-[100] flex items-end sm:items-center justify-center bg-black/60"
      role="dialog"
      aria-modal="true"
      :aria-labelledby="titleId"
      data-testid="release-form"
      @click.self="close"
    >
      <form
        ref="panel"
        tabindex="-1"
        class="w-full sm:max-w-md max-h-[90vh] overflow-y-auto bg-surface-container border border-outline/60 p-4"
        @submit.prevent="save"
      >
        <h2 :id="titleId" class="font-terminal text-sm tracking-terminal uppercase mb-3">
          {{ release ? 'Edit release' : 'New release' }}
        </h2>
        <fieldset :disabled="saving">
          <label class="block mb-2">
            <span :class="labelClass">Title</span>
            <input v-model="form.title" type="text" required :class="inputClass" data-testid="release-title">
          </label>
          <label class="block mb-2">
            <span :class="labelClass">Artists (comma-separated)</span>
            <input v-model="form.artists" type="text" :class="inputClass" data-testid="release-artists">
          </label>
          <div class="grid grid-cols-2 gap-2 mb-2">
            <label>
              <span :class="labelClass">Label</span>
              <input v-model="form.label" type="text" :class="inputClass" data-testid="release-label">
            </label>
            <label>
              <span :class="labelClass">Distributor</span>
              <input v-model="form.distributor" type="text" :class="inputClass" data-testid="release-distributor">
            </label>
            <label>
              <span :class="labelClass">Release date</span>
              <input v-model="form.release_date" type="date" required :class="inputClass" data-testid="release-date">
            </label>
            <label>
              <span :class="labelClass">Format</span>
              <select v-model="form.format" :class="inputClass" data-testid="release-format">
                <option v-for="(name, format) in RELEASE_FORMAT_LABELS" :key="format" :value="format">{{ name }}</option>
              </select>
            </label>
          </div>
          <label class="block mb-3">
            <span :class="labelClass">Notes</span>
            <textarea v-model="form.notes" rows="3" :class="inputClass" data-testid="release-notes" />
          </label>
        </fieldset>
        <p v-if="saveError" role="alert" class="mb-3 text-[10px] uppercase tracking-terminal text-error">
          {{ saveError }}
        </p>
        <div class="flex gap-2 justify-end">
          <button type="button" class="btn-hud btn-hud-ghost" :disabled="saving" @click="close">Cancel</button>
          <button
            type="submit"
            class="btn-hud btn-hud-cta disabled:opacity-50"
            :disabled="saving || !valid"
            data-testid="release-save"
          >
            {{ saving ? 'Saving…' : release ? 'Save' : 'Create' }}
          </button>
        </div>
      </form>
    </div>
  </Teleport>
</template>
