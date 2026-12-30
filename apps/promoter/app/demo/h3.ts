/**
 * Browser stand-ins for the h3 helpers the dev mocks (server/api/v1) use as
 * Nitro auto-imports. demo-vite-plugin.mjs imports them into each mock, so the
 * demo runs the same handlers as `nuxt dev`. Cookies are not kept: the mocks
 * fall back to one shared session, which is what a single visitor needs.
 */
import { Buffer } from './node'

export interface DemoEvent {
  body: unknown
  query: Record<string, string>
  params: Record<string, string>
  status: number
  headers: Record<string, string>
}
export type DemoHandler = (event: DemoEvent) => unknown

export const defineEventHandler = (handler: DemoHandler): DemoHandler => handler

export function createError(e: { statusCode: number, data?: unknown }): Error {
  return Object.assign(new Error(`HTTP ${e.statusCode}`), e)
}

export const readBody = async (event: DemoEvent): Promise<unknown> => event.body
export const getQuery = (event: DemoEvent) => event.query
export const getRouterParam = (event: DemoEvent, name: string): string | undefined => event.params[name]
export const setResponseStatus = (event: DemoEvent, status: number): void => { event.status = status }
export const setHeader = (event: DemoEvent, name: string, value: string): void => { event.headers[name.toLowerCase()] = value }
export const getCookie = (): undefined => undefined
export const setCookie = (): void => undefined

export function getHeader(event: DemoEvent, name: string): string | undefined {
  if (name.toLowerCase() !== 'content-type') return undefined
  return event.body instanceof FormData ? 'multipart/form-data' : 'application/json'
}

export async function readMultipartFormData(event: DemoEvent) {
  if (!(event.body instanceof FormData)) return undefined
  return Promise.all([...event.body.entries()].map(async ([name, value]) => typeof value === 'string'
    ? { name, data: Buffer.from(value) }
    : { name, filename: value.name, data: Buffer.from(new Uint8Array(await value.arrayBuffer())) }))
}
