<template>
  <div :class="flat ? '' : 'card overflow-hidden'">
    <div
      v-if="showIpGeoToolbar"
      class="flex min-h-11 items-center justify-end gap-2 border-b border-gray-100 bg-gray-50/60 px-4 py-2 dark:border-dark-700 dark:bg-dark-800/40"
    >
      <span v-if="pendingIpCount > 0" class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('usage.ipGeo.pending', { count: pendingIpCount }) }}
      </span>
      <button
        type="button"
        class="inline-flex min-h-9 items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium text-primary-700 transition-colors hover:bg-primary-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-300 dark:hover:bg-primary-950/30"
        :disabled="ipGeoBatchLoading || pendingIpCount === 0"
        @click="handleBatchFetchIpGeo"
      >
        {{ ipGeoBatchLoading ? t('usage.ipGeo.batchFetching') : t('usage.ipGeo.batchFetch') }}
      </button>
    </div>
    <div class="usage-records-table min-w-0 overflow-auto overscroll-x-contain">
      <DataTable
        :columns="columns"
        :data="data"
        :loading="loading"
        mobile-progressive-disclosure
        :mobile-secondary-columns="mobileSecondaryColumns"
        :server-side-sort="serverSideSort"
        :default-sort-key="defaultSortKey"
        :default-sort-order="defaultSortOrder"
        @sort="(key, order) => $emit('sort', key, order)"
      >
        <template #cell-user="{ row }">
          <div class="flex min-w-0 items-center gap-1 text-sm">
            <HelpTooltip
              v-if="row.session_account_switched"
              :id="`usage-session-switch-${row.id}`"
              :content="accountSwitchWarning(row)"
              class="!ml-0 shrink-0"
            >
              <template #trigger>
                <button
                  type="button"
                  data-testid="session-switch-warning"
                  class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-warn-100 text-warn-700 ring-1 ring-inset ring-warn-200 transition-colors hover:bg-warn-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-warn-500 dark:bg-warn-900/40 dark:text-warn-200 dark:ring-warn-700/60"
                  :aria-label="accountSwitchWarning(row)"
                  :title="accountSwitchWarning(row)"
                  :aria-describedby="`usage-session-switch-${row.id}`"
                >
                  <Icon name="exclamationTriangle" size="xs" />
                </button>
              </template>
            </HelpTooltip>
            <button
              v-if="row.user?.email"
              class="min-w-0 text-left [overflow-wrap:anywhere] font-medium text-primary-600 underline decoration-dashed underline-offset-2 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              @click="$emit('userClick', row.user_id, row.user?.email)"
              :title="t('admin.usage.clickToViewBalance')"
            >
              {{ row.user.email }}
            </button>
            <span v-else class="font-medium text-gray-900 dark:text-white">-</span>
            <span v-if="row.user?.deleted_at" class="ml-1 inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30">
              {{ t('admin.usage.userDeletedBadge') }}
            </span>
            <span class="ml-1 shrink-0 text-gray-500 dark:text-gray-400">#{{ row.user_id }}</span>
          </div>
        </template>

        <template #cell-username="{ row }">
          <span v-if="row.user?.username?.trim()" class="text-sm text-gray-900 dark:text-white">{{ row.user.username.trim() }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-api_key="{ row }">
          <span class="block whitespace-normal text-sm font-medium text-[var(--atelier-ink)] [overflow-wrap:anywhere] md:max-w-48">{{ row.api_key?.name || '-' }}</span>
        </template>

        <template #cell-account="{ row }">
          <span class="text-sm text-gray-900 dark:text-white">{{ row.account?.name || '-' }}</span>
        </template>

        <template #cell-model="{ row }">
          <div class="space-y-0.5 text-xs">
            <div v-if="row.model_mapping_chain && row.model_mapping_chain.includes('→')" class="space-y-0.5">
              <div v-for="(step, i) in row.model_mapping_chain.split('→')" :key="i"
                   class="break-all"
                   :class="i === 0 ? 'font-medium text-gray-900 dark:text-white' : 'text-gray-500 dark:text-gray-400'"
                   :style="i > 0 ? `padding-left: ${i * 0.75}rem` : ''">
                <span v-if="i > 0" class="mr-0.5">↳</span>{{ step }}
              </div>
            </div>
            <div v-else-if="row.upstream_model && row.upstream_model !== row.model" class="space-y-0.5">
              <div class="break-all font-medium text-gray-900 dark:text-white">
                {{ row.model }}
              </div>
              <div class="break-all text-gray-500 dark:text-gray-400">
                <span class="mr-0.5">↳</span>{{ row.upstream_model }}
              </div>
            </div>
            <div v-else-if="row.response_model && row.response_model !== row.model" class="space-y-0.5">
              <div class="break-all font-medium text-gray-900 dark:text-white">{{ row.model }}</div>
              <div class="break-all text-gray-500 dark:text-gray-400" :title="t('usage.responseModel')">
                <span class="mr-0.5">↳</span>{{ row.response_model }}
              </div>
            </div>
            <span v-else class="block max-w-64 truncate font-mono font-medium text-gray-900 dark:text-white" :title="row.model">{{ row.model }}</span>
            <div
              v-if="row.upstream_model_mismatch === true && row.upstream_response_model"
              class="break-all pl-3 text-[11px]"
              :class="isLikelyModelVariant(row) ? 'text-amber-600 dark:text-amber-400' : 'text-orange-600 dark:text-orange-400'"
              :title="modelAuditTitle(row)"
            >
              <span class="mr-1">↳ {{ t('usage.upstreamResponseModel') }}:</span>{{ row.upstream_response_model }}
              <span
                class="ml-1 inline-flex rounded px-1 py-px text-[10px] font-medium ring-1 ring-inset"
                :class="isLikelyModelVariant(row)
                  ? 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30'
                  : 'bg-orange-50 text-orange-700 ring-orange-200 dark:bg-orange-500/10 dark:text-orange-300 dark:ring-orange-500/30'"
              >
                {{ isLikelyModelVariant(row) ? t('usage.modelVariant') : t('usage.modelMismatch') }}
              </span>
            </div>
            <HelpTooltip
              v-if="row.service_tier_downgraded === true"
              :id="`usage-service-tier-${row.id}`"
              :label="t('admin.usage.serviceTierDowngraded')"
              trigger="click"
              width-class="w-80"
              class="!ml-0"
            >
              <template #trigger="{ triggerAttrs }">
                <button
                  v-bind="triggerAttrs"
                  type="button"
                  data-testid="service-tier-downgrade-badge"
                  class="inline-flex min-h-6 items-center gap-1 rounded bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 ring-1 ring-inset ring-amber-200 hover:bg-amber-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-500 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30 dark:hover:bg-amber-500/20"
                  :aria-label="serviceTierAuditTitle(row)"
                  :title="serviceTierAuditTitle(row)"
                >
                  <Icon name="exclamationTriangle" size="xs" />
                  {{ t('admin.usage.serviceTierDowngraded') }}
                </button>
              </template>
              <dl class="space-y-1">
                <div class="flex justify-between gap-4">
                  <dt>{{ t('admin.usage.requestedServiceTier') }}</dt>
                  <dd class="font-semibold">{{ serviceTierAuditLabel(row.requested_service_tier) }}</dd>
                </div>
                <div class="flex justify-between gap-4">
                  <dt>{{ t('admin.usage.upstreamServiceTier') }}</dt>
                  <dd class="font-semibold">{{ serviceTierAuditLabel(row.upstream_service_tier) }}</dd>
                </div>
                <div class="flex justify-between gap-4">
                  <dt>{{ t('admin.usage.billedServiceTier') }}</dt>
                  <dd class="font-semibold">{{ serviceTierAuditLabel(row.service_tier) }}</dd>
                </div>
              </dl>
            </HelpTooltip>
          </div>
        </template>

        <template #cell-reasoning_effort="{ row }">
          <div v-if="hasReasoningEffortMapping(row)" data-testid="reasoning-effort-cell" class="space-y-0.5 text-xs">
            <div class="font-medium text-gray-900 dark:text-white">
              {{ formatReasoningEffort(row.reasoning_effort) }}
            </div>
            <div class="text-gray-500 dark:text-gray-400">
              <span class="mr-0.5">↳</span>{{ formatReasoningEffort(row.upstream_reasoning_effort) }}
            </div>
          </div>
          <span v-else data-testid="reasoning-effort-cell" class="text-sm text-gray-900 dark:text-white">
            {{ formatReasoningEffort(row.reasoning_effort) }}
          </span>
        </template>

        <template #cell-reasoning_effort_source="{ row }">
          <span class="text-xs text-gray-600 dark:text-gray-300">
            {{ formatReasoningEffortSource(row.reasoning_effort_source) }}
          </span>
        </template>

        <template #cell-endpoint="{ row }">
          <div class="max-w-[320px] space-y-1 text-xs">
            <div class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.inbound') }}:</span>
              <span class="ml-1">{{ row.inbound_endpoint?.trim() || '-' }}</span>
            </div>
            <div v-if="showUpstreamEndpoint" class="break-all text-gray-700 dark:text-gray-300">
              <span class="font-medium text-gray-500 dark:text-gray-400">{{ t('usage.upstream') }}:</span>
              <span class="ml-1">{{ row.upstream_endpoint?.trim() || '-' }}</span>
            </div>
          </div>
        </template>

        <template #cell-group="{ row }">
          <span v-if="row.group" class="inline-flex max-w-full items-center whitespace-normal [overflow-wrap:anywhere] rounded-full bg-link-50 px-2 py-0.5 text-xs font-medium text-link-800 ring-1 ring-inset ring-link-200 dark:bg-link-950/30 dark:text-link-200 dark:ring-link-900">
            {{ row.group.name }}
          </span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-stream="{ row }">
          <div class="flex flex-wrap items-center gap-1">
            <span data-testid="request-type-badge" class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getRequestTypeBadgeClass(row)">
              {{ getRequestTypeLabel(row) }}
            </span>
            <span
              v-if="row.native_compaction_v2"
              data-testid="native-compaction-badge"
              class="inline-flex items-center rounded bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-800 dark:bg-teal-900 dark:text-teal-200"
            >
              {{ t('usage.nativeCompactionV2') }}
            </span>
          </div>
        </template>

        <template #cell-billing_mode="{ row }">
          <span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="getBillingModeBadgeClass(getDisplayBillingMode(row))">
            {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
          </span>
        </template>

        <template #cell-tokens="{ row }">
          <div v-if="row.output_tokens === 0 && row.zero_output_reason" class="mb-1 text-xs">
            {{ t('admin.accounts.cacheStats.zero') }}（{{ t(`admin.accounts.cacheStats.reasons.${row.zero_output_reason}`) }}）
          </div>
          <!-- 图片生成请求（仅按次计费时显示图片格式） -->
          <div v-if="isImageUsage(row)" class="flex min-w-0 flex-wrap items-center gap-1.5">
            <svg class="h-4 w-4 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
            </svg>
            <span class="font-mono font-medium tabular-nums text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
            <span class="text-gray-400">({{ formatImageBillingSize(row, t) }})</span>
          </div>
          <!-- Token 请求 -->
          <div v-else class="token-summary flex min-w-0 flex-wrap items-center gap-1.5">
            <div class="token-values min-w-0 space-y-1 text-sm">
              <div class="flex min-w-0 flex-wrap items-center gap-2">
                <div class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <Icon name="arrowDown" size="sm" class="h-3.5 w-3.5 text-[var(--atelier-info)]" />
                  <span class="font-mono font-medium tabular-nums text-gray-900 dark:text-white">{{ row.input_tokens?.toLocaleString() || 0 }}</span>
                </div>
                <div class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <Icon name="arrowUp" size="sm" class="h-3.5 w-3.5 text-[var(--atelier-ok)]" />
                  <span class="font-mono font-medium tabular-nums text-gray-900 dark:text-white">{{ row.output_tokens?.toLocaleString() || 0 }}</span>
                  <span v-for="estimate in usageEstimates(row)" :key="estimate.id" :data-testid="estimate.id" :title="t(estimate.hint)" class="inline-flex items-center rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-800 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/20 dark:text-amber-300 dark:ring-amber-500/30"><Icon name="exclamationTriangle" size="xs" class="mr-1" aria-hidden="true" />{{ t(estimate.label) }}</span>
                </div>
              </div>
              <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="flex min-w-0 flex-wrap items-center gap-2">
                <div v-if="row.cache_read_tokens > 0" class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-sky-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" /></svg>
                  <span class="font-medium text-sky-600 dark:text-sky-400">{{ formatCacheTokens(row.cache_read_tokens) }}</span>
                </div>
                <div v-if="row.cache_creation_tokens > 0" class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" /></svg>
                  <span class="font-medium text-amber-600 dark:text-amber-400">{{ formatCacheTokens(row.cache_creation_tokens) }}</span>
                  <span v-if="row.cache_creation_1h_tokens > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">1h</span>
                  <span v-if="(row.cache_creation_12h_tokens ?? 0) > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">12h</span>
                  <span v-if="row.cache_ttl_overridden" :title="t('usage.cacheTtlOverriddenHint')" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30 cursor-help">R</span>
                </div>
              </div>
              <div v-if="hasImageInputTokens(row)" class="flex min-w-0 flex-wrap items-center gap-2">
                <div class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-fuchsia-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
                  <span class="font-medium text-fuchsia-600 dark:text-fuchsia-400">{{ row.image_input_tokens.toLocaleString() }}</span>
                </div>
              </div>
              <div v-if="hasImageOutputTokens(row)" class="flex min-w-0 flex-wrap items-center gap-2">
                <div class="inline-flex min-w-0 flex-wrap items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-pink-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
                  <span class="font-medium text-pink-600 dark:text-pink-400">{{ row.image_output_tokens.toLocaleString() }}</span>
                </div>
              </div>
              <div class="token-rates flex flex-wrap gap-1.5 text-[10px] font-semibold leading-tight tabular-nums">
                <span
                  v-if="!row.input_tokens_estimated && !row.cache_read_tokens_estimated"
                  class="inline-flex items-center rounded bg-sky-50 px-1.5 py-0.5 text-sky-700 ring-1 ring-inset ring-sky-200 dark:bg-sky-500/15 dark:text-sky-300 dark:ring-sky-500/30"
                  :title="t('usage.cacheReadRateFormula')"
                >
                  {{ t('usage.cacheReadRateShort') }} {{ formatCacheReadRate(row) }}
                </span>
                <span
                  v-if="!showLatency && usageDisplayStageRate(row) != null"
                  class="inline-flex items-center rounded bg-violet-50 px-1.5 py-0.5 text-violet-700 ring-1 ring-inset ring-violet-200 dark:bg-violet-500/15 dark:text-violet-300 dark:ring-violet-500/30"
                  :title="t('usage.outputTpsFormula')"
                >
                  {{ t('usage.outputTpsShort') }} {{ formatUsageRate(usageOutputStageRate(row)) }}
                </span>
              </div>
            </div>
            <!-- Token Detail Tooltip -->
            <HelpTooltip trigger="both" width-class="w-96" :label="t('usage.tokenDetails')" class="!ml-0 shrink-0">
              <template #trigger="{ triggerAttrs }">
                <button
                  v-bind="triggerAttrs"
                  type="button"
                  data-testid="usage-token-details-trigger"
                  :aria-label="t('usage.tokenDetails')"
                  class="inline-flex min-h-6 min-w-6 items-center justify-center rounded-full text-gray-400 transition-colors hover:bg-blue-100 hover:text-blue-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 max-md:min-h-11 max-md:min-w-11 dark:hover:bg-blue-900/50"
                ><Icon name="infoCircle" size="xs" /></button>
              </template>
              <template #default="{ open }">
                <div v-if="open" class="usage-detail-popover space-y-1.5">
                  <div>
                    <div class="text-xs font-semibold text-gray-700 dark:text-gray-300 mb-1">{{ t('usage.tokenDetails') }}</div>
                    <p v-for="estimate in usageEstimates(row)" :key="estimate.id" class="mb-2 text-xs leading-relaxed text-amber-700 dark:text-amber-300"><strong>{{ t(estimate.label) }}</strong> {{ t(estimate.hint) }}</p>
                    <p v-if="usageEstimationReasonKey(row)" class="mb-2 text-xs">{{ t('usage.estimationReason') }}：{{ t(usageEstimationReasonKey(row)!) }}</p>
                    <div v-if="row && row.input_tokens > 0 && !hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">{{ row.input_tokens.toLocaleString() }}</span>
                    </div>
                    <div v-if="row && hasImageInputTokens(row) && textInputTokens(row) > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">{{ textInputTokens(row).toLocaleString() }}</span>
                    </div>
                    <div v-if="row && hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageInputTokens') }}</span>
                      <span class="font-medium text-fuchsia-600">{{ row.image_input_tokens.toLocaleString() }}</span>
                    </div>
                    <div v-if="row && row.output_tokens > 0 && !hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">{{ row.output_tokens.toLocaleString() }}</span>
                    </div>
                    <div v-if="row && hasImageOutputTokens(row) && textOutputTokens(row) > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">{{ textOutputTokens(row).toLocaleString() }}</span>
                    </div>
                    <div v-if="row && hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageOutputTokens') }}</span>
                      <span class="font-medium text-pink-600">{{ row.image_output_tokens.toLocaleString() }}</span>
                    </div>
                    <div v-if="row && row.cache_creation_tokens > 0">
                      <!-- 有 5m/1h 明细时，展开显示 -->
                      <template v-if="row.cache_creation_5m_tokens > 0 || row.cache_creation_1h_tokens > 0 || (row.cache_creation_30m_tokens ?? 0) > 0 || (row.cache_creation_12h_tokens ?? 0) > 0">
                        <div v-if="row.cache_creation_5m_tokens > 0" class="flex items-center justify-between gap-4">
                          <span class="text-gray-500 dark:text-gray-400 flex items-center gap-1.5">
                            {{ t('admin.usage.cacheCreation5mTokens') }}
                            <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">5m</span>
                          </span>
                          <span class="font-medium text-gray-900 dark:text-white">{{ row.cache_creation_5m_tokens.toLocaleString() }}</span>
                        </div>
                        <div v-if="row.cache_creation_1h_tokens > 0" class="flex items-center justify-between gap-4">
                          <span class="text-gray-500 dark:text-gray-400 flex items-center gap-1.5">
                            {{ t('admin.usage.cacheCreation1hTokens') }}
                            <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-500/20 text-orange-400 ring-1 ring-inset ring-orange-500/30">1h</span>
                          </span>
                          <span class="font-medium text-gray-900 dark:text-white">{{ row.cache_creation_1h_tokens.toLocaleString() }}</span>
                        </div>
                        <template v-for="bucket in [{ ttl: '30m', tokens: row.cache_creation_30m_tokens ?? 0 }, { ttl: '12h', tokens: row.cache_creation_12h_tokens ?? 0 }]" :key="bucket.ttl">
                          <div v-if="bucket.tokens > 0" class="flex items-center justify-between gap-4">
                            <span class="text-gray-500 dark:text-gray-400 flex items-center gap-1.5">
                              {{ t('admin.usage.cacheCreationTokens') }}
                              <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">{{ bucket.ttl }}</span>
                            </span>
                            <span class="font-medium text-gray-900 dark:text-white">{{ bucket.tokens.toLocaleString() }}</span>
                          </div>
                        </template>
              </template>
              <!-- 无明细时，只显示聚合值 -->
              <div v-else class="flex items-center justify-between gap-4">
                <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.cacheCreationTokens') }}</span>
                <span class="font-medium text-gray-900 dark:text-white">{{ row.cache_creation_tokens.toLocaleString() }}</span>
              </div>
            </div>
            <div v-if="row && row.cache_ttl_overridden" class="flex items-center justify-between gap-4">
              <span class="text-gray-500 dark:text-gray-400 flex items-center gap-1.5">
                {{ t('usage.cacheTtlOverriddenLabel') }}
                <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-500/20 text-rose-400 ring-1 ring-inset ring-rose-500/30">R-{{ row.cache_creation_1h_tokens > 0 ? '1H' : '5m' }}</span>
              </span>
              <span class="font-medium text-rose-400">{{ row.cache_creation_1h_tokens > 0 ? t('usage.cacheTtlOverridden1h') : t('usage.cacheTtlOverridden5m') }}</span>
            </div>
            <div v-if="row && row.cache_read_tokens > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.cacheReadTokens') }}</span>
              <span class="font-medium text-gray-900 dark:text-white">{{ row.cache_read_tokens.toLocaleString() }}</span>
            </div>
            <template v-if="row && !isImageUsage(row)">
              <div class="mt-2 border-t border-gray-200 dark:border-gray-700 pt-1.5">
                <div class="flex items-center justify-between gap-4">
                  <span class="text-gray-500 dark:text-gray-400">{{ t('usage.cacheReadRate') }}</span>
                  <span class="font-semibold text-sky-600">{{ formatCacheReadRate(row) }}</span>
                </div>
                <div class="mt-0.5 text-[10px] leading-snug text-gray-500">{{ t('usage.cacheReadRateFormula') }}</div>
              </div>
              <div v-if="usageOutputStageRate(row) != null">
                <div class="flex items-center justify-between gap-4">
                  <span class="text-gray-500 dark:text-gray-400">{{ t('usage.outputPhaseTps') }}</span>
                  <span class="font-semibold text-violet-600">{{ formatUsageRate(usageOutputStageRate(row)) }}</span>
                </div>
                <div class="mt-0.5 text-[10px] leading-snug text-gray-500">{{ t('usage.outputTpsFormula') }}</div>
              </div>
            </template>
          </div>
          <div class="flex items-center justify-between gap-6 border-t border-gray-200 dark:border-gray-700 pt-1.5">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.totalTokens') }}</span>
            <span class="font-semibold text-blue-400">{{ ((row?.input_tokens || 0) + (row?.output_tokens || 0) + (row?.cache_creation_tokens || 0) + (row?.cache_read_tokens || 0)).toLocaleString() }}</span>
          </div>
        </div>
              </template>
            </HelpTooltip>
          </div>
        </template>

        <template #cell-cost="{ row }">
          <div class="text-sm">
            <div class="flex min-w-0 flex-wrap items-center justify-end gap-1.5">
              <span class="font-mono font-semibold tabular-nums text-[var(--atelier-accent-text)]">${{ row.actual_cost?.toFixed(6) || '0.000000' }}</span>
              <span
                v-if="row.long_context_billing_applied"
                data-testid="long-context-billing-marker"
                :title="t('admin.usage.longContextPricingTooltip')"
                class="inline-flex items-center rounded px-1 py-px text-[10px] font-semibold leading-tight bg-amber-100 text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/20 dark:text-amber-300 dark:ring-amber-500/30"
              >{{ t('admin.usage.longContext') }}</span>
              <!-- Cost Detail Tooltip -->
            <HelpTooltip trigger="both" width-class="w-96" :label="t('usage.costDetails')" class="!ml-0 shrink-0">
              <template #trigger="{ triggerAttrs }">
                <button
                  v-bind="triggerAttrs"
                  type="button"
                  data-testid="usage-cost-details-trigger"
                  :aria-label="t('usage.costDetails')"
                  class="inline-flex min-h-6 min-w-6 items-center justify-center rounded-full text-gray-400 transition-colors hover:bg-blue-100 hover:text-blue-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 max-md:min-h-11 max-md:min-w-11 dark:hover:bg-blue-900/50"
                ><Icon name="infoCircle" size="xs" /></button>
              </template>
              <template #default="{ open }">
                <div v-if="open" class="usage-detail-popover space-y-1.5">
                  <!-- Cost Breakdown -->
                  <div class="mb-2 border-b border-gray-200 dark:border-gray-700 pb-1.5">
                    <div class="text-xs font-semibold text-gray-700 dark:text-gray-300 mb-1">{{ t('usage.costDetails') }}</div>
                    <p v-for="estimate in usageEstimates(row)" :key="estimate.id" class="mb-2 text-xs leading-relaxed text-amber-700 dark:text-amber-300"><strong>{{ t(estimate.label) }}</strong> {{ t(estimate.hint) }}</p>
                    <p v-if="usageEstimationReasonKey(row)" class="mb-2 text-xs">{{ t('usage.estimationReason') }}：{{ t(usageEstimationReasonKey(row)!) }}</p>
                    <ChatAuxiliaryUsageDetails :usage="row.chat_auxiliary_usage" />
                    <div v-if="row && row.input_cost > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.inputCost') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">${{ row.input_cost.toFixed(8) }}</span>
                    </div>
                    <div v-if="row && hasImageInputCost(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageInputCost') }}</span>
                      <span class="font-medium text-fuchsia-600">${{ row.image_input_cost.toFixed(8) }}</span>
                    </div>
                    <div v-if="row && row.output_cost > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.outputCost') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">${{ row.output_cost.toFixed(8) }}</span>
                    </div>
                    <div v-if="row && hasImageOutputCost(row)" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageOutputCost') }}</span>
                      <span class="font-medium text-pink-600">${{ row.image_output_cost.toFixed(8) }}</span>
                    </div>
                    <!-- Token billing: show unit prices per 1M tokens -->
                    <template v-if="row && !isImageUsage(row) && (!row.billing_mode || row.billing_mode === BILLING_MODE_TOKEN)">
                      <div v-if="row && textInputTokens(row) > 0" class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.inputTokenPrice') }}</span>
                        <span class="font-medium text-sky-600">{{ formatTokenPricePerMillion(row.input_cost, textInputTokens(row)) }} {{ t('usage.perMillionTokens') }}</span>
                      </div>
                      <div v-if="row && hasImageInputTokens(row)" class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageInputTokenPrice') }}</span>
                        <span class="font-medium text-fuchsia-600">{{ formatTokenPricePerMillion(row.image_input_cost ?? 0, row.image_input_tokens) }} {{ t('usage.perMillionTokens') }}</span>
                      </div>
                      <div v-if="row && row.output_cost > 0 && textOutputTokens(row) > 0" class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.outputTokenPrice') }}</span>
                        <span class="font-medium text-violet-600">{{ formatTokenPricePerMillion(row.output_cost, textOutputTokens(row)) }} {{ t('usage.perMillionTokens') }}</span>
                      </div>
                      <div v-if="row && hasImageOutputTokens(row)" class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageOutputTokenPrice') }}</span>
                        <span class="font-medium text-pink-600">{{ formatTokenPricePerMillion(row.image_output_cost ?? 0, row.image_output_tokens) }} {{ t('usage.perMillionTokens') }}</span>
                      </div>
                    </template>
                    <template v-else-if="row && isImageUsage(row)">
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageCount') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageBillingSize') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ formatImageBillingSize(row, t) }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageSizeSource') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ formatImageSizeSource(row, t) }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageInputSize') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ formatImageInputSize(row, t) }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageOutputSize') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ formatImageOutputSize(row, t) }}</span>
                      </div>
                      <div v-if="formatImageSizeBreakdown(row)" class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageSizeBreakdown') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">{{ formatImageSizeBreakdown(row) }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageUnitPrice') }}</span>
                        <span class="font-medium text-sky-600">${{ imageUnitPrice(row).toFixed(8) }}</span>
                      </div>
                      <div class="flex items-center justify-between gap-4">
                        <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageTotalPrice') }}</span>
                        <span class="font-medium text-gray-900 dark:text-white">${{ row.total_cost?.toFixed(8) || '0.00000000' }}</span>
                      </div>
                    </template>
                    <div v-else class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.unitPrice') }}</span>
                      <span class="font-medium text-sky-600">${{ row?.total_cost?.toFixed(8) || '0.00000000' }}</span>
                    </div>
                    <div v-if="row && row.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.cacheCreationCost') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">${{ row.cache_creation_cost.toFixed(8) }}</span>
                    </div>
                    <div v-if="row && row.cache_read_cost > 0" class="flex items-center justify-between gap-4">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.cacheReadCost') }}</span>
                      <span class="font-medium text-gray-900 dark:text-white">${{ row.cache_read_cost.toFixed(8) }}</span>
                    </div>
                  </div>
                  <!-- Rate and Summary -->
                  <div class="flex items-center justify-between gap-6">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('usage.serviceTier') }}</span>
                    <span class="font-semibold text-cyan-600">{{ getUsageServiceTierLabel(row?.service_tier, t) }}</span>
                  </div>
                  <div class="flex items-center justify-between gap-6">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('usage.rate') }}</span>
                    <span class="font-semibold text-blue-400">{{ formatMultiplier(row?.rate_multiplier ?? 1) }}x</span>
                  </div>
                  <div class="flex items-center justify-between gap-6">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('usage.original') }}</span>
                    <span class="font-medium text-gray-900 dark:text-white">${{ row?.total_cost?.toFixed(8) || '0.00000000' }}</span>
                  </div>
                  <div class="flex items-center justify-between gap-6">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('usage.userBilled') }}</span>
                    <span class="font-semibold text-green-400">${{ row?.actual_cost?.toFixed(8) || '0.00000000' }}</span>
                  </div>
                  <!-- Account billing (separated from user billing) -->
                  <template v-if="showAccountBilling">
                    <div class="flex items-center justify-between gap-6 border-t border-gray-200 dark:border-gray-700 pt-1.5">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.accountMultiplier') }}</span>
                      <span class="font-semibold text-blue-400">{{ formatMultiplier(row?.account_rate_multiplier ?? 1) }}x</span>
                    </div>
                    <div class="flex items-center justify-between gap-6">
                      <span class="text-gray-500 dark:text-gray-400">{{ t('usage.accountBilled') }}</span>
                      <span class="font-semibold text-green-400">
                        ${{ accountBilled({
                          total_cost: row?.total_cost,
                          account_stats_cost: row?.account_stats_cost,
                          account_rate_multiplier: row?.account_rate_multiplier,
                        }).toFixed(8) }}
                      </span>
                    </div>
                  </template>
                </div>
              </template>
            </HelpTooltip>
            </div>
            <div v-if="showAccountBilling && row.account_rate_multiplier != null" class="mt-0.5 text-[11px] text-orange-500 dark:text-orange-400">
              A ${{ accountBilled(row).toFixed(6) }}
            </div>
          </div>
        </template>

        <!-- 色条上端按上游首包分档，旧记录沿用原首字。下端按总耗时分档。 -->
        <template #cell-latency="{ row }">
          <UsageTimingTooltip v-slot="{ firstLabel, firstMs, averageRate, stageRate }" :row="row">
            <span class="flex items-stretch justify-end gap-2">
              <span
                class="w-1 shrink-0 rounded-full"
                :class="firstMs != null
                  ? ['bg-gradient-to-b from-40% to-60%', LATENCY_BAR_FROM_CLASSES[firstTokenSeverity(firstMs)], LATENCY_BAR_TO_CLASSES[durationSeverity(row.duration_ms ?? 0)]]
                  : LATENCY_BAR_CLASSES[durationSeverity(row.duration_ms ?? 0)]"
                aria-hidden="true"
              ></span>
              <span class="usage-latency-grid grid min-w-0 grid-cols-[max-content_max-content] items-baseline gap-x-2 gap-y-0.5 text-xs">
                <template v-if="firstMs != null">
                  <span class="text-gray-500 underline decoration-dotted underline-offset-4 dark:text-gray-400">{{ firstLabel }}</span>
                  <span class="font-medium tabular-nums" :class="LATENCY_TEXT_CLASSES[firstTokenSeverity(firstMs)]">{{ formatDuration(firstMs) }}</span>
                </template>
                <span class="text-gray-500 dark:text-gray-400" :class="{ 'underline decoration-dotted underline-offset-4': firstMs == null }">{{ t('usage.latencyDuration') }}</span>
                <span class="font-medium tabular-nums" :class="LATENCY_TEXT_CLASSES[durationSeverity(row.duration_ms ?? 0)]">{{ formatDuration(row.duration_ms) }}</span>
                <template v-if="averageRate != null">
                  <span class="text-gray-400 dark:text-gray-500">{{ t('usage.outputTps') }}</span>
                  <span data-testid="output-tps" class="font-medium tabular-nums text-gray-700 dark:text-gray-300">{{ formatUsageRate(averageRate) }}</span>
                </template>
                <template v-if="stageRate != null">
                  <span class="text-gray-500 dark:text-gray-400" :title="t('usage.outputTpsFormula')">{{ t('usage.outputTpsShort') }}</span>
                  <span data-testid="stage-tps" class="font-medium tabular-nums text-gray-700 dark:text-gray-300">{{ formatUsageRate(stageRate) }}</span>
                </template>
              </span>
            </span>
          </UsageTimingTooltip>
        </template>

        <template #cell-created_at="{ value }">
          <span class="whitespace-normal text-sm tabular-nums text-gray-500 dark:text-dark-300">{{ formatDateTime(value) }}</span>
        </template>

        <template #cell-request_id="{ row }">
          <div v-if="row.request_id || sessionVisuals.has(row.id)" class="flex max-w-[200px] items-center gap-1.5">
            <span
              v-if="sessionVisuals.has(row.id)"
              data-testid="session-marker"
              class="inline-flex h-6 min-w-6 shrink-0 items-center justify-center rounded-md px-1.5 font-mono text-[11px] font-semibold tabular-nums"
              :class="sessionVisuals.get(row.id)!.className"
              :aria-label="t('admin.usage.sessionMarkerAriaLabel', { number: sessionVisuals.get(row.id)!.number })"
            >{{ sessionVisuals.get(row.id)!.number }}</span>
            <span class="truncate font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.request_id">
              {{ row.request_id }}
            </span>
            <button
              v-if="row.request_id"
              type="button"
              class="inline-flex min-h-9 min-w-9 shrink-0 items-center justify-center rounded-lg text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:bg-dark-700 dark:hover:text-dark-200"
              :class="copiedRequestId === row.request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyRequestId(row.request_id)"
            >
              <Icon :name="copiedRequestId === row.request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-upstream_request_id="{ row }">
          <div v-if="row.upstream_request_id" class="flex max-w-[160px] items-center gap-1.5">
            <span class="truncate font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.upstream_request_id">
              {{ row.upstream_request_id }}
            </span>
            <button
              type="button"
              class="shrink-0 rounded p-0.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
              :class="copiedRequestId === row.upstream_request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.upstream_request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyUpstreamRequestId(row.upstream_request_id)"
            >
              <Icon :name="copiedRequestId === row.upstream_request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-user_agent="{ row }">
          <span v-if="row.user_agent" class="text-sm text-gray-600 dark:text-gray-400 block max-w-[320px] truncate" :title="row.user_agent">{{ formatUserAgent(row.user_agent) }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-ip_address="{ row }">
          <div v-if="row.ip_address">
            <span class="text-sm font-mono text-gray-600 dark:text-gray-400">{{ row.ip_address }}</span>
            <IpGeoCell :ip="row.ip_address" />
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #empty><EmptyState :message="t('usage.noRecords')" /></template>
      </DataTable>
    </div>
  </div>


</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { usageEstimates, usageEstimationReasonKey, usageCacheRate, usageDisplayStageRate, usageOutputStageRate, formatUsagePercent, formatUsageRate } from '@/utils/portalUsage'
import { useAppStore } from '@/stores/app'
import { formatDateTime, formatReasoningEffort, reasoningEffortValuesEqual } from '@/utils/format'
import { formatCacheTokens, formatMultiplier } from '@/utils/formatters'
import { formatTokenPricePerMillion } from '@/utils/usagePricing'
import { getUsageServiceTierLabel } from '@/utils/usageServiceTier'
import { resolveUsageRequestType } from '@/utils/usageRequestType'
import {
  LATENCY_BAR_CLASSES,
  LATENCY_BAR_FROM_CLASSES,
  LATENCY_BAR_TO_CLASSES,
  LATENCY_TEXT_CLASSES,
  durationSeverity,
  firstTokenSeverity,
} from '@/utils/latencyHealth'
import {
  BILLING_MODE_TOKEN,
  getBillingModeLabel,
  getBillingModeBadgeClass,
  isImageUsage,
  getDisplayBillingMode,
  imageUnitPrice,
} from '@/utils/billingMode'
import {
  formatImageBillingSize,
  formatImageInputSize,
  formatImageOutputSize,
  formatImageSizeBreakdown,
  formatImageSizeSource,
  hasImageOutputTokens,
  textOutputTokens,
  hasImageOutputCost,
  hasImageInputTokens,
  textInputTokens,
  hasImageInputCost,
} from '@/utils/imageUsage'

/** Compute the account-billed cost for display: (account_stats_cost ?? total_cost) * rate_multiplier */
function accountBilled(row: { total_cost?: number | null; account_stats_cost?: number | null; account_rate_multiplier?: number | null }): number {
  const base = row.account_stats_cost != null ? row.account_stats_cost : (row.total_cost ?? 0)
  const result = base * (row.account_rate_multiplier ?? 1)
  return Number.isNaN(result) ? 0 : result
}


import DataTable from '@/components/common/DataTable.vue'
import ChatAuxiliaryUsageDetails from '@/components/common/ChatAuxiliaryUsageDetails.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import IpGeoCell from '@/components/common/IpGeoCell.vue'
import UsageTimingTooltip from '@/components/usage/UsageTimingTooltip.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchBatch, getEntry } from '@/utils/ipGeoLookup'
import type { AdminUsageLog } from '@/types'
import type { Column } from '@/components/common/types'

interface Props {
  data: AdminUsageLog[]
  loading?: boolean
  columns: Column[]
  serverSideSort?: boolean
  defaultSortKey?: string
  defaultSortOrder?: 'asc' | 'desc'
  showAccountBilling?: boolean
  showUpstreamEndpoint?: boolean
  /** 嵌入统一卡片内使用：去掉自身卡片外观 */
  flat?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  loading: false,
  serverSideSort: false,
  defaultSortKey: '',
  defaultSortOrder: 'asc',
  showAccountBilling: true,
  showUpstreamEndpoint: true,
  flat: false
})
const emit = defineEmits<{
  userClick: [userID: number, email?: string]
  sort: [key: string, order: 'asc' | 'desc']
  ipGeoBatchFailed: []
}>()
const { t } = useI18n()
const appStore = useAppStore()
const copiedRequestId = ref<string | null>(null)
const showAccountBilling = props.showAccountBilling
const showUpstreamEndpoint = props.showUpstreamEndpoint
const ipGeoBatchLoading = ref(false)


