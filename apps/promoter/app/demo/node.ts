/**
 * The few Node APIs the dev mocks use (Buffer encodings and node:crypto),
 * on top of the @noble packages the app already ships.
 */
import { x25519 } from '@noble/curves/ed25519.js'
import { pbkdf2 } from '@noble/hashes/pbkdf2.js'
import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex } from '@noble/hashes/utils.js'
import { b64encode } from '~/utils/doorPin'
import { b64url, fromB64url, fromUtf8, utf8 } from '~/utils/sealed/bytes'

type Encoding = 'utf8' | 'hex' | 'base64' | 'base64url'

// @ts-expect-error `from` takes only what the mocks pass it, not everything Uint8Array.from does
export class Buffer extends Uint8Array {
  static override from(value: string | Uint8Array, encoding: 'utf8' | 'base64url' = 'utf8'): Buffer {
    return new Buffer(typeof value !== 'string' ? value : encoding === 'utf8' ? utf8(value) : fromB64url(value))
  }

  static alloc(size: number, fill = 0): Buffer {
    return new Buffer(size).fill(fill)
  }

  override toString(encoding: Encoding = 'utf8'): string {
    if (encoding === 'hex') return bytesToHex(this)
    if (encoding === 'base64') return b64encode(this)
    return encoding === 'base64url' ? b64url(this) : fromUtf8(this)
  }
}

export const randomBytes = (size: number): Buffer => crypto.getRandomValues(new Buffer(size))

/** Good enough for a demo PIN; not uniform for large ranges. */
export const randomInt = (min: number, max: number): number => min + crypto.getRandomValues(new Uint32Array(1))[0]! % (max - min)

export const pbkdf2Sync = (password: string, salt: Uint8Array, iterations: number, length: number, _digest: 'sha256'): Buffer =>
  Buffer.from(pbkdf2(sha256, password, salt, { c: iterations, dkLen: length }))

export function createHash(_algorithm: 'sha256') {
  const hash = sha256.create()
  const api = {
    update(data: Uint8Array) {
      hash.update(data)
      return api
    },
    digest: (encoding: Encoding) => Buffer.from(hash.digest()).toString(encoding),
  }
  return api
}

export function generateKeyPairSync(_type: 'x25519') {
  const { publicKey } = x25519.keygen()
  return { publicKey: { export: (_options: { format: 'jwk' }) => ({ x: b64url(publicKey) }) } }
}
