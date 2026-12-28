/** The link in a pairing QR code. The code sits in the fragment, so no server or log ever sees it. */
export const pairLink = (origin: string, code: string) => `${origin}/door#pair=${code}`

/** The pairing code in a URL fragment, or ''. */
export const pairCodeFrom = (hash: string) => /^#pair=([0-9A-Za-z-]{10,12})$/.exec(hash)?.[1] ?? ''

/** Why a phone cannot use the door at this address, or null. */
export function addressProblem(url: Pick<URL, 'protocol' | 'hostname'>): 'local' | 'insecure' | null {
  if (/^(localhost|.*\.localhost|127\..*|\[::1\])$/.test(url.hostname)) return 'local'
  return url.protocol === 'https:' ? null : 'insecure'
}

/** iPhone or iPad (an iPad reports itself as a Mac with a touch screen). */
export const isIos = (n: Pick<Navigator, 'userAgent' | 'maxTouchPoints'>) =>
  /iPhone|iPad|iPod/.test(n.userAgent) || (/Macintosh/.test(n.userAgent) && n.maxTouchPoints > 1)