const sessionColorClasses = [
  'bg-primary-100 text-primary-700 ring-1 ring-inset ring-primary-200 dark:bg-primary-900/40 dark:text-primary-200 dark:ring-primary-700/60',
  'bg-accent-100 text-accent-700 ring-1 ring-inset ring-accent-200 dark:bg-accent-900/40 dark:text-accent-200 dark:ring-accent-700/60',
  'bg-link-100 text-link-700 ring-1 ring-inset ring-link-200 dark:bg-link-900/40 dark:text-link-200 dark:ring-link-700/60',
  'bg-ok-100 text-ok-700 ring-1 ring-inset ring-ok-200 dark:bg-ok-900/40 dark:text-ok-200 dark:ring-ok-700/60',
  'bg-warn-100 text-warn-700 ring-1 ring-inset ring-warn-200 dark:bg-warn-900/40 dark:text-warn-200 dark:ring-warn-700/60',
  'bg-err-100 text-err-700 ring-1 ring-inset ring-err-200 dark:bg-err-900/40 dark:text-err-200 dark:ring-err-700/60',
] as const

const sessionVisuals = computed(() => {
  const bySession = new Map<string, { number: number; className: string }>()
  const byRow = new Map<number, { number: number; className: string }>()
  for (const row of props.data) {
    if (!row.session_id) continue
    const key = `${row.user_id}\u0000${row.session_id}`
    let visual = bySession.get(key)
    if (!visual) {
      let hash = 2166136261
      for (let i = 0; i < key.length; i++) {
        hash = Math.imul(hash ^ key.charCodeAt(i), 16777619) >>> 0
      }
      visual = {
        number: hash % 99 + 1,
        className: sessionColorClasses[Math.floor(hash / 99) % 6]!,
      }
      bySession.set(key, visual)
    }
    byRow.set(row.id, visual)
  }
  return byRow
})

