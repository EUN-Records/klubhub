/** Browser-only demo mode (docs/DEMO.md): `isDemo` is true only in builds made with NUXT_DEMO=1. */
export function useDemo(): { isDemo: boolean, reset: () => void } {
  const demo = useNuxtApp().$demo as { reset: () => void } | undefined
  return {
    isDemo: !!demo,
    reset() {
      demo?.reset()
      window.location.reload()
    },
  }
}
