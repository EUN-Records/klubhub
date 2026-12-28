export interface Tap { at: number, x: number, y: number }

/** Two taps on one spot this close together are one press: gloved, wet or numb fingers bounce. */
const BOUNCE_MS = 150
/** After a new screen, the spot under the finger holds a button nobody has read yet. */
const NEW_SCREEN_MS = 500
const SPOT_PX = 48

/** True for a tap that repeats the last one by accident. `screenAt`: when the screen last changed. */
export function strayTap(last: Tap | null, tap: Tap, screenAt: number): boolean {
  if (!last || Math.hypot(tap.x - last.x, tap.y - last.y) > SPOT_PX) return false
  return screenAt >= last.at ? tap.at - screenAt < NEW_SCREEN_MS : tap.at - last.at < BOUNCE_MS
}