const accountSwitchWarning = (row: AdminUsageLog): string => t('admin.usage.accountSwitchWarning', {
  previous: row.previous_account?.name || `#${row.previous_account_id}`,
  current: row.account?.name || `#${row.account_id}`,
})
const showLatency = computed(() => props.columns.some(col => col.key === 'latency'))
const showIpGeoToolbar = computed(() => props.columns.some((col) => col.key === 'ip_address'))

const formatReasoningEffortSource = (source: string | null | undefined): string => {
  const normalized = source?.trim() || ''
  if (!normalized) return '-'
  const labels: Record<string, string> = {
    explicit: t('usage.reasoningEffortSources.explicit'),
    default: t('usage.reasoningEffortSources.default'),
    model_suffix: t('usage.reasoningEffortSources.modelSuffix'),
  }
  return labels[normalized] || normalized
}

const hasReasoningEffortMapping = (row: AdminUsageLog): boolean => {
  const requested = row.reasoning_effort?.trim() || ''
  const forwarded = row.upstream_reasoning_effort?.trim() || ''
  return forwarded !== '' && (requested === '' || !reasoningEffortValuesEqual(requested, forwarded))
}

const sentUpstreamModel = (row: AdminUsageLog): string => row.upstream_model?.trim() || row.model?.trim() || ''

