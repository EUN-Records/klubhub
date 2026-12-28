import { describe, expect, it } from 'vitest'
import { addressProblem, isIos, pairCodeFrom, pairLink } from '../doorInstall'

describe('door install helpers', () => {
  it('puts the code in the fragment and reads it back', () => {
    const url = new URL(pairLink('https://promoter.example.com', 'ABCDE-12345'))
    expect(url.pathname + url.search).toBe('/door')
    expect(pairCodeFrom(url.hash)).toBe('ABCDE-12345')
    expect(pairCodeFrom('')).toBe('')
    expect(pairCodeFrom('#pair=<script>')).toBe('')
  })

  it('spots addresses a phone cannot use', () => {
    expect(addressProblem(new URL('https://promoter.example.com'))).toBeNull()
    expect(addressProblem(new URL('https://localhost:4400'))).toBe('local')
    expect(addressProblem(new URL('http://127.0.0.1:4400'))).toBe('local')
    expect(addressProblem(new URL('http://192.168.1.20:4400'))).toBe('insecure')
  })

  it('knows iPhones and iPads, not Macs or Android', () => {
    expect(isIos({ userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)', maxTouchPoints: 5 })).toBe(true)
    expect(isIos({ userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', maxTouchPoints: 5 })).toBe(true)
    expect(isIos({ userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', maxTouchPoints: 0 })).toBe(false)
    expect(isIos({ userAgent: 'Mozilla/5.0 (Linux; Android 15; Pixel 5)', maxTouchPoints: 5 })).toBe(false)
  })
})
