<script setup lang="ts">
const { reset } = useDemo()

function onReset() {
  reset()
  window.location.reload()
}
</script>

<template>
  <KhDemoBanner @reset="onReset" />
</template>
