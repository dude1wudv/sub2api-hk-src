import { watch, type Ref } from 'vue'
import { buildModelMappingObject, isValidWildcardPattern, splitModelMappingObject } from '@/composables/useModelWhitelist'

type ModelRestrictionConflictWinner = 'whitelist' | 'mapping'

export function useModelRestrictionEdits(allowedModels: Ref<string[]>, modelMappings: Ref<{from:string;to:string}[]>, modelRestrictionMode: Ref<ModelRestrictionConflictWinner>) {
  // Track per-key last-edited side so combined-mode saves honor both workflows:
  //   - Adding/editing a mapping `S -> T` when `S` is already in whitelist lets the
  //     new mapping win instead of being silently discarded (Issue #1417).
  //   - Adding/syncing `S` into whitelist when a stale mapping `S -> T` exists lets
  //     the freshly whitelisted identity entry win (commit 5e163e2f5).
  // Kept non-destructive: typing/deleting a mapping never mutates allowedModels.
  const modelRestrictionKeyWinners = new Map<string, ModelRestrictionConflictWinner>()
  let prevAllowedModelKeys = new Set<string>()
  let prevModelMappingTargets = new Map<string, string>()
  let resettingModelRestriction = false

  const snapshotAllowedKeys = (models: string[]) =>
    new Set(models.map((m) => m.trim()).filter((m) => m.length > 0 && !m.includes('*')))

  const snapshotMappingTargets = (mappings: Array<{ from: string; to: string }>) => {
    const out = new Map<string, string>()
    for (const entry of mappings) {
      const from = entry.from.trim()
      const to = entry.to.trim()
      if (from && to && isValidWildcardPattern(from) && !to.includes('*')) {
        out.set(from, to)
      }
    }
    return out
  }

  watch(
    allowedModels,
    () => {
      const curr = snapshotAllowedKeys(allowedModels.value)
      if (!resettingModelRestriction) {
        for (const key of curr) {
          if (!prevAllowedModelKeys.has(key)) {
            modelRestrictionKeyWinners.set(key, 'whitelist')
          }
        }
      }
      prevAllowedModelKeys = curr
    },
    { deep: true, flush: 'sync' }
  )

  watch(
    modelMappings,
    () => {
      const curr = snapshotMappingTargets(modelMappings.value)
      if (!resettingModelRestriction) {
        for (const [from, to] of curr) {
          if (from !== to && prevModelMappingTargets.get(from) !== to) {
            modelRestrictionKeyWinners.set(from, 'mapping')
          }
        }
      }
      prevModelMappingTargets = curr
    },
    { deep: true, flush: 'sync' }
  )

  const loadModelRestrictionFromMapping = (rawMapping?: Record<string, unknown>) => {
    const parsed = splitModelMappingObject(rawMapping)
    resettingModelRestriction = true
    try {
      modelRestrictionKeyWinners.clear()
      allowedModels.value = parsed.allowedModels
      modelMappings.value = parsed.modelMappings
      prevAllowedModelKeys = snapshotAllowedKeys(parsed.allowedModels)
      prevModelMappingTargets = snapshotMappingTargets(parsed.modelMappings)
    } finally {
      resettingModelRestriction = false
    }
    modelRestrictionMode.value =
      parsed.modelMappings.length > 0 && parsed.allowedModels.length === 0
        ? 'mapping'
        : 'whitelist'
  }

  const buildModelRestrictionMapping = () => {
    const allowed = snapshotAllowedKeys(allowedModels.value)
    // The existing combined serializer already gives valid mappings precedence.
    const redirects = modelMappings.value.filter(({ from }) => {
      const key = from.trim()
      return !allowed.has(key) || (modelRestrictionKeyWinners.get(key) ?? modelRestrictionMode.value) === 'mapping'
    })
    return buildModelMappingObject('combined', allowedModels.value, redirects)
  }
  return { loadModelRestrictionFromMapping, buildModelRestrictionMapping }
}
