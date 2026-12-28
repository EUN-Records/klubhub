import { createDoorPairing } from '../-mockDb'
export default defineEventHandler(async (event) => {
  const p = createDoorPairing(await readBody(event))
  setResponseStatus(event, 201)
  return p
})
