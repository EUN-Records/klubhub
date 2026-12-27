<script setup lang="ts">
import { ref, watch } from 'vue'
import { useVenueStore } from '../../stores/venue'
import { onClickOutside } from '@vueuse/core'
import type { Venue } from '../../types/gig'

const props = defineProps<{
  modelValue: Venue | null
  placeholder?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [venue: Venue | null]
  'venue-selected': [venue: Venue]
}>()

const venueStore = useVenueStore()
const query = ref(props.modelValue?.name || '')
const results = ref<Venue[]>([])
const isOpen = ref(false)
const isLoading = ref(false)
const error = ref<string | null>(null)
const highlightedIndex = ref(-1)
const inputRef = ref<HTMLInputElement | null>(null)
let debounceTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => props.modelValue,
  (val) => { query.value = val?.name ?? '' }
)

/** A venue that exists only as typed text: it is saved by name, with no linked record. */
function typedVenue(name: string): Venue {
  return {
    id: '', name, city: '', country: '', capacity: null, website: null,
    tech_contact_name: '', tech_contact_email: '', tech_contact_phone: '',
    notes: '', created_at: '', updated_at: '', deleted_at: null,
  }
}

async function search() {
  if (query.value.length < 2) {
    results.value = []
    return
  }
  isLoading.value = true
  error.value = null
  try {
    results.value = await venueStore.fetchAutocomplete(query.value, 5)
    isOpen.value = results.value.length > 0
    highlightedIndex.value = -1
  } catch {
    results.value = []
    error.value = 'Could not load venues. Check your connection and try again.'
  } finally {
    isLoading.value = false
  }
}

function onInput() {
  // What is in the box is what gets saved, picked from the list or not.
  emit('update:modelValue', query.value.trim() ? typedVenue(query.value) : null)
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(search, 300)
}

function selectVenue(venue: Venue) {
  query.value = venue.name
  emit('update:modelValue', venue)
  emit('venue-selected', venue)
  isOpen.value = false
  results.value = []
}

function clear() {
  query.value = ''
  emit('update:modelValue', null)
  results.value = []
  isOpen.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (!isOpen.value) return
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    highlightedIndex.value = Math.min(highlightedIndex.value + 1, results.value.length - 1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    highlightedIndex.value = Math.max(highlightedIndex.value - 1, -1)
  } else if (e.key === 'Enter' && highlightedIndex.value >= 0) {
    e.preventDefault()
    selectVenue(results.value[highlightedIndex.value])
  } else if (e.key === 'Escape') {
    e.stopPropagation() // closes the list, not the form around it
    isOpen.value = false
  }
}

onClickOutside(inputRef, () => {
  isOpen.value = false
})
</script>

<template>
  <div style="position:relative;">
    <div style="display:flex;gap:8px;">
      <input
        ref="inputRef"
        v-model="query"
        type="text"
        class="hud-input"
        :placeholder="placeholder || 'Search venue...'"
        style="flex:1;min-width:0;"
        @input="onInput"
        @keydown="onKeydown"
        @focus="query.length >= 2 && search()"
      >
      <button
        v-if="query && !isLoading"
        type="button"
        class="btn-hud btn-hud-xs"
        @click="clear"
      >
        ✕
      </button>
    </div>

    <!-- Loading indicator -->
    <div v-if="isLoading" style="position:absolute;top:100%;left:0;right:0;padding:8px;">
      <span class="section-lbl" style="font-size:8px;color:var(--color-tertiary);">SEARCHING...</span>
    </div>

    <!-- Results dropdown -->
    <div
      v-if="isOpen && results.length > 0"
      class="glass"
      style="position:absolute;top:100%;left:0;right:0;z-index:50;max-height:200px;overflow-y:auto;margin-top:2px;"
    >
      <div
        v-for="(venue, idx) in results"
        :key="venue.id"
        style="padding:8px 12px;cursor:pointer;border-bottom:1px solid rgba(46,46,49,.2);"
        :style="{
          background: idx === highlightedIndex
            ? 'color-mix(in srgb, var(--color-primary) 8%, transparent)'
            : 'transparent',
        }"
        @click="selectVenue(venue)"
        @mouseenter="highlightedIndex = idx"
      >
        <div style="font-size:11px;font-weight:600;">{{ venue.name }}</div>
        <div class="section-lbl" style="margin-top:2px;">
          {{ [venue.city, venue.country].filter(Boolean).join(', ') }}
        </div>
      </div>
      <button
        type="button"
        style="display:block;width:100%;min-height:44px;padding:8px 12px;cursor:pointer;text-align:center;background:none;border:0;border-top:1px dashed color-mix(in srgb, var(--color-primary) 15%, transparent);"
        @click="isOpen = false"
      >
        <span class="section-lbl" style="font-size:9px;color:var(--color-primary);">USE “{{ query }}” AS TYPED</span>
      </button>
    </div>

    <!-- Error state -->
    <div
      v-if="isOpen && error"
      class="glass"
      style="position:absolute;top:100%;left:0;right:0;z-index:50;padding:12px;text-align:center;margin-top:2px;background:color-mix(in srgb, var(--color-error) 5%, var(--color-surface-container));border:1px solid color-mix(in srgb, var(--color-error) 15%, transparent);"
      role="alert"
    >
      <span style="font-family:var(--font-data);font-size:11px;color:var(--color-error);">{{ error }}</span>
      <button type="button" class="btn-hud btn-hud-ghost btn-hud-xs" style="margin-top:8px;" @click="search()">RETRY</button>
    </div>

    <!-- No results -->
    <div
      v-if="isOpen && !isLoading && !error && results.length === 0 && query.length >= 2"
      class="glass"
      style="position:absolute;top:100%;left:0;right:0;z-index:50;padding:12px;text-align:center;margin-top:2px;"
    >
      <div class="section-lbl" style="font-size:9px;color:var(--color-tertiary);">NO VENUES FOUND</div>
      <button
        type="button"
        style="margin-top:8px;min-height:44px;cursor:pointer;background:none;border:0;"
        @click="isOpen = false"
      >
        <span class="section-lbl" style="font-size:9px;color:var(--color-primary);">USE “{{ query }}” AS TYPED</span>
      </button>
    </div>
  </div>
</template>
