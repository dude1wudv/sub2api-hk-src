import type { ApiKey, Group } from '@/types'

const platforms = new Set([
  'anthropic', 'openai', 'grok', 'kimi', 'zhipu', 'deepseek', 'minimax',
  'gemini', 'antigravity', 'composite',
])

export function isSmartRoutingGroup(group: Pick<Group, 'platform' | 'status'>): boolean {
  return group.status === 'active' && platforms.has(group.platform)
}

export type KeyRoute = Pick<ApiKey, 'routing_group_ids' | 'group_ids' | 'route_mode' | 'route_group_count'>

export function keyRoute(key: KeyRoute & { group_id?: number | null }) {
  const ordered = key.routing_group_ids?.length ? key.routing_group_ids : key.group_ids
  const ids = [...new Set(ordered?.length ? ordered : key.group_id ? [key.group_id] : [])]
  const count = key.route_group_count ?? ids.length
  const smart = key.route_mode ? key.route_mode === 'smart' : count > 1
  return { ids, count, smart }
}
