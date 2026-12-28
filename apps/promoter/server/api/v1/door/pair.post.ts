import { pairDoorDevice } from '../-mockDb'
export default defineEventHandler(async (event) => {
  const d = pairDoorDevice(await readBody(event))
  setResponseStatus(event, 201)
  return d
})