const normalizeModelVariant = (model: string): string => model
  .trim()
  .toLowerCase()
  .replace(/-latest$/, '')
  .replace(/-\d{4}-\d{2}-\d{2}$/, '')
  .replace(/-\d{8}$/, '')

const GEMINI_THINKING_TIER_SUFFIX = /-(minimal|low|medium|high|xhigh|max|tiered)$/

const normalizeAuditModelName = (model: string): string => model.trim().toLowerCase().replace(/^models\//, '')

// Antigravity reports the base Gemini model (gemini-4-neon) for tier IDs such as
// gemini-4-neon-high. The backend no longer flags this pair; this keeps rows recorded
// before that fix classified as a variant rather than a different model.
const isGeminiThinkingTierBaseResponse = (sent: string, response: string): boolean => {
  const sentName = normalizeAuditModelName(sent)
  if (!sentName.startsWith('gemini-') || !GEMINI_THINKING_TIER_SUFFIX.test(sentName)) return false
  const base = sentName.replace(GEMINI_THINKING_TIER_SUFFIX, '')
  return base !== 'gemini' && base === normalizeAuditModelName(response)
}

const isLikelyModelVariant = (row: AdminUsageLog): boolean => {
  const sent = sentUpstreamModel(row)
  const response = row.upstream_response_model?.trim() || ''
  if (sent === '' || response === '') return false
  return normalizeModelVariant(sent) === normalizeModelVariant(response) ||
    isGeminiThinkingTierBaseResponse(sent, response)
}

const modelAuditTitle = (row: AdminUsageLog): string => [
  `${t('usage.requestedModel')}: ${row.model || '-'}`,
  `${t('usage.sentUpstreamModel')}: ${sentUpstreamModel(row) || '-'}`,
  `${t('usage.upstreamResponseModel')}: ${row.upstream_response_model || '-'}`,
].join('\n')

const serviceTierAuditLabel = (tier: string | null | undefined): string =>
  tier?.trim() ? getUsageServiceTierLabel(tier, t) : '—'

const serviceTierAuditTitle = (row: AdminUsageLog): string => [
  t('admin.usage.serviceTierDowngraded'),
  `${t('admin.usage.requestedServiceTier')}: ${serviceTierAuditLabel(row.requested_service_tier)}`,
  `${t('admin.usage.upstreamServiceTier')}: ${serviceTierAuditLabel(row.upstream_service_tier)}`,
  `${t('admin.usage.billedServiceTier')}: ${serviceTierAuditLabel(row.service_tier)}`,
].join('\n')

const currentPageIps = computed(() =>
  Array.from(new Set(props.data.map((row) => row.ip_address).filter((ip): ip is string => Boolean(ip))))
)

const pendingIpCount = computed(() => {
  if (!showIpGeoToolbar.value) return 0
  return currentPageIps.value.filter((ip) => {
    const status = getEntry(ip).status
    return status === 'idle' || status === 'error'
  }).length
})

const handleBatchFetchIpGeo = async () => {
  ipGeoBatchLoading.value = true
  try {
    const ok = await fetchBatch(currentPageIps.value)
    if (!ok) emit('ipGeoBatchFailed')
  } finally {
    ipGeoBatchLoading.value = false
  }
}

const copyIdentifier = async (value: string, copiedMessage: string) => {
  try {
    await navigator.clipboard.writeText(value)
    copiedRequestId.value = value
    appStore.showSuccess(copiedMessage)
    window.setTimeout(() => {
      if (copiedRequestId.value === value) copiedRequestId.value = null
    }, 2000)
  } catch {
    appStore.showError(t('common.copyFailed'))
  }
}

const copyRequestId = (requestId: string) => copyIdentifier(requestId, t('admin.usage.requestIdCopied'))
const copyUpstreamRequestId = (upstreamRequestId: string) =>
  copyIdentifier(upstreamRequestId, t('admin.usage.upstreamRequestIdCopied'))

const getRequestTypeLabel = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return t('usage.cyber')
  if (requestType === 'live') return t('usage.live')
  if (requestType === 'ws_v2') return t('usage.ws')
  if (requestType === 'stream') return t('usage.stream')
  if (requestType === 'sync') return t('usage.sync')
  return t('usage.unknown')
}

