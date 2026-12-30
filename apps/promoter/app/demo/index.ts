// Entry point for the browser-only demo build (NUXT_DEMO=1, docs/DEMO.md).
import { installDemoFetch } from '#kui/utils/demoFetch'
import { handle, loadDemo, resetDemo } from './backend'

export function startDemo(baseURL: string): { reset: () => void } {
  loadDemo()
  installDemoFetch({ handle }, { baseURL, latencyMs: 60 })

  // A plain download link would ask the web server for the file; the demo has none.
  document.addEventListener('click', (e) => {
    const link = (e.target as Element | null)?.closest?.('a[href^="/api/v1/"]')
    if (!link) return
    e.preventDefault()
    void download(link.getAttribute('href')!)
  }, true)

  return { reset: resetDemo }
}

async function download(href: string): Promise<void> {
  const res = await fetch(href)
  if (!res.ok) return
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = /filename="([^"]+)"/.exec(res.headers.get('content-disposition') ?? '')?.[1] ?? 'download'
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
