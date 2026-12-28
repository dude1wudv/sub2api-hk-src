<template>
  <div :key="userId()" class="desk-page api-workspace mx-auto w-full max-w-[88rem] space-y-3">
    <header class="desk-toolbar justify-between">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <h1 class="desk-heading">{{ text('API 密钥', 'API keys') }}</h1>
        <span class="portal-api-count font-mono tabular-nums">
          {{ keysKnown ? keyTotal : '—' }}
        </span>
        <div v-if="keys.length && !keysError" class="page-status hidden flex-wrap items-center gap-3 lg:flex">
          <span>{{ text('本页', 'This page') }}</span>
          <span v-for="item in pageStatus" :key="item.label" :class="item.color" class="inline-flex items-center gap-1">
            <Icon :name="item.icon" size="xs" aria-hidden="true" />
            {{ item.label }} <strong class="font-mono tabular-nums">{{ item.count }}</strong>
          </span>
        </div>
      </div>
      <div class="desk-toolbar key-tools">
        <TeamWorkspaceLink />
        <UiButton
          variant="ghost"
          size="sm"
          class="h-9 w-9 p-0"
          :title="text('刷新', 'Refresh')"
          :disabled="keysLoading || groupsLoading || retryRemaining > 0"
          :aria-label="text('刷新', 'Refresh')"
          data-test="refresh-keys"
          @click="refreshPage"
        >
          <Icon name="refresh" size="xs" aria-hidden="true" />
        </UiButton>
        <UiButton
          variant="ghost"
          size="sm"
          class="h-9"
          :aria-pressed="bulkMode"
          data-test="bulk-mode-toggle"
          @click="toggleBulkMode"
        >
          {{ bulkMode ? text('退出批量管理', 'Exit bulk') : text('批量管理', 'Bulk edit') }}
        </UiButton>
        <UiButton
          data-tour="keys-create-btn"
          :disabled="creationDisabled"
          :aria-describedby="creationDisabled ? 'key-creation-state' : undefined"
          @click="openCreate()"
        >
          <Icon name="plus" size="xs" aria-hidden="true" />
          {{ text('创建密钥', 'Create key') }}
        </UiButton>
      </div>
    </header>

    <div id="api-quick-start" class="atelier-surface desk-toolbar justify-between text-sm">
      <div class="portal-api-endpoint flex min-w-0 items-center gap-2">
        <Icon name="terminal" size="sm" class="shrink-0 text-[var(--atelier-accent-text)]" aria-hidden="true" />
        <span class="shrink-0 font-medium">Base URL</span>
        <code class="truncate font-mono text-[var(--atelier-ink)]" :title="apiBaseUrl">
          {{ apiBaseUrl || '—' }}
        </code>
        <button
          type="button"
          class="atelier-btn atelier-btn-ghost h-9 w-9 shrink-0 p-0"
          :disabled="!apiBaseUrl"
          :aria-label="text('复制 API 端点', 'Copy API endpoint')"
          data-test="copy-endpoint"
          @click="copyEndpoint"
        >
          <Icon name="copy" size="xs" aria-hidden="true" />
        </button>
      </div>
      <div class="desk-toolbar key-tools">
        <UiButton
          variant="ghost"
          size="sm"
          :disabled="!apiBaseUrl"
          :title="text('仅复制 Base URL 和密钥占位符', 'Copy the Base URL and a placeholder key')"
          data-test="copy-assistant-setup"
          @click="copyAssistantSetup"
        >
          <Icon name="copy" size="xs" aria-hidden="true" />
          {{ mobile ? text('复制给助手', 'Copy setup') : text('复制给编程助手', 'Copy for coding assistant') }}
        </UiButton>
        <UiButton variant="ghost" size="sm" class="h-9" @click="quickstartOpen = true">
          <Icon name="bolt" size="xs" aria-hidden="true" />
          {{ mobile ? text('一键接入', 'Setup') : text('一键接入配置', 'Quickstart hub') }}
        </UiButton>
        <RouterLink to="/playground" class="atelier-btn atelier-btn-ghost min-h-8 px-2.5 text-xs">
          <Icon name="play" size="xs" aria-hidden="true" />
          {{ mobile ? text('调试', 'Test') : text('在线调试', 'Playground') }}
        </RouterLink>
        <RouterLink to="/connect" class="atelier-btn atelier-btn-ghost min-h-8 px-2.5 text-xs">
          <Icon name="book" size="xs" aria-hidden="true" />
          {{ mobile ? text('指南', 'Guide') : text('接入指南', 'Guide') }}
        </RouterLink>
      </div>
    </div>

    <!-- Group Availability State -->
    <p id="key-creation-state" v-if="groupsLoading" class="text-xs text-[var(--atelier-ink-muted)]" role="status">
      {{ text('正在读取可绑定分组…', 'Loading groups available for your keys…') }}
    </p>
    <div
      id="key-creation-state"
      v-else-if="groupsError"
      class="flex items-center justify-between gap-2 rounded-lg border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-4 py-2.5 text-xs text-[var(--atelier-err)]"
      role="alert"
    >
      <span><Icon name="exclamationTriangle" size="sm" class="inline" aria-hidden="true" /> {{ groupsError }}</span>
      <UiButton variant="ghost" size="sm" class="min-h-9" :disabled="retryRemaining > 0" @click="loadGroups">
        {{ retryRemaining > 0 ? `${retryRemaining}s` : text('重试分组加载', 'Retry groups') }}
      </UiButton>
    </div>
    <div
      id="key-creation-state"
      v-else-if="!groups.length"
      class="flex items-center justify-between gap-2 rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] px-4 py-2.5 text-xs text-[var(--atelier-ink-secondary)]"
    >
      <span>{{ text('当前账户没有可绑定分组，暂时无法创建 API Key。', 'Your account has no available group for creating an API key.') }}</span>
      <UiButton variant="ghost" size="sm" class="min-h-9" @click="loadGroups">{{ text('刷新分组', 'Refresh groups') }}</UiButton>
    </div>

    <!-- Main Key List Section -->
    <section
      id="portal-api-keys"
      class="atelier-surface min-w-0 space-y-3"
      :class="{ 'rates-unavailable': groupsLoading || !!groupsError }"
      aria-labelledby="portal-api-keys-title"
    >
      <h2 id="portal-api-keys-title" class="sr-only">{{ text('密钥列表', 'Key list') }}</h2>

      <!-- Newly Created Key Notice Banner -->
      <div
        v-if="lastCreated && !keyFormOpen"
        class="desk-toolbar justify-between border-b border-[var(--atelier-border)] pb-3 text-sm"
        role="status"
      >
        <div class="flex items-center gap-2">
          <span>{{ text('密钥已创建：', 'Key created: ') }}<strong class="font-semibold">{{ lastCreated.name }}</strong></span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <UiButton variant="secondary" size="sm" class="min-h-9" @click="copyKey(lastCreated)">
            <Icon name="copy" size="xs" aria-hidden="true" />
            {{ text('复制密钥', 'Copy key') }}
          </UiButton>
          <UiButton v-if="!hideCcsImport" variant="secondary" size="sm" class="min-h-9" @click="importToCcs(lastCreated)">
            {{ t('keys.importToCcSwitch') }}
          </UiButton>
          <PortalMagpieImport v-if="hasPlaintextApiKey(lastCreated.key)" :api-key="lastCreated" :secret="lastCreated.key" class="min-h-9" />
          <button
            type="button"
            class="atelier-btn atelier-btn-ghost h-11 w-11 p-0"
            :aria-label="text('关闭创建提示', 'Dismiss creation message')"
            @click="lastCreated = null"
          >
            ✕
          </button>
        </div>
      </div>

      <form
        v-if="keysKnown && (keyTotal > 0 || hasKeyFilters)"
        class="portal-api-filters relative z-10 space-y-2"
        aria-controls="portal-api-key-results"
        autocomplete="off"
        :aria-label="text('密钥筛选与排序', 'Key filters and sorting')"
        @submit.prevent="applyKeyFilters"
      >
        <div class="desk-toolbar portal-api-filter-bar">
          <div class="flex min-w-0 flex-1 items-center gap-2 md:max-w-xs">
            <div class="relative min-w-0 flex-1">
              <Icon name="search" size="xs" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--atelier-ink-muted)]" aria-hidden="true" />
              <input
                v-model="keySearch"
                type="search"
                class="atelier-input h-9 !pl-8 text-base md:text-sm"
                autocomplete="off"
                autocapitalize="none"
                :spellcheck="false"
                :aria-label="text('搜索 API Key', 'Search API keys')"
                :placeholder="text('搜索名称或密钥', 'Search name or key')"
              />
            </div>
            <UiButton type="submit" variant="ghost" size="sm" class="h-9 px-2">
              {{ text('搜索', 'Search') }}
            </UiButton>
          </div>
          <div v-if="!mobile" class="min-w-28">
            <UiSelect
              :model-value="keyStatusFilter"
              :options="statusFilterOptions"
              size="sm"
              :aria-label="text('密钥状态', 'Key status')"
              @update:model-value="(val) => { keyStatusFilter = String(val ?? ''); applyKeyFilters() }"
            />
          </div>
          <div v-if="!mobile && groups.length" class="min-w-28 max-w-44">
            <UiSelect
              :model-value="keyGroupFilter"
              :options="groupFilterOptions"
              size="sm"
              :aria-label="text('密钥分组', 'Key group')"
              @update:model-value="(val) => { keyGroupFilter = String(val ?? ''); applyKeyFilters() }"
            />
          </div>

          <div class="ml-auto flex items-center gap-2">
            <UiButton
              variant="ghost"
              size="sm"
              class="h-9 px-2"
              aria-controls="key-extra-filters"
              :aria-expanded="moreFiltersOpen"
              data-test="more-filters-toggle"
              @click="moreFiltersOpen = !moreFiltersOpen"
            >
              <Icon :name="moreFiltersOpen ? 'chevronUp' : 'filter'" size="xs" aria-hidden="true" />
              {{ text('筛选', 'Filters') }}{{ extraFilterCount > 0 ? ` (${extraFilterCount})` : '' }}
            </UiButton>
            <details
              v-if="!mobile"
              ref="columnSettings"
              class="relative"
              @keydown.esc.stop="closeColumnSettings(true)"
            >
              <summary class="atelier-btn atelier-btn-ghost h-9 cursor-pointer list-none px-3 text-xs [&::-webkit-details-marker]:hidden">
                {{ text('显示列', 'Columns') }}
              </summary>
              <div class="absolute right-0 top-full z-20 mt-1.5 w-44 max-w-[calc(100vw-2rem)] space-y-1 rounded-lg border border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] p-2 shadow-[var(--atelier-shadow-md)]">
                <label v-for="column in keyColumns" :key="column.id" class="flex min-h-9 cursor-pointer gap-2 items-center gap-2 rounded px-2 text-xs hover:bg-[var(--atelier-hover)]">
                  <input
                    type="checkbox"
                    class="h-4 w-4 accent-[var(--atelier-accent)]"
                    :checked="!hiddenKeyColumns.includes(column.id)"
                    :data-test="`key-column-${column.id}`"
                    @change="setKeyColumnVisible(column.id, ($event.target as HTMLInputElement).checked)"
                  />
                  {{ column.label }}
                </label>
              </div>
            </details>
            <UiButton v-if="hasKeyFilters" variant="ghost" size="sm" class="h-9" @click="resetKeyFilters">
              {{ text('清除筛选', 'Reset') }}
            </UiButton>
          </div>
        </div>

        <div
          v-show="moreFiltersOpen"
          id="key-extra-filters"
          class="desk-toolbar"
        >
          <div v-if="mobile" class="min-w-28 flex-1">
            <UiSelect
              :model-value="keyStatusFilter"
              :options="statusFilterOptions"
              size="sm"
              :aria-label="text('密钥状态', 'Key status')"
              @update:model-value="(val) => { keyStatusFilter = String(val ?? ''); applyKeyFilters() }"
            />
          </div>
          <div v-if="mobile && groups.length" class="min-w-28 flex-1">
            <UiSelect
              :model-value="keyGroupFilter"
              :options="groupFilterOptions"
              size="sm"
              :aria-label="text('密钥分组', 'Key group')"
              @update:model-value="(val) => { keyGroupFilter = String(val ?? ''); applyKeyFilters() }"
            />
          </div>
          <div class="min-w-32 flex-1 sm:flex-none">
            <UiSelect
              :model-value="keyScopeFilter"
              :options="scopeFilterOptions"
              size="sm"
              :aria-label="text('密钥用途', 'Key scope')"
              @update:model-value="(val) => { keyScopeFilter = String(val ?? ''); applyKeyFilters() }"
            />
          </div>
          <div class="flex min-w-40 flex-1 items-center gap-2 sm:flex-none">
            <UiSelect
              :model-value="keySortBy"
              :options="keySortOptions"
              size="sm"
              :aria-label="text('排序字段', 'Sort by')"
              @update:model-value="(value) => setKeySort(String(value))"
            />
            <UiButton
              variant="ghost"
              size="sm"
              class="h-9"
              :aria-label="keySortOrder === 'asc' ? text('当前升序，切换到降序', 'Ascending, switch to descending') : text('当前降序，切换到升序', 'Descending, switch to ascending')"
              data-test="key-sort-direction"
              @click="setKeySort(keySortBy, keySortOrder === 'asc' ? 'desc' : 'asc')"
            >
              <Icon :name="keySortOrder === 'asc' ? 'chevronUp' : 'chevronDown'" size="xs" aria-hidden="true" />
            </UiButton>
          </div>
        </div>
      </form>

      <!-- Action / Load Errors -->
      <p v-if="actionError" class="rounded-lg border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-4 py-2.5 text-xs text-[var(--atelier-err)]" role="alert">
        <Icon name="exclamationTriangle" size="sm" class="inline" aria-hidden="true" /> {{ actionError }}
      </p>
      <div v-if="keysLoading && !keys.length" class="py-12 text-center text-sm text-[var(--atelier-ink-muted)]" role="status">
        {{ text('正在加载密钥…', 'Loading API keys…') }}
      </div>
      <div
        v-if="keysError"
        class="flex items-center justify-between gap-2 rounded-lg border border-[var(--atelier-err)]/25 bg-[var(--atelier-err-bg)] px-4 py-2.5 text-xs text-[var(--atelier-err)]"
        role="alert"
      >
        <span><Icon name="exclamationTriangle" size="sm" class="inline" aria-hidden="true" /> {{ keysError }}</span>
        <UiButton variant="ghost" size="sm" class="min-h-9" :disabled="retryRemaining > 0" @click="loadKeys">
          {{ retryRemaining > 0 ? `${retryRemaining}s` : text('重试', 'Retry') }}
        </UiButton>
      </div>

      <!-- Empty State -->
      <div
        v-if="!keysLoading && !keysError && !keys.length"
        class="px-6 py-12 text-center"
      >
        <div class="mx-auto max-w-md space-y-3">
          <p class="text-sm text-[var(--atelier-ink-secondary)]">
            {{ hasKeyFilters ? text('没有符合筛选条件的密钥。', 'No keys match these filters.') : text('还没有 API Key。创建一个密钥，开始接入你的应用。', 'No API keys yet. Create one to connect your application.') }}
          </p>
          <div>
            <UiButton v-if="hasKeyFilters" variant="secondary" size="sm" class="min-h-9" @click="resetKeyFilters">
              {{ text('清除筛选', 'Clear filters') }}
            </UiButton>
            <UiButton v-else variant="ghost" size="sm" class="h-9" :disabled="creationDisabled" :aria-describedby="creationDisabled ? 'key-creation-state' : undefined" @click="openCreate()">
              <Icon name="plus" size="xs" aria-hidden="true" />
              {{ text('创建密钥', 'Create key') }}
            </UiButton>
          </div>
        </div>
      </div>

      <p v-if="keysError && keys.length" class="text-xs text-[var(--atelier-ink-muted)]">
        {{ text('以下为上次成功加载的数据。', 'Showing the last successfully loaded data.') }}
      </p>
      <div id="portal-api-key-results" class="min-w-0">
      <PortalDataState
        v-if="usageError"
        :error="usageError"
        :retry-label="text('重试用量', 'Retry usage') + (retryRemaining > 0 ? ` (${retryRemaining}s)` : '')"
        :retry-disabled="usageLoading || retryRemaining > 0"
        @retry="retryUsage"
      >
        <Icon name="exclamationTriangle" class="order-first shrink-0" size="sm" aria-hidden="true" />
      </PortalDataState>
      <p v-if="usageLoading" role="status" class="text-xs text-[var(--atelier-ink-muted)]">
        {{ text('正在刷新密钥用量…', 'Refreshing key usage…') }}
      </p>

      <PortalApiKeyTable
        v-if="keys.length"
        :queue-counts="queueCounts"
        :queue-unavailable="queueUnavailable"
        :keys="keys"
        :groups="groups"
        :group-rates="groupRates"
        :usage-stats="usageStats"
        :busy-ids="busyKeyIds"
        :selectable="bulkMode"
        :selected-ids="selectedKeyIds"
        :hide-ccs="hideCcsImport"
        :hidden-columns="hiddenKeyColumns"
        :sort-by="keySortBy"
        :sort-order="keySortOrder"
        @select="selectKey"
        @select-all="selectPageKeys"
        @copy="copyKey"
        @reveal="openReveal"
        @use="openUseKey"
        @usage="usageKey = $event"
        @downstream="openDownstream"
        @copy-downstream="copyDownstreamUrl"
        @import-ccs="importToCcs"
        @magpie="openMagpie"
        @sort="sortKeyColumn"
        @edit="openEdit"
        @toggle="toggleKey"
        @delete="confirmDelete"
      >
        <template #actions="{ apiKey, mobile: card }">
          <div
            data-test="key-row-actions"
            class="key-row-actions"
            :class="{ 'w-full justify-between': card }"
            @click.stop
          >
            <UiButton
              variant="secondary" size="sm" class="key-connect" data-test="use-key"
              :aria-label="text('接入：', 'Connect: ') + apiKey.name"
              :disabled="busyKeyIds.has(apiKey.id)" @click="openUseKey(apiKey)"
            >
              <Icon name="terminal" size="xs" aria-hidden="true" />
              {{ text('接入', 'Connect') }}
            </UiButton>
            <UiButton
              variant="ghost" size="sm" data-test="key-usage"
              :aria-label="text('用量详情：', 'Usage details: ') + apiKey.name"
              :title="text('用量详情', 'Usage details')" @click="usageKey = apiKey"
            >
              {{ text('用量', 'Usage') }}
            </UiButton>
            <DropdownMenuRoot :modal="false">
              <DropdownMenuTrigger as-child>
                <UiButton
                  variant="ghost" size="sm" data-test="key-more"
                  :title="text('更多密钥操作：', 'More key actions: ') + apiKey.name"
                  :aria-label="text('更多密钥操作：', 'More key actions: ') + apiKey.name"
                  @pointerdown.stop
                >
                  <Ellipsis :size="18" aria-hidden="true" />
                  <span class="key-more-label">{{ text('更多', 'More') }}</span>
                </UiButton>
              </DropdownMenuTrigger>
              <DropdownMenuPortal :to="overlayHost ?? 'body'">
                <DropdownMenuContent
                  align="end" :side-offset="5" :collision-padding="12"
                  class="z-[250] max-h-[var(--reka-dropdown-menu-content-available-height)] max-w-[var(--reka-dropdown-menu-content-available-width)] overflow-auto rounded-lg border border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] p-1.5 text-[var(--atelier-ink)] shadow-[var(--atelier-shadow-md)]"
                  @click.stop
                >
                  <DropdownMenuItem
                    v-for="action in keyMenuItems(apiKey)" :key="action.id" :data-test="action.id"
                    :disabled="action.disabled"
                    :class="{ 'text-[var(--atelier-err)]': action.id === 'delete-key' }"
                    class="flex min-h-9 cursor-pointer select-none items-center rounded-md px-3 text-sm outline-none data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50 data-[highlighted]:bg-[var(--atelier-hover)]"
                    @select="action.run"
                  >
                    <component :is="action.icon" :size="15" aria-hidden="true" />
                    <span>{{ action.label }}</span>
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenuPortal>
            </DropdownMenuRoot>
          </div>
        </template>
      </PortalApiKeyTable>
      </div>

      <!-- Floating Bulk Action Bar (cleanly appears when bulkMode or selected) -->
      <div
        v-if="bulkMode"
        class="sticky bottom-4 z-20 mx-auto flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[var(--atelier-border-strong)] bg-[var(--atelier-surface)] px-4 py-2.5 shadow-[var(--atelier-shadow-md)]"
      >
        <div class="flex items-center gap-3 text-xs">
          <label class="inline-flex min-h-9 cursor-pointer items-center gap-2 font-medium text-[var(--atelier-ink)]">
            <input
              type="checkbox"
              class="h-4 w-4 accent-[var(--atelier-accent)]"
              :checked="allPageKeysSelected"
              :indeterminate="somePageKeysSelected"
              :disabled="keysLoading || !!keysError || !keys.length || busyKeyIds.size > 0"
              data-test="bulk-select-all"
              @change="selectPageKeys(($event.target as HTMLInputElement).checked)"
            />
            <span>{{ text('当前页全选', 'Select page') }}</span>
          </label>
          <span class="font-mono tabular-nums text-[var(--atelier-ink-secondary)]" aria-live="polite">
            {{ text('已选择 ', 'Selected: ') }}{{ selectedKeys.length }}{{ text(' 个', ' keys') }}
          </span>
        </div>
        <div class="flex items-center gap-2">
          <UiButton variant="ghost" size="sm" class="min-h-9" :disabled="!selectedKeys.length" @click="clearSelection">
            {{ text('清空选择', 'Clear') }}
          </UiButton>
          <UiButton
            variant="primary"
            size="sm"
            class="min-h-9"
            :disabled="!selectedKeys.length || keysLoading || !!keysError || busyKeyIds.size > 0"
            data-test="bulk-edit-keys"
            @click="bulkFormOpen = true"
          >
            {{ text('批量编辑', 'Edit selected') }}
          </UiButton>
        </div>
      </div>

      <!-- Pagination -->
      <nav
        v-if="keyTotal > 0 && !keysError"
        class="portal-api-pagination desk-toolbar justify-between border-t border-[var(--atelier-border)] pt-3 text-xs text-[var(--atelier-ink-secondary)]"
        :aria-label="text('密钥分页', 'API key pages')"
      >
        <div class="flex flex-wrap items-center gap-3 font-mono tabular-nums">
          <span>
            {{ text('显示 ', 'Showing ') }}{{ rangeStart }}{{ text(' 至 ', '–') }}{{ rangeEnd }}{{ text(' 共 ', ' of ') }}{{ keyTotal }}{{ text(' 条', '') }}
          </span>
          <div class="inline-flex items-center gap-2">
            <span class="font-sans text-[var(--atelier-ink-muted)]">{{ text('每页', 'Per page') }}</span>
            <div class="w-20">
              <UiSelect
                :model-value="keyPageSize"
                :options="pageSizeOptions"
                size="sm"
                :disabled="keysLoading"
                :aria-label="text('每页密钥数量', 'Keys per page')"
                @update:model-value="(val) => { keyPageSize = Number(val || 20); changePageSize() }"
              />
            </div>
          </div>
        </div>
        <div class="flex min-w-0 flex-wrap items-center gap-1">
          <button
            type="button"
            class="atelier-btn atelier-btn-ghost h-9 w-9 p-0 font-mono text-xs"
            :disabled="keysLoading || keyPage <= 1"
            :aria-label="text('上一页', 'Previous')"
            @click="goToPage(keyPage - 1)"
          >
            <Icon name="chevronLeft" size="xs" aria-hidden="true" />
          </button>
          <template v-for="(page, index) in pageList" :key="page">
            <span v-if="pageSeparated(index)" class="px-1 text-[var(--atelier-ink-muted)]">…</span>
            <button
              type="button"
              class="atelier-btn h-9 min-w-9 px-2 font-mono text-xs tabular-nums"
              :class="page === keyPage ? 'bg-[var(--atelier-accent-soft)] font-semibold text-[var(--atelier-accent-text)]' : 'atelier-btn-ghost'"
              :disabled="keysLoading"
              :aria-current="page === keyPage ? 'page' : undefined"
              @click="goToPage(page)"
            >{{ page }}</button>
          </template>
          <button
            type="button"
            class="atelier-btn atelier-btn-ghost h-9 w-9 p-0 font-mono text-xs"
            :disabled="keysLoading || keyPage >= keyPages"
            :aria-label="text('下一页', 'Next')"
            @click="goToPage(keyPage + 1)"
          >
            <Icon name="chevronRight" size="xs" aria-hidden="true" />
          </button>
        </div>
      </nav>
    </section>

    <!-- Bottom Resource Links -->
    <section class="desk-section desk-toolbar" :aria-label="text('接入资源', 'Connection resources')">
      <RouterLink
        v-if="plazaEnabled"
        to="/model-plaza?embedded=1"
        class="atelier-btn atelier-btn-ghost h-9 px-3 text-xs"
      >
        <Icon name="grid" size="xs" aria-hidden="true" />
        {{ text('模型与价格', 'Models & pricing') }}
        <Icon name="arrowRight" size="xs" aria-hidden="true" />
      </RouterLink>
      <UiButton variant="ghost" size="sm" class="h-9" :aria-expanded="examplesOpen" @click="examplesOpen = !examplesOpen">
        <Icon name="terminal" size="xs" aria-hidden="true" />
        {{ text('调用示例', 'Request examples') }}
        <Icon name="chevronDown" size="xs" aria-hidden="true" />
      </UiButton>
      <a
        v-if="docUrl"
        :href="docUrl"
        target="_blank"
        rel="noopener noreferrer"
        class="atelier-btn atelier-btn-ghost h-9 px-3 text-xs"
      >
        <Icon name="book" size="xs" aria-hidden="true" />
        {{ text('接入文档', 'Documentation') }}
        <Icon name="externalLink" size="xs" aria-hidden="true" />
      </a>
      <UiButton v-else variant="ghost" size="sm" class="h-9" @click="docsOpen = true">
        <Icon name="book" size="xs" aria-hidden="true" />
        {{ text('接入指南', 'Quick start') }}
        <Icon name="arrowRight" size="xs" aria-hidden="true" />
      </UiButton>
    </section>
    <PortalApiExamples v-if="examplesOpen" v-model:model="exampleModel" />

    <!-- Slide-over Create / Edit Key Drawer -->
    <PortalKeyForm
      :open="keyFormOpen"
      :editing="editingKey"
      :groups="groups"
      :group-rates="groupRates"
      :selected-group="formGroupId"
      :base-url="apiRoot || apiBaseUrl"
      @close="closeKeyForm"
      @saved="onKeySaved"
      @sealed="loadKeys"
    >
      <template #created-actions>
        <PortalMagpieImport v-if="lastCreated && hasPlaintextApiKey(lastCreated.key)" :api-key="lastCreated" :secret="lastCreated.key" />
      </template>
    </PortalKeyForm>

    <!-- Reveal Browser-Sealed API Key Dialog -->
    <PortalDialog
      :open="!!revealTarget"
      :title="text('查看已封存的 API Key', 'Reveal sealed API key')"
      @close="closeReveal"
    >
      <div v-if="revealPlaintext" class="space-y-3" data-test="reveal-key-plaintext">
        <p class="text-xs text-[var(--atelier-ink-secondary)]">
          {{ text('已在本地浏览器解密完成，关闭对话框后将从内存清除。', 'Decrypted locally in your browser; cleared from memory when closed.') }}
        </p>
        <div class="flex items-center gap-2 rounded-lg border border-[var(--atelier-border-strong)] bg-[var(--atelier-subtle)] p-2.5">
          <code class="min-w-0 flex-1 break-all font-mono text-xs text-[var(--atelier-ink)]">{{ revealPlaintext }}</code>
          <UiButton variant="primary" size="sm" @click="copyRevealedKey">
            <Icon name="copy" size="xs" aria-hidden="true" />
            {{ text('复制', 'Copy') }}
          </UiButton>
        </div>
        <div v-if="revealTarget" class="flex flex-wrap items-center gap-2">
          <UiButton v-if="!hideCcsImport" variant="secondary" size="sm" @click="importToCcs({ ...revealTarget, key: revealPlaintext })">
            {{ t('keys.importToCcSwitch') }}
          </UiButton>
          <PortalMagpieImport :api-key="revealTarget" :secret="revealPlaintext" />
        </div>
      </div>

      <div v-else class="space-y-3">
        <p class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
          {{ text('完成身份验证后获取加密密文，并在本地浏览器使用登录密码解密。', 'Verify your identity to fetch the ciphertext, then decrypt it locally with your login password.') }}
        </p>
        <KeyFactorVerification
          ref="revealVerifyRef"
          :factors="revealFactors"
          :locked-method="revealTarget?.seal_auth_factor || ''"
          :disabled="revealing"
          @change="revealVerifyPayload = $event"
          @submit="submitReveal"
        />
        <label
          v-if="revealVerifyPayload?.method !== 'password'"
          class="block space-y-1 text-xs font-medium text-[var(--atelier-ink-secondary)]"
        >
          <span>{{ text('登录密码（用于本地解密）', 'Login password (for local decryption)') }}</span>
          <input
            v-model="revealDecryptPassword"
            type="password"
            autocomplete="current-password"
            class="atelier-input text-xs"
            :placeholder="text('输入封存时使用的登录密码', 'Enter the login password used to seal this key')"
            :disabled="revealing"
            data-test="reveal-decrypt-password"
            @keyup.enter="submitReveal"
          />
        </label>
        <p v-if="revealError" role="alert" class="text-xs text-[var(--atelier-err)]">{{ revealError }}</p>
      </div>

      <template #footer>
        <div class="flex justify-end gap-2">
          <UiButton variant="secondary" size="sm" :disabled="revealing" @click="closeReveal">
            {{ revealPlaintext ? text('关闭', 'Close') : text('取消', 'Cancel') }}
          </UiButton>
          <UiButton
            v-if="!revealPlaintext"
            variant="primary"
            size="sm"
            :loading="revealing"
            :disabled="revealing || !canSubmitReveal"
            data-test="reveal-submit-btn"
            @click="submitReveal"
          >
            {{ revealing ? text('解密中…', 'Decrypting…') : text('验证并解密', 'Verify & reveal') }}
          </UiButton>
        </div>
      </template>
    </PortalDialog>

    <PortalKeyUsageDialog :api-key="usageKey" @close="usageKey = null" />
    <PortalDownstreamDrawer
      :open="!!downstreamTarget"
      :api-key="downstreamTarget"
      @close="downstreamTarget = null"
      @saved="onDownstreamSaved"
    />
    <UseKeyModal
      :show="!!useKeyTarget"
      :api-key="useKeyTarget?.key || ''"
      :base-url="apiRoot"
      :platform="useKeyTarget?.group?.platform || null"
      :claude-code-only="useKeyTarget?.group?.claude_code_only || false"
      :allow-messages-dispatch="useKeyTarget?.group?.allow_messages_dispatch || false"
      @close="useKeyTarget = null"
    />

    <PortalDialog :open="pendingCcsKey !== null" :title="t(selectingCodexTransport ? 'keys.ccsClientSelect.transportTitle' : 'keys.ccsClientSelect.title')" @close="closeCcsClient">
      <p v-if="!selectingCodexTransport" class="text-sm text-[var(--atelier-ink-secondary)]">{{ t('keys.ccsClientSelect.description') }}</p>
      <div class="portal-api-ccs-choices mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <button
          v-for="option in ccsClientOptions"
          :key="option.clientType"
          type="button"
          class="flex flex-col items-center justify-center gap-1.5 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-4 text-center transition-colors hover:border-[var(--atelier-ink)] hover:bg-[var(--atelier-hover)]"
          @click="chooseCcsClient(option.clientType)"
        >
          <Icon :name="option.icon" size="md" aria-hidden="true" />
          <strong class="text-sm font-semibold text-[var(--atelier-ink)]">{{ t(`keys.ccsClientSelect.${option.label}`) }}</strong>
          <span class="text-xs text-[var(--atelier-ink-muted)]">{{ t(`keys.ccsClientSelect.${option.label}Desc`) }}</span>
        </button>
      </div>
    </PortalDialog>

    <PortalApiBulkForm
      :open="bulkFormOpen"
      :selected-keys="selectedKeys"
      :groups="groups"
      :groups-loading="groupsLoading"
      :groups-error="groupsError"
      @close="bulkFormOpen = false"
      @updated="onBulkUpdated"
    />

    <PortalDialog :open="!!deleteTarget" :title="text('删除 API Key', 'Delete API key')" @close="closeDelete">
      <p class="text-sm text-[var(--atelier-ink-secondary)]">
        {{ text('删除后，使用此密钥的应用将无法继续请求。', 'Applications using this key will no longer be able to send requests.') }}
      </p>
      <p class="my-4 rounded-lg bg-[var(--atelier-subtle)] px-3 py-2 font-mono text-sm font-medium text-[var(--atelier-ink)]">
        {{ deleteTarget?.name }}
      </p>
      <p v-if="deleteError" class="text-xs text-[var(--atelier-err)]" role="alert">{{ deleteError }}</p>
      <template #footer>
        <div class="flex justify-end gap-2">
          <UiButton variant="secondary" size="sm" :disabled="deleting" @click="closeDelete">
            {{ text('取消', 'Cancel') }}
          </UiButton>
          <UiButton variant="danger" size="sm" :loading="deleting" @click="deleteKey">
            {{ deleting ? text('删除中…', 'Deleting…') : text('确认删除', 'Delete key') }}
          </UiButton>
        </div>
      </template>
    </PortalDialog>

    <PortalQuickstartDrawer
      :open="quickstartOpen"
      :keys="keys"
      :base-url="apiRoot || apiBaseUrl"
      :initial-key-id="lastCreated?.id || null"
      :initial-client="route.query.client === 'codex' ? 'codex' : undefined"
      @close="quickstartOpen = false"
    />

    <PortalDialog :open="docsOpen" :title="text('API 接入指南', 'API quick start')" @close="docsOpen = false">
      <ol class="list-decimal space-y-2.5 pl-5 text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">
        <li>{{ text('点击创建 API Key，在抽屉中选择分组并查看分组倍率。完整模型和价格可在模型与价格页面查看。', 'Create an API key to choose a group and review its multiplier. Open Models & pricing for the full catalog.') }}</li>
        <li>{{ text('创建 API Key，并在需要时设置额度、有效期、IP 限制或路由分组。', 'Create an API key and configure quota, expiry, IP restrictions or routing groups as needed.') }}</li>
        <li>{{ text('使用页面顶部的接口地址和调用示例，以所选分组支持的模型发送请求。', 'Use the base URL and examples to request a model supported by your group.') }}</li>
        <li v-if="!authStore.isSimpleMode">
          <RouterLink to="/usage" class="font-medium text-[var(--atelier-ink)] underline underline-offset-2">
            {{ text('在用量信息中查看请求与费用。', 'Review requests and costs in Usage.') }}
          </RouterLink>
          {{ ' ' }}
          <RouterLink :to="redemptionPath" class="font-medium text-[var(--atelier-ink)] underline underline-offset-2">
            {{ isBranchSite ? text('使用兑换码补充额度。', 'Redeem a code for more balance.') : text('需要补充额度时前往充值。', 'Recharge when you need more balance.') }}
          </RouterLink>
        </li>
      </ol>
      <template #footer>
        <div class="flex justify-end">
          <UiButton variant="primary" size="sm" @click="docsOpen = false; showExamples()">
            {{ text('查看示例', 'View examples') }}
          </UiButton>
        </div>
      </template>
    </PortalDialog>
  </div>