const getRequestTypeBadgeClass = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200'
  if (requestType === 'live') return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200'
  if (requestType === 'ws_v2') return 'bg-violet-100 text-violet-800 dark:bg-violet-900 dark:text-violet-200'
  if (requestType === 'stream') return 'bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-200'
  if (requestType === 'sync') return 'bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-200'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-900 dark:text-amber-200'
}



const formatUserAgent = (ua: string): string => {
  return ua
}

// 超过 1 分钟简化为 "Xm Ys"，免去人工换算（超过 1 小时再进位为 "Xh Ym"）
const formatDuration = (ms: number | null | undefined): string => {
  if (ms == null) return '-'
  if (ms < 1000) return `${ms}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)}s`
  const totalSec = Math.round(ms / 1000)
  if (totalSec < 3600) return `${Math.floor(totalSec / 60)}m ${totalSec % 60}s`
  return `${Math.floor(totalSec / 3600)}h ${Math.floor((totalSec % 3600) / 60)}m`
}

const formatCacheReadRate = (row: AdminUsageLog): string => {
  return formatUsagePercent(usageCacheRate(row))
}

// 首屏先保留用户、模型、类型、Token、费用和时间，诊断字段仍可在移动端一键展开。
const mobileSecondaryColumns = [
  'username',
  'api_key',
  'account',
  'reasoning_effort',
  'reasoning_effort_source',
  'endpoint',
  'group',
  'billing_mode',
  'request_id',
  'upstream_request_id',
  'user_agent',
  'ip_address',
]

