<script setup lang="ts">
import { Undo2 } from 'lucide-vue-next'
import type { DoorToast } from '~/types/door'

/**
 * "Checked in", with UNDO, for 10 s after a door action. It floats over the
 * bottom edge, so it never moves the buttons under a finger that is about
 * to tap again. The page hides it as soon as a card opens, so UNDO is never
 * under the next guest's ADMIT. Older actions stay undoable from the RECENT
 * list.
 */
const props = defineProps<{ toast: DoorToast | null }>()
const emit = defineEmits<{ undo: [nonce: string], expire: [] }>()
const UNDO_MS = 10_000
let timer: ReturnType<typeof setTimeout> | undefined

watch(() => props.toast?.id, () => {
  clearTimeout(timer)
  if (props.toast) timer = setTimeout(() => emit('expire'), UNDO_MS)
})
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div v-if="toast" class="toast" :class="toast.tone === 'warn' ? 'accent-bar-archived' : 'accent-bar-ready'" data-testid="door-toast">
    <span class="txt">{{ toast.text }}</span>
    <button v-if="toast.nonce" type="button" class="btn-hud btn-hud-ghost undo" @click="emit('undo', toast.nonce)">
      <Undo2 style="width:22px;height:22px;" aria-hidden="true" /> UNDO
    </button>
  </div>
</template>

<style scoped>
.toast {
  position: fixed;
  left: 16px;
  right: 16px;
  bottom: calc(12px + env(safe-area-inset-bottom));
  z-index: 15;
  max-width: 688px;
  margin: 0 auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 72px;
  padding-left: 14px;
  background: var(--color-surface-container-highest);
}
.txt {
  font-size: 18px;
  font-weight: 600;
  color: var(--color-on-surface);
  overflow-wrap: anywhere;
  min-width: 0;
}
.undo {
  height: 72px;
  padding: 0 20px;
  font-size: 15px;
}
</style>