</template>

<script setup lang="ts">
import { isBranchSite, redemptionPath } from '@/hk/branchSite'
import TeamWorkspaceLink from '@/components/portal/teams/TeamWorkspaceLink.vue'
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onClickOutside, useMediaQuery } from '@vueuse/core'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger } from 'reka-ui'
import { UiButton, UiSelect } from '@/ui'
import { Ban, Copy, Ellipsis, Link2, Pencil, Play, Plug, Terminal, Trash2 } from '@lucide/vue'
import Icon from '@/components/icons/Icon.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import PortalMagpieImport from '@/components/portal/PortalMagpieImport.vue'
import PortalApiKeyTable, { keyStatuses } from '@/components/portal/PortalApiKeyTable.vue'
import PortalApiExamples from '@/components/portal/PortalApiExamples.vue'
import PortalApiBulkForm from '@/components/portal/PortalApiBulkForm.vue'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import PortalKeyForm from '@/components/portal/PortalKeyForm.vue'
import PortalQuickstartDrawer from '@/components/portal/PortalQuickstartDrawer.vue'
import KeyFactorVerification from '@/components/keys/KeyFactorVerification.vue'
import { keysAPI } from '@/api/keys'
import { useKeyListState } from '@/composables/useKeyListState'
import { useApiKeyQueue } from '@/composables/useApiKeyQueue'
import { usageAPI, type BatchApiKeyUsageStats } from '@/api/usage'
import { userGroupsAPI } from '@/api/groups'
import { CC_SWITCH_USAGE_SCRIPT, buildCcSwitchImportDeeplink, type CcSwitchClientType } from '@/utils/ccswitchImport'
import { openApiKeySeal } from '@/utils/apikeySeal'
import { hasPlaintextApiKey } from '@/utils/maskApiKey'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { overlayHostKey } from '@/composables/overlayHost'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import PortalDataState from '@/components/portal/PortalDataState.vue'
import PortalKeyUsageDialog from '@/components/portal/PortalKeyUsageDialog.vue'
import PortalDownstreamDrawer from '@/components/portal/PortalDownstreamDrawer.vue'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useRetryCooldown } from '@/composables/useRetryCooldown'
import { userFacingError } from '@/utils/userFacingError'
import { sanitizeUrl } from '@/utils/url'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'
import type { ApiKey, ApiKeyVerificationFactors, ApiKeyVerificationPayload, Group } from '@/types'