</script>

<style scoped>
.usage-records-table :deep(.table-header th) {
  border-bottom: 1px solid var(--atelier-border-strong);
  background-color: var(--atelier-subtle);
  color: var(--atelier-ink-secondary);
  font-size: 0.8125rem;
  font-weight: 600;
  letter-spacing: 0;
  text-transform: none;
}

.usage-records-table :deep(.table-body > tr + tr) {
  border-top-color: var(--atelier-border);
}

.usage-records-table :deep(.table-body td) {
  padding-block: 11px;
}

.usage-latency-grid > :nth-child(2n) {
  text-align: right;
}

.usage-records-table, .usage-detail-popover { font-variant-numeric: tabular-nums; }
.usage-records-table :deep(.table-record-card) {
  margin-top: 0;
  padding: 14px 16px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-card);
  background: var(--atelier-surface);
  box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs);
}
.usage-records-table :deep(.table-record-card::before) {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: var(--atelier-accent);
  opacity: 0.72;
}
.usage-records-table :deep(.table-record-fields) {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px 12px;
}
.usage-records-table :deep(.table-record-fields > [data-field]) {
  grid-column: 1 / -1;
  margin-block: 0;
  display: grid;
  grid-template-columns: 52px minmax(0, 1fr);
  align-items: baseline;
  gap: 8px;
}
.usage-records-table :deep(.table-record-fields > [data-field] > span:first-child) {
  font-size: 13px;
  color: var(--atelier-ink-secondary);
}
.usage-records-table :deep(.table-record-fields > :is([data-field="stream"], [data-field="billing_mode"])) {
  grid-column: auto;
}
.usage-records-table :deep([data-field="model"] .break-all) {
  padding-left: 0 !important;
  word-break: normal;
  text-wrap: balance;
}
.usage-records-table :deep(.table-record-fields > [data-field="group"]:lang(zh)) {
  grid-template-columns: 32px minmax(0, 1fr);
}
.usage-records-table :deep([data-field="cost"] .group) {
  margin-left: auto !important;
}
.usage-records-table :deep([data-field="group"] .rounded-full) {
  display: block;
  width: fit-content;
  padding: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  text-wrap: balance;
}
.usage-records-table :deep([data-field="tokens"]),
.usage-records-table :deep([data-field="cost"]) {
  align-items: center;
}
.usage-records-table :deep([data-field="tokens"]) {
  padding-top: 12px;
  border-top: 1px solid var(--atelier-border);
}
.usage-records-table :deep(.table-record-fields .token-summary) {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 44px;
  gap: 0;
}
.usage-records-table :deep(.table-record-fields .token-values) {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 8px;
}
.usage-records-table :deep(.table-record-fields .token-values > *) {
  margin: 0;
}
.usage-records-table :deep(.table-record-fields .token-rates) {
  flex-basis: 100%;
  gap: 4px;
}
.usage-records-table :deep(.table-mobile-details-toggle) {
  display: inline-flex;
  min-height: 40px;
  align-items: center;
  gap: 6px;
  margin: 0 0 2px;
  padding: 8px 10px;
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-control);
  background: var(--atelier-subtle);
  color: var(--atelier-ink-secondary);
  font-size: 0.75rem;
  font-weight: 600;
}
.usage-records-table :deep(.table-mobile-details-toggle:hover) {
  border-color: var(--atelier-border-strong);
  color: var(--atelier-ink);
}
.usage-records-table :deep(.table-mobile-details-toggle:focus-visible) {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}
.usage-detail-popover .flex {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 0.75rem;
}
.usage-detail-popover .flex > * {
  min-width: 0;
  overflow-wrap: anywhere;
}
.usage-detail-popover .flex > :last-child {
  text-align: right;
}

@media (max-width: 767px) {
  .usage-detail-popover .flex {
    padding-block: 3px;
  }
}
</style>
