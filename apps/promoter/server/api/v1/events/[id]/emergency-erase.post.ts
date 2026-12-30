import { emergencyErase, mockAuthAt } from '../../-mockDb'

// Mirrors POST /api/v1/events/{id}/emergency-erase: as purge, but before the event ends too.
export default defineEventHandler(async event => emergencyErase(getRouterParam(event, 'id')!, await readBody(event), mockAuthAt(event)))