const { locale, t } = useI18n()
const text = (zh: string, en: string) => (locale.value.startsWith('zh') ? zh : en)
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const overlayHost = inject(overlayHostKey, ref(null))
const mobile = useMediaQuery(MOBILE_CONTENT_QUERY)
const { copyToClipboard } = useClipboard()
const docUrl = computed(() => sanitizeUrl(appStore.docUrl))
const plazaEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.modelPlaza))

const groups = ref<Group[]>([])
const statusFilterOptions = computed(() => [
  { value: '', label: text('全部状态', 'All statuses') },
  { value: 'active', label: text('已启用', 'Active') },
  { value: 'inactive', label: text('已停用', 'Inactive') },
  { value: 'expired', label: text('已过期', 'Expired') },
  { value: 'quota_exhausted', label: text('额度用尽', 'Quota exhausted') }
])
const groupFilterOptions = computed(() => [
  { value: '', label: text('全部分组', 'All groups') },
  { value: '0', label: text('未绑定分组', 'No group') },
  ...groups.value.map((group) => ({ value: String(group.id), label: group.name }))
])
const pageSizeOptions = [
  { value: 10, label: '10' },
  { value: 20, label: '20' },
  { value: 50, label: '50' }
]
const { remaining: retryRemaining, start: startRetryCooldown } = useRetryCooldown()
const groupsLoading = ref(true)
const groupsError = ref('')
const groupRates = ref<Record<number, number>>({})
const exampleModel = ref('')
const examplesOpen = ref(false)
const creationDisabled = computed(() => groupsLoading.value || !!groupsError.value || !groups.value.length)

const keys = ref<ApiKey[]>([])
const { counts: queueCounts, unavailable: queueUnavailable } = useApiKeyQueue(keys)
const keysLoading = ref(true)
const keysError = ref('')
const userId = () => authStore.user?.id
const {
  appliedKeySearch, keyStatusFilter, keyGroupFilter, keyScopeFilter, moreFiltersOpen,
  keyPage, keyPageSize, keySortBy, keySortOrder
} = useKeyListState(userId)
const keySearch = ref(appliedKeySearch.value)
const extraFilterCount = computed(() => {
  let count = 0
  if (keyScopeFilter.value) count += 1
  if (keySortBy.value !== 'created_at' || keySortOrder.value !== 'desc') count += 1
  if (mobile.value && keyStatusFilter.value) count += 1
  if (mobile.value && keyGroupFilter.value) count += 1
  return count
})
const downstreamTarget = ref<ApiKey | null>(null)
const scopeFilterOptions = computed(() => [
  { value: '', label: text('全部用途', 'All keys') },
  { value: 'downstream', label: text('仅下游对接', 'Downstream only') },
  { value: 'self', label: text('仅自用', 'Self-use only') }
])
const keySortOptions = computed(() => [
  { value: 'created_at', label: text('创建时间', 'Created') },
  { value: 'name', label: text('密钥名称', 'Key name') },
  { value: 'group', label: text('分组', 'Group') },
  { value: 'status', label: text('状态', 'Status') },
  { value: 'last_used_at', label: text('最近使用', 'Last used') },
  { value: 'expires_at', label: text('过期时间', 'Expiry') },
  { value: 'id', label: text('密钥 ID', 'Key ID') }
])
const keyColumns = computed(() => [
  { id: 'group', label: text('分组与路由', 'Group & routing') },
  { id: 'usage', label: text('用量与配额', 'Usage & quota') },
  { id: 'concurrency', label: text('并发', 'Concurrency') },
  { id: 'status', label: text('状态', 'Status') },
  { id: 'dates', label: text('最近使用 / 过期', 'Last used / expiry') }
])
const columnSettings = ref<HTMLDetailsElement | null>(null)
const columnStorageKey = computed(() => authStore.user?.id == null ? '' : `portal.keys.hidden-columns.${authStore.user.id}`)
const hiddenKeyColumns = ref<string[]>([])
watch(columnStorageKey, (key) => {
  hiddenKeyColumns.value = []
  if (!key) return
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
    if (Array.isArray(saved)) {
      hiddenKeyColumns.value = keyColumns.value.filter((column) => saved.includes(column.id)).map((column) => column.id)
    }
  } catch {
    return
  }
}, { immediate: true })
onClickOutside(columnSettings, () => closeColumnSettings())

function closeColumnSettings(restoreFocus = false) {
  if (!columnSettings.value?.open) return
  columnSettings.value.open = false
  if (restoreFocus) columnSettings.value.querySelector('summary')?.focus()
}

function setKeyColumnVisible(column: string, visible: boolean) {
  hiddenKeyColumns.value = visible
    ? hiddenKeyColumns.value.filter((id) => id !== column)
    : [...hiddenKeyColumns.value, column]
  if (!columnStorageKey.value) return
  try {
    localStorage.setItem(columnStorageKey.value, JSON.stringify(hiddenKeyColumns.value))
  } catch {
    return
  }
}

const keyTotal = ref(0)
const keysKnown = ref(false)
const keyPages = computed(() => Math.max(1, Math.ceil(keyTotal.value / keyPageSize.value)))
const rangeStart = computed(() => (keyTotal.value === 0 ? 0 : (keyPage.value - 1) * keyPageSize.value + 1))
const rangeEnd = computed(() => Math.min(keyPage.value * keyPageSize.value, keyTotal.value))
const pageList = computed(() => {
  const pages = new Set([1, keyPages.value, keyPage.value - 1, keyPage.value, keyPage.value + 1].filter((page) => page >= 1 && page <= keyPages.value))
  return [...pages].sort((left, right) => left - right)
})
function pageSeparated(index: number) {
  const previous = pageList.value[index - 1]
  const current = pageList.value[index]
  return previous != null && current != null && current - previous > 1
}
const usageStats = ref<Record<string, BatchApiKeyUsageStats>>({})
const usageKey = ref<ApiKey | null>(null)
const usageLoading = ref(false)
const usageError = ref('')
const { apiRoot, openAIBase: apiBaseUrl } = usePatrickApiBase()
const hideCcsImport = computed(() => !!appStore.cachedPublicSettings?.hide_ccs_import_button)
const useKeyTarget = ref<ApiKey | null>(null)
const pendingCcsKey = ref<ApiKey | null>(null)
const selectingCodexTransport = computed(() => pendingCcsKey.value?.group?.platform === 'openai')
const ccsClientOptions = computed(() => {
  if (selectingCodexTransport.value) {
    return [
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'codex-websocket', icon: 'terminal', label: 'codexWebSocket' }
    ] as const
  }
  if (pendingCcsKey.value?.group?.platform === 'composite') {
    // Composite Responses WebSocket only reaches OpenAI/Grok targets, so Codex
    // is imported over HTTP (same as the composite Codex config in UseKeyModal).
    return [
      { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
    ] as const
  }
  return [
    { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
    { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
  ] as const
})
const hasKeyFilters = computed(() => !!(appliedKeySearch.value || keyStatusFilter.value || keyGroupFilter.value || keyScopeFilter.value))
const busyKeyIds = ref(new Set<number>())
const bulkMode = ref(false)
const bulkFormOpen = ref(false)
const selectedKeyIds = ref<number[]>([])
const pageStatus = computed(() => Object.entries(keyStatuses(text))
  .map(([status, item]) => ({ ...item, count: keys.value.filter(key => key.status === status).length }))
  .filter(item => item.count > 0))
const selectedKeys = computed(() => keys.value.filter((key) => selectedKeyIds.value.includes(key.id)))
const allPageKeysSelected = computed(() => keys.value.length > 0 && selectedKeys.value.length === keys.value.length)
const somePageKeysSelected = computed(() => selectedKeys.value.length > 0 && !allPageKeysSelected.value)
const actionError = ref('')
const keyFormOpen = ref(false)
const editingKey = ref<ApiKey | null>(null)
const formGroupId = ref<number | undefined>()
const lastCreated = ref<ApiKey | null>(null)
const deleteTarget = ref<ApiKey | null>(null)
const deleteError = ref('')
const deleting = ref(false)
const docsOpen = ref(false)
const quickstartOpen = ref(route.query.quickstart === '1')
watch(
  () => route.query.quickstart,
  (val) => {
    if (val === '1') quickstartOpen.value = true
  }
)
let consumingCreate = false

let disposed = false
let groupRequest = 0
let keyRequest = 0
let keyController: AbortController | undefined
let queryChanged = true
let usageFreshUntil = 0
let usageFreshKeyIds = ''
watch(
  [keyPage, keyPageSize, appliedKeySearch, keyStatusFilter, keyGroupFilter, keyScopeFilter, keySortBy, keySortOrder],
  () => { queryChanged = true },
  { flush: 'sync' }
)

function errorMessage(error: unknown, fallback: string) {
  startRetryCooldown(error)
  return userFacingError(error, locale.value, fallback)
}
async function loadGroups() {
  const request = ++groupRequest
  groupsLoading.value = true
  groupsError.value = ''
  try {
    const [result, rates] = await Promise.all([userGroupsAPI.getAvailable(), userGroupsAPI.getUserGroupRates()])
    if (!disposed && request === groupRequest) {
      groups.value = result
      groupRates.value = rates
    }
  } catch (error) {
    if (!disposed && request === groupRequest) groupsError.value = errorMessage(error, text('无法读取可绑定分组，请重试。', 'Could not load available groups. Please retry.'))
  } finally {
    if (!disposed && request === groupRequest) groupsLoading.value = false
  }
}
// Explicit refresh, retries and writes always bypass the current list.
function loadKeys() {
  usageFreshUntil = 0
  return requestKeys()
}
function loadChangedQuery() {
  if (!queryChanged && !keysError.value) return
  clearSelection()
  void requestKeys()
}
async function requestKeys() {
  queryChanged = false
  const request = ++keyRequest
  keyController?.abort()
  const controller = new AbortController()
  keyController = controller
  usageLoading.value = false
  usageError.value = ''
  keysLoading.value = true
  keysError.value = ''
  try {
    const result = await keysAPI.list(
      keyPage.value,
      keyPageSize.value,
      {
        search: appliedKeySearch.value || undefined,
        status: keyStatusFilter.value || undefined,
        group_id: keyGroupFilter.value || undefined,
        key_scope: (keyScopeFilter.value || undefined) as 'all' | 'downstream' | 'self' | undefined,
        sort_by: keySortBy.value,
        sort_order: keySortOrder.value
      },
      { signal: controller.signal }
    )
    if (disposed || request !== keyRequest) return
    keys.value = result.items || []
    selectedKeyIds.value = selectedKeyIds.value.filter((id) => keys.value.some((key) => key.id === id))
    keyTotal.value = result.total || 0
    keysKnown.value = true
    if (keyPage.value > keyPages.value) {
      clearSelection()
      keyPage.value = keyPages.value
      await loadKeys()
      return
    }
    const ids = keys.value.map((key) => key.id)
    const usageKeyIds = ids.join(',')
    if (ids.length && Date.now() < usageFreshUntil && usageKeyIds === usageFreshKeyIds) return
    void loadUsage(ids, controller.signal, request)
  } catch (error) {
    if (!disposed && request === keyRequest) keysError.value = errorMessage(error, text('密钥加载失败，请重试。', 'Could not load API keys. Please retry.'))
  } finally {
    if (!disposed && request === keyRequest) keysLoading.value = false
  }
}
async function loadUsage(ids: number[], signal: AbortSignal, request: number) {
  usageStats.value = {}
  usageFreshUntil = 0
  if (!ids.length) {
    usageError.value = ''
    usageLoading.value = false
    return
  }
  usageLoading.value = true
  usageError.value = ''
  try {
    const usageResponse = await usageAPI.getDashboardApiKeysUsage(ids, { signal })
    if (disposed || request !== keyRequest) return
    usageStats.value = usageResponse.stats || {}
    usageFreshKeyIds = ids.join(',')
    usageFreshUntil = Date.now() + 15_000
  } catch (cause) {
    if (signal.aborted || disposed || request !== keyRequest) return
    usageError.value = errorMessage(cause, text('用量加载失败，请重试。', 'Usage could not be refreshed. Please retry.'))
  } finally {
    if (!disposed && request === keyRequest) usageLoading.value = false
  }
}
function retryUsage() {
  usageFreshUntil = 0
  if (keyController && !usageLoading.value && retryRemaining.value <= 0) {
    void loadUsage(keys.value.map((key) => key.id), keyController.signal, keyRequest)
  }
}
function refreshPage() {
  void loadGroups()
  void loadKeys()
}
async function copyAssistantSetup() {
  const prompt = text(
    '请帮我为当前项目配置 OpenAI 兼容接口。密钥从本地环境变量读取，由我填写。请保留已有模型设置，避免输出或提交真实密钥。',
    'Configure this project for the OpenAI-compatible API. Read the key from my local environment. I will set it myself. Keep the current model settings and never print or commit secrets.'
  )
  await copyToClipboard(
    `${prompt}\nOPENAI_BASE_URL=${apiBaseUrl.value}\nOPENAI_API_KEY=YOUR_API_KEY`,
    text('已复制接入说明，仅含密钥占位符', 'Setup copied with a placeholder key')
  )
}
async function copyEndpoint() {
  if (apiBaseUrl.value) await copyToClipboard(apiBaseUrl.value)
}
function openUseKey(key: ApiKey) {
  const plaintext = hasPlaintextApiKey(key.key) ? key.key : lastCreated.value?.id === key.id ? lastCreated.value.key : ''
  useKeyTarget.value = { ...key, key: plaintext }
}
function importToCcs(key: ApiKey) {
  if (!hasPlaintextApiKey(key.key)) return
  const platform = key.group?.platform || 'anthropic'
  if (platform === 'antigravity' || platform === 'openai' || platform === 'composite') {
    pendingCcsKey.value = key
    return
  }
  executeCcsImport(key, platform === 'gemini' ? 'gemini' : 'claude')
}
function executeCcsImport(key: ApiKey, clientType: CcSwitchClientType) {
  const providerName = (appStore.cachedPublicSettings?.site_name || appStore.siteName || 'sub2api').trim() || 'sub2api'
  const deeplink = buildCcSwitchImportDeeplink({
    baseUrl: apiRoot.value || window.location.origin,
    platform: key.group?.platform || 'anthropic',
    clientType,
    providerName,
    apiKey: key.key,
    usageScript: CC_SWITCH_USAGE_SCRIPT
  })
  try {
    window.open(deeplink, '_self')
    window.setTimeout(() => {
      if (!disposed && document.hasFocus()) appStore.showError(t('keys.ccSwitchNotInstalled'))
    }, 100)
  } catch {
    appStore.showError(t('keys.ccSwitchNotInstalled'))
  }
}
function chooseCcsClient(clientType: CcSwitchClientType) {
  if (pendingCcsKey.value) executeCcsImport(pendingCcsKey.value, clientType)
  closeCcsClient()
}
function closeCcsClient() {
  pendingCcsKey.value = null
}
function applyKeyFilters() {
  appliedKeySearch.value = keySearch.value.trim()
  keyPage.value = 1
  loadChangedQuery()
}
function setKeySort(field: string, direction: 'asc' | 'desc' = ['name', 'group', 'status'].includes(field) ? 'asc' : 'desc') {
  if (!keySortOptions.value.some((option) => option.value === field)) return
  if (field === keySortBy.value && direction === keySortOrder.value) return
  keySortBy.value = field
  keySortOrder.value = direction
  keyPage.value = 1
  loadChangedQuery()
}
function sortKeyColumn(field: string) {
  setKeySort(field, field === keySortBy.value ? (keySortOrder.value === 'asc' ? 'desc' : 'asc') : undefined)
}
function openMagpie(id: number) {
  if (Number.isSafeInteger(id) && id > 0) void router.push({ path: '/connect/magpie', query: { keyId: String(id) } })
}
function keyMenuItems(key: ApiKey) {
  const disabled = busyKeyIds.value.has(key.id)
  return [
    { id: 'magpie-key', icon: Plug, label: text('用 Magpie 接入', 'Connect with Magpie'), disabled, run: () => openMagpie(key.id) },
    { id: 'downstream-key', icon: Link2, label: text('下游对接设置', 'Downstream settings'), disabled, run: () => openDownstream(key) },
    ...(key.downstream_enabled && key.downstream_slug ? [
      { id: 'copy-downstream', icon: Copy, label: text('复制下游链接', 'Copy downstream link'), disabled: false, run: () => void copyDownstreamUrl(key) }
    ] : []),
    ...(!hideCcsImport.value && hasPlaintextApiKey(key.key) ? [
      { id: 'import-ccs', icon: Terminal, label: text('导入到 CCS', 'Import to CCS'), disabled, run: () => importToCcs(key) }
    ] : []),
    { id: 'toggle-key', icon: key.status === 'active' ? Ban : Play, label: key.status === 'active' ? text('禁用密钥', 'Disable key') : text('启用密钥', 'Enable key'), disabled, run: () => void toggleKey(key) },
    { id: 'edit-key', icon: Pencil, label: text('编辑密钥', 'Edit key'), disabled, run: () => openEdit(key) },
    { id: 'delete-key', icon: Trash2, label: text('删除密钥', 'Delete key'), disabled, run: () => confirmDelete(key) }
  ]
}
function resetKeyFilters() {
  keySearch.value = ''
  keyStatusFilter.value = ''
  keyGroupFilter.value = ''
  keyScopeFilter.value = ''
  applyKeyFilters()
}
function goToPage(page: number) {
  if (page < 1 || page > keyPages.value || page === keyPage.value || keysLoading.value) return
  keyPage.value = page
  loadChangedQuery()
}
function changePageSize() {
  keyPage.value = 1
  loadChangedQuery()
}
function clearSelection() { selectedKeyIds.value = [] }
function toggleBulkMode() {
  bulkMode.value = !bulkMode.value
  clearSelection()
}
function selectKey(id: number, checked: boolean) {
  if (!bulkMode.value || keysLoading.value || keysError.value || busyKeyIds.value.has(id) || !keys.value.some((key) => key.id === id)) return
  selectedKeyIds.value = checked ? [...new Set([...selectedKeyIds.value, id])] : selectedKeyIds.value.filter((selected) => selected !== id)
}
function selectPageKeys(checked: boolean) {
  if (!bulkMode.value || keysLoading.value || keysError.value || busyKeyIds.value.size) return
  selectedKeyIds.value = checked ? keys.value.map((key) => key.id) : []
}
function onBulkUpdated(succeededIds: number[]) {
  const succeeded = new Set(succeededIds)
  selectedKeyIds.value = selectedKeyIds.value.filter((id) => !succeeded.has(id))
  void loadKeys()
}
function openCreate(groupId?: number) {
  if (creationDisabled.value) return
  editingKey.value = null
  formGroupId.value = groupId != null && groups.value.some((group) => group.id === groupId) ? groupId : undefined
  keyFormOpen.value = true
}
function openEdit(key: ApiKey) {
  if (groupsLoading.value || groupsError.value) {
    actionError.value = text('请先重试加载可绑定分组，再编辑密钥。', 'Load available groups before editing a key.')
    return
  }
  actionError.value = ''
  editingKey.value = key
  formGroupId.value = undefined
  keyFormOpen.value = true
}
function closeKeyForm() {
  keyFormOpen.value = false
  editingKey.value = null
}
async function onKeySaved(key: ApiKey) {
  clearSelection()
  const created = !editingKey.value
  if (created) {
    lastCreated.value = key
    keySearch.value = ''
    appliedKeySearch.value = ''
    keyStatusFilter.value = ''
    keyGroupFilter.value = ''
    keyScopeFilter.value = ''
    keyPage.value = 1
    // Keep drawer open on creation if full key is returned so user sees the Creation Success state
    if (!key?.key) {
      keyFormOpen.value = false
      editingKey.value = null
    }
  } else {
    keyFormOpen.value = false
    editingKey.value = null
  }
  appStore.showSuccess(created ? text('API Key 已创建', 'API key created') : text('API Key 已保存', 'API key saved'))
  await loadKeys()
}
async function copyKey(key: ApiKey) {
  if (hasPlaintextApiKey(key.key)) await copyToClipboard(key.key)
}

const revealTarget = ref<ApiKey | null>(null)
const revealFactors = ref<ApiKeyVerificationFactors | null>(null)
const revealVerifyPayload = ref<ApiKeyVerificationPayload | null>(null)
const revealVerifyRef = ref<InstanceType<typeof KeyFactorVerification> | null>(null)
const revealDecryptPassword = ref('')
const revealPlaintext = ref('')
const revealError = ref('')
const revealing = ref(false)
const canSubmitReveal = computed(() => {
  if (!revealVerifyPayload.value) return false
  if (revealVerifyPayload.value.method === 'password') return Boolean(revealVerifyPayload.value.password)
  return Boolean(revealDecryptPassword.value)
})

async function openReveal(key: ApiKey) {
  revealTarget.value = key
  const target = revealTarget.value
  revealFactors.value = null
  revealPlaintext.value = ''
  revealError.value = ''
  revealDecryptPassword.value = ''
  revealVerifyPayload.value = null
  revealVerifyRef.value?.reset()
  try {
    const factors = await keysAPI.getVerificationFactors()
    if (revealTarget.value === target) revealFactors.value = factors
  } catch (err) {
    if (revealTarget.value !== target) return
    revealError.value = errorMessage(err, text('无法读取验证方式，请重试。', 'Could not load verification methods.'))
  }
}

function closeReveal() {
  if (revealing.value) return
  revealTarget.value = null
  revealPlaintext.value = ''
  revealDecryptPassword.value = ''
  revealVerifyPayload.value = null
  revealFactors.value = null
  revealError.value = ''
}

async function submitReveal() {
  if (!revealTarget.value || !revealVerifyPayload.value || revealing.value) return
  const target = revealTarget.value
  const decryptPassword =
    revealVerifyPayload.value.method === 'password'
      ? revealVerifyPayload.value.password || ''
      : revealDecryptPassword.value
  if (!decryptPassword) {
    revealError.value = text('请输入登录密码以在本地解密密文。', 'Enter your login password to decrypt locally.')
    return
  }
  revealing.value = true
  revealError.value = ''
  try {
    const grant = await keysAPI.authorizeReveal(revealTarget.value.id, revealVerifyPayload.value)
    if (revealTarget.value !== target) return
    const seal = await keysAPI.getSecretSeal(target.id, grant.grant)
    const plaintext = await openApiKeySeal(seal, decryptPassword)
    if (revealTarget.value !== target) return
    revealPlaintext.value = plaintext
    revealDecryptPassword.value = ''
  } catch (err) {
    if (revealTarget.value !== target) return
    revealError.value = errorMessage(
      err,
      text('解密失败：请检查身份验证信息或登录密码是否正确。', 'Failed to reveal key. Check your verification details and login password.')
    )
  } finally {
    if (revealTarget.value === target) revealing.value = false
  }
}

async function copyRevealedKey() {
  if (revealPlaintext.value) {
    await copyToClipboard(revealPlaintext.value, text('已复制密钥明文', 'API key copied'))
  }
}
function openDownstream(key: ApiKey) {
  downstreamTarget.value = key
}
async function copyDownstreamUrl(key: ApiKey) {
  if (!key.downstream_slug || typeof window === 'undefined') return
  await copyToClipboard(
    `${window.location.origin}/d/${encodeURIComponent(key.downstream_slug)}`,
    text('已复制下游专属链接', 'Downstream link copied'),
  )
}
async function onDownstreamSaved(updated: ApiKey) {
  downstreamTarget.value = updated
  appStore.showSuccess(text('下游对接设置已更新', 'Downstream settings updated'))
  await loadKeys()
}
async function toggleKey(key: ApiKey) {
  if (busyKeyIds.value.has(key.id)) return
  busyKeyIds.value.add(key.id)
  actionError.value = ''
  try {
    await keysAPI.toggleStatus(key.id, key.status === 'active' ? 'inactive' : 'active')
    if (disposed) return
    appStore.showSuccess(text('密钥状态已更新', 'Key status updated'))
    await loadKeys()
  } catch (error) {
    if (!disposed) actionError.value = errorMessage(error, text('密钥状态更新失败，请重试。', 'Could not update this key. Please retry.'))
  } finally {
    busyKeyIds.value.delete(key.id)
  }
}
function confirmDelete(key: ApiKey) {
  deleteError.value = ''
  deleteTarget.value = key
}
function closeDelete() { if (!deleting.value) deleteTarget.value = null }
async function deleteKey() {
  if (!deleteTarget.value || deleting.value) return
  deleting.value = true
  deleteError.value = ''
  const id = deleteTarget.value.id
  try {
    await keysAPI.delete(id)
    if (disposed) return
    deleteTarget.value = null
    if (lastCreated.value?.id === id) lastCreated.value = null
    if (useKeyTarget.value?.id === id) useKeyTarget.value = null
    if (pendingCcsKey.value?.id === id) closeCcsClient()
    appStore.showSuccess(text('API Key 已删除', 'API key deleted'))
    await loadKeys()
  } catch (error) {
    if (!disposed) deleteError.value = errorMessage(error, text('删除失败，请重试。', 'Could not delete this key. Please retry.'))
  } finally {
    deleting.value = false
  }
}
function scrollTo(id: string) {
  void nextTick(() => document.getElementById(id)?.scrollIntoView({ block: 'start', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' }))
}
function showExamples() {
  examplesOpen.value = true
  scrollTo('portal-api-examples')
}

watch(
  () => route.query.model,
  (value) => {
    const model = typeof value === 'string' ? value : Array.isArray(value) ? value[0] || '' : ''
    if (model && plazaEnabled.value) void router.replace({ path: '/model-plaza', query: { embedded: '1', model } })
  },
  { immediate: true }
)
watch(
  [() => route.query.create, groupsLoading, groupsError],
  async ([create, loading, error]) => {
    if (create !== '1' || loading || error || consumingCreate || disposed) return
    consumingCreate = true
    if (!creationDisabled.value) openCreate()
    else actionError.value = text('当前账户没有可绑定分组，暂时无法创建 API Key。', 'Your account has no available group for creating an API key.')
    const query = { ...route.query }
    delete query.create
    try { await router.replace({ path: route.path, query, hash: route.hash }) } finally { consumingCreate = false }
  },
  { immediate: true }
)
watch(
  () => route.query.guide,
  (value) => {
    if (value !== '1') return
    docsOpen.value = true
    const query = { ...route.query }
    delete query.guide
    void router.replace({ path: route.path, query, hash: route.hash })
  },
  { immediate: true }
)
watch(
  () => route.query.revealKey,
  async (value) => {
    const owner = userId()
    if (value === undefined) return
    const path = route.path
    const id = typeof value === 'string' && /^[1-9]\d*$/.test(value) ? Number(value) : 0
    let key: ApiKey | undefined
    if (Number.isSafeInteger(id) && id > 0) {
      try {
        key = await keysAPI.getById(id)
      } catch {
        key = undefined
      }
    } else {
      await nextTick()
    }
    if (disposed || owner !== userId() || path !== route.path || value !== route.query.revealKey) return
    const query = { ...route.query }
    delete query.revealKey
    await router.replace({ path, query, hash: route.hash })
    if (disposed || owner !== userId() || path !== route.path || route.query.revealKey !== undefined) return
    if (key?.id === id && key.status === 'active' && key.has_sealed_secret) {
      void openReveal(key)
    } else {
      actionError.value = text('无法打开此密钥。请选择仍在使用且已封存的个人密钥。', 'Choose an active, sealed personal key to reveal.')
    }
  },
  { immediate: true }
)
watch(userId, (id) => {
  keySearch.value = appliedKeySearch.value
  keys.value = []
  keysKnown.value = false
  keyTotal.value = 0
  groups.value = []
  groupRates.value = {}
  usageStats.value = {}
  clearSelection()
  bulkMode.value = bulkFormOpen.value = quickstartOpen.value = false
  lastCreated.value = useKeyTarget.value = usageKey.value = downstreamTarget.value = deleteTarget.value = null
  actionError.value = ''
  closeKeyForm()
  closeCcsClient()
  revealing.value = false
  closeReveal()
  if (id == null) {
    groupRequest++
    keyRequest++
    keyController?.abort()
    return
  }
  refreshPage()
}, { flush: 'sync' })
onMounted(() => { if (userId() != null) refreshPage() })
onBeforeUnmount(() => {
  disposed = true
  revealPlaintext.value = ''
  revealDecryptPassword.value = ''
  revealVerifyPayload.value = null
  lastCreated.value = null
  keyController?.abort()
})
</script>

<style scoped>
.api-workspace .desk-heading { font-size: 24px; }
.portal-api-count {
  padding: 2px 9px;
  border-radius: 999px;
  background: var(--atelier-subtle);
  color: var(--atelier-ink-secondary);
  font-size: 14px;
  font-weight: 600;
}
#api-quick-start { padding: 10px 14px; }
#portal-api-keys { padding: 14px; }
.portal-api-endpoint {
  padding-inline: 10px 2px;
  background: var(--atelier-header-band);
  border: 1px solid var(--atelier-border);
  border-radius: var(--radius-control);
}
.page-status {
  margin-inline-start: 8px;
  border-inline-start: 1px solid var(--atelier-border);
  padding-inline-start: 16px;
  color: var(--atelier-ink-muted);
  font-size: 13px;
}

.portal-api-endpoint { font-size: 13px; }
.key-tools [aria-pressed='true'],
.portal-api-filters [aria-expanded='true'] {
  background: var(--atelier-subtle);
  color: var(--atelier-ink);
}

.key-tools .atelier-btn,
.portal-api-filters :deep([role='combobox']),
.portal-api-pagination :deep([role='combobox']) {
  height: 36px;
  min-height: 36px;
}

.key-tools .atelier-btn-ghost,
.key-row-actions .atelier-btn {
  padding-inline: 8px;
}

.portal-api-filters summary:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}

.key-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  justify-content: flex-end;
  white-space: nowrap;
}
.key-row-actions.w-full { justify-content: space-between; border-top: 1px solid var(--atelier-border); padding-top: 10px; }
.key-row-actions .atelier-btn { min-height: 32px; color: var(--atelier-ink-secondary); }
.key-row-actions .key-connect { font-weight: 600; color: var(--atelier-accent-text); }
.key-row-actions [data-test='key-more'] { width: 32px; padding: 0; }
.key-row-actions .key-more-label { display: none; }
.key-row-actions [aria-expanded='true'] { background: var(--atelier-subtle); }
.api-workspace :deep(.portal-api-table-region) { scrollbar-gutter: stable; }
.api-workspace :deep(.portal-api-table .key-usage dl) { max-width: 13rem; }
.api-workspace :deep(.portal-api-table .key-usage dd) { white-space: nowrap; }
.api-workspace :deep([data-status]) {
  background: var(--atelier-header-band);
  padding: 3px 8px;
  border-radius: 999px;
  font-size: 12px;
}
.api-workspace :deep([data-status='active']) { background: var(--atelier-ok-bg); }
.api-workspace :deep([data-status='expired']) { background: var(--atelier-warn-bg); }

.api-workspace :deep(.portal-api-table),
.api-workspace :deep(.portal-api-cards) {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

.api-workspace :deep(.portal-api-table thead th) {
  background: var(--atelier-header-band);
  border-bottom: 1px solid var(--atelier-border);
  padding: 8px;
  color: var(--atelier-ink-muted);
}

.api-workspace :deep(.portal-api-table thead th),
.api-workspace :deep(.portal-api-table th button) {
  font-size: 12px;
  font-weight: 500;
}

.api-workspace :deep(.portal-api-table tbody td) {
  padding-inline: 8px;
  vertical-align: middle;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

.api-workspace :deep(.portal-api-table tr > :first-child) { padding-left: 12px; }
.api-workspace :deep(.portal-api-table tr > :last-child) { padding-right: 12px; }

.api-workspace :deep(.portal-api-table td > div:has(> code)),
.api-workspace :deep(.portal-api-cards article > div:has(> code)) {
  border: 0;
  background: transparent;
  padding: 0;
}

.api-workspace :deep(.portal-api-table td > div:has(> code)) {
  margin-top: 0;
  max-width: 100%;
  flex-wrap: wrap;
}

.api-workspace :deep(.portal-api-table code),
.api-workspace :deep(.portal-api-cards code) {
  color: var(--atelier-ink-secondary);
  font-size: 12px;
}

.api-workspace :deep(.portal-api-table code ~ button) {
  min-width: 24px;
  min-height: 24px;
}

.api-workspace :deep([data-test='edit-group']) {
  border: 0;
  font-size: 14px;
}

.api-workspace :deep(.portal-api-table [data-test='edit-group']) {
  display: inline-grid;
  grid-template-columns: auto minmax(0, 1fr);
  max-width: min(100%, 15rem);
}

.api-workspace :deep([data-test='edit-group'] > span[title]) {
  font-size: 14px;
  overflow-wrap: anywhere;
}

.api-workspace :deep([data-test='edit-group'] > .tabular-nums) {
  grid-column: 2;
  justify-self: start;
  padding: 0 5px;
  background: var(--atelier-subtle);
  font-size: 12px;
}

.rates-unavailable :deep(.route-rate),
.rates-unavailable :deep([data-test='edit-group'] > .tabular-nums),
.rates-unavailable :deep(.portal-api-cards [data-test='edit-group'] .whitespace-normal ~ span) {
  display: none;
}

.api-workspace :deep(.portal-api-table dd) { font-size: 13px; }
.api-workspace :deep(.portal-api-cards dd) { font-variant-numeric: tabular-nums; }

.api-workspace :deep(.portal-api-table td.tabular-nums > div + div),
.api-workspace :deep(.portal-api-waiting) {
  font-size: 12px;
  margin-top: 4px;
}

.api-workspace :deep(.portal-api-cards article[data-selected='true']) {
  background: var(--atelier-selected-row);
}

.api-workspace :deep(.portal-api-cards [data-test='edit-group']),
.api-workspace :deep(.portal-api-cards [data-test='edit-group'] > span.inline-flex) {
  background: transparent;
  padding: 0;
  color: var(--atelier-ink);
  font-size: 14px;
}

@media (max-width: 767px) {
  .api-workspace :deep(.portal-api-cards article > * + *) { margin-top: 4px; }
  .key-tools { gap: 0; }
  #api-quick-start { padding: 10px; }
  #portal-api-keys { padding: 0; background: transparent; border: 0; box-shadow: none; }
  .portal-api-endpoint { flex: 1 1 100%; }
  #api-quick-start .key-tools {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  #api-quick-start .key-tools .atelier-btn {
    padding-inline: 2px;
    gap: 4px;
    font-size: 13px;
  }
  .api-workspace .portal-api-count { font-size: 16px; }
  .api-workspace .desk-section { padding-block: 8px; }
  .portal-api-filters + #portal-api-key-results { margin-top: 8px; }
  .api-workspace > header .key-tools .atelier-btn { padding-inline: 6px; }
  .api-workspace :deep(.portal-api-cards [data-test='edit-group'] > span.inline-flex) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: baseline;
  }
  .api-workspace :deep(.portal-api-cards [data-test='edit-group'] .whitespace-normal ~ span) {
    justify-self: start;
  }
  .key-row-actions .atelier-btn { min-height: 40px; flex: 1; padding-inline: 4px; }
  .key-row-actions [data-test='key-more'] { width: auto; gap: 4px; padding-inline: 8px; }
  .key-row-actions .key-more-label { display: inline; }
  .portal-api-filter-bar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
  }
  .portal-api-filter-bar > :first-child {
    grid-column: 1 / -1;
    width: 100%;
    min-width: 0;
    max-width: none;
  }
  .portal-api-filter-bar > :first-child > :first-child { min-width: 0; }
  .portal-api-filter-bar > :last-child {
    grid-column: 1 / -1;
    justify-content: flex-end;
    margin-inline-start: 0;
  }
  .portal-api-pagination { justify-content: center; }
}
</style>
