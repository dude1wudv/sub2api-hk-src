<template>
  <div class="min-h-screen bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
    <header class="border-b border-slate-200 bg-white/90 backdrop-blur-xs dark:border-slate-800 dark:bg-slate-900/90">
      <div class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-6">
        <div class="flex min-w-0 flex-wrap items-center gap-3">
          <span class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900">
            <Icon name="chartBar" size="xs" aria-hidden="true" />
          </span>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h1 class="truncate text-base font-semibold tracking-tight text-slate-900 dark:text-slate-100">
                {{ title }}
              </h1>
              <span
                v-if="summary"
                class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
                :class="summary.status === 'quota_exhausted'
                  ? 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300'
                  : 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'"
              >
                {{ summary.status === 'quota_exhausted' ? copy('额度已用尽', 'Quota exhausted') : copy('正常', 'Active') }}
              </span>
            </div>
            <div class="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-slate-500 dark:text-slate-400">
              <code v-if="summary?.key_hint" class="font-mono">{{ summary.key_hint }}</code>
              <span v-if="summary?.downstream_since">{{ copy('统计自', 'Since') }} {{ formatDateTime(summary.downstream_since) }}</span>
              <span v-if="summary?.expires_at">{{ copy('到期时间', 'Expires') }} {{ formatDateTime(summary.expires_at) }}</span>
            </div>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
            :disabled="summaryLoading || analyticsLoading || rowsLoading"
            @click="refreshAll"
          >
            <Icon name="refresh" size="xs" aria-hidden="true" />
            <span>{{ copy('刷新', 'Refresh') }}</span>
          </button>
          <button
            type="button"
            class="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
            @click="emit('toggle-locale')"
          >
            {{ zh ? 'EN' : '中文' }}
          </button>
          <button
            type="button"
            class="rounded-lg border border-slate-200 p-1.5 text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
            :aria-label="copy('切换深浅色主题', 'Toggle theme')"
            @click="emit('toggle-theme')"
          >
            <Icon :name="dark ? 'sun' : 'moon'" size="xs" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
            @click="emit('logout')"
          >
            {{ copy('退出登录', 'Sign out') }}
          </button>
        </div>
      </div>
    </header>

    <main class="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6">
      <!-- Quota Exhausted Alert Banner -->
      <div
        v-if="summary?.status === 'quota_exhausted'"
        role="alert"
        data-testid="quota-exhausted-banner"
        class="rounded-2xl border border-rose-300 bg-rose-50 px-4 py-3.5 text-sm text-rose-800 dark:border-rose-900/70 dark:bg-rose-950/50 dark:text-rose-200"
      >
        <p class="font-semibold">
          {{ copy('当前密钥额度已用尽', 'API key quota exhausted') }}
          <span v-if="!summary.quota.unlimited" class="ml-1 font-mono">
            ({{ money(summary.quota.used, 2) }} / {{ money(summary.quota.limit, 2) }})
          </span>
        </p>
        <p class="mt-1 text-xs text-rose-700 dark:text-rose-300">
          {{ copy('您仍可查看下方历史账单、用量统计与请求明细，如需继续调用请联系密钥提供方续费或重置额度。', 'You can still inspect historical bills and request details below. Contact your key provider to top up or reset quota.') }}
        </p>
      </div>

      <p v-if="pageError" role="alert" class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/40 dark:text-rose-300">
        {{ pageError }}
      </p>

      <!-- Quota & Rate Limit Strip -->
      <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div class="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-900">
          <div class="flex items-center justify-between text-xs text-slate-500 dark:text-slate-400">
            <span>{{ copy('总额度', 'Total quota') }}</span>
            <span>{{ summary?.quota.unlimited ? copy('不限额', 'Unlimited') : `${quotaPercent.toFixed(1)}%` }}</span>
          </div>
          <div class="mt-2 font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
            <template v-if="summary">
              {{ summary.quota.unlimited ? money(summary.quota.used, 4) : `${money(summary.quota.used, 2)} / ${money(summary.quota.limit, 2)}` }}
            </template>
            <template v-else>—</template>
          </div>
          <div v-if="summary && !summary.quota.unlimited" class="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
            <div class="h-full rounded-full transition-all" :class="quotaPercent >= 100 ? 'bg-rose-500' : 'bg-slate-900 dark:bg-slate-200'" :style="{ width: `${Math.min(100, quotaPercent)}%` }" />
          </div>
          <p v-if="summary && !summary.quota.unlimited" class="mt-1.5 text-xs text-slate-500 dark:text-slate-400">
            {{ copy('剩余', 'Remaining') }}: <span class="font-mono">{{ money(summary.quota.remaining, 2) }}</span>
          </p>
        </div>

        <div
          v-for="win in summary?.rate_limits || []"
          :key="win.window"
          class="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-900"
        >
          <div class="flex items-center justify-between text-xs text-slate-500 dark:text-slate-400">
            <span>{{ windowLabel(win.window) }}</span>
            <span>{{ win.limit > 0 ? `${Math.min(100, (win.used / win.limit) * 100).toFixed(1)}%` : '0%' }}</span>
          </div>
          <div class="mt-2 font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
            {{ money(win.used, 2) }} / {{ money(win.limit, 2) }}
          </div>
          <div class="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
            <div class="h-full rounded-full bg-indigo-600 transition-all dark:bg-indigo-400" :style="{ width: `${Math.min(100, win.limit > 0 ? (win.used / win.limit) * 100 : 0)}%` }" />
          </div>
          <p class="mt-1.5 text-xs text-slate-500 dark:text-slate-400">
            {{ win.reset_at ? `${copy('重置于', 'Resets')} ${formatDateTime(win.reset_at)}` : copy('窗口未触发', 'Window inactive') }}
          </p>
        </div>

        <div class="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-900">
          <div class="text-xs text-slate-500 dark:text-slate-400">{{ copy('今日消费（服务时区）', 'Today’s cost (service time zone)') }}</div>
          <div class="mt-2 font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
            {{ summary ? money(summary.today.cost, 4) : '—' }}
          </div>
          <p class="mt-1.5 text-xs text-slate-500 dark:text-slate-400">
            {{ copy('统计区间累计', 'Since cutoff') }}:
            <span class="font-mono font-medium text-slate-800 dark:text-slate-200">{{ summary ? money(summary.total.cost, 4) : '—' }}</span>
          </p>
          <p v-if="summary" class="mt-1 text-xs text-slate-500 dark:text-slate-400">
            {{ copy('并发', 'Concurrency') }}:
            <span class="font-mono">{{ summary.current_concurrency }} / {{ summary.concurrency_limit > 0 ? summary.concurrency_limit : '∞' }}</span>
            · RPM <span class="font-mono">{{ summary.rpm }}</span>
          </p>
        </div>
      </section>

      <!-- Analytics Section -->
      <section class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-4 dark:border-slate-800">
          <div>
            <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">{{ copy('用量分析', 'Usage analytics') }}</h2>
            <p class="mt-0.5 text-xs text-slate-500 dark:text-slate-400">{{ copy('所选时间范围内的消费、Token 与模型分布', 'Spend, tokens and model breakdown for selected range') }}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <div class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 dark:border-slate-700 dark:bg-slate-800">
              <button
                v-for="p in periodOptions"
                :key="p.value"
                type="button"
                class="rounded-md px-2.5 py-1 text-xs font-medium transition"
                :class="!customDates && period === p.value ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-700 dark:text-slate-100' : 'text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white'"
                :aria-pressed="!customDates && period === p.value"
                @click="selectPeriod(p.value)"
              >
                {{ p.label }}
              </button>
            </div>
            <div class="flex items-center gap-1.5 text-xs">
              <input v-model="startDate" type="date" :aria-label="copy('开始日期', 'Start date')" class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-950" @change="onCustomDateChange" />
              <span class="text-slate-400">–</span>
              <input v-model="endDate" type="date" :aria-label="copy('结束日期', 'End date')" class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-950" @change="onCustomDateChange" />
            </div>
            <div class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 dark:border-slate-700 dark:bg-slate-800">
              <button
                type="button"
                class="rounded-md px-2.5 py-1 text-xs font-medium"
                :class="granularity === 'day' ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-700 dark:text-slate-100' : 'text-slate-600 dark:text-slate-300'"
                @click="changeGranularity('day')"
              >
                {{ copy('按天', 'Daily') }}
              </button>
              <button
                type="button"
                class="rounded-md px-2.5 py-1 text-xs font-medium"
                :class="granularity === 'hour' ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-700 dark:text-slate-100' : 'text-slate-600 dark:text-slate-300'"
                @click="changeGranularity('hour')"
              >
                {{ copy('按小时', 'Hourly') }}
              </button>
            </div>
          </div>
        </div>

        <p v-if="invalidDates" role="alert" class="mt-2 text-xs text-rose-700 dark:text-rose-300">
          {{ copy('请选择有效的开始日期和结束日期。', 'Select a valid start and end date.') }}
        </p>

        <!-- KPI Ribbon -->
        <div class="mt-4 grid grid-cols-2 gap-4 border-b border-slate-200 pb-4 sm:grid-cols-5 dark:border-slate-800">
          <div>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ copy('区间消费', 'Period cost') }}</p>
            <strong class="mt-1 block font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
              {{ analytics ? money(analytics.range_summary.cost, 4) : '—' }}
            </strong>
          </div>
          <div>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ copy('总请求数', 'Requests') }}</p>
            <strong class="mt-1 block font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
              {{ analytics ? formatCompact(analytics.range_summary.requests) : '—' }}
            </strong>
          </div>
          <div>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ copy('总 Token', 'Total tokens') }}</p>
            <strong class="mt-1 block font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
              {{ analytics ? formatCompact(analytics.range_summary.total_tokens) : '—' }}
            </strong>
          </div>
          <div>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ copy('输入 / 输出 / 缓存命中', 'In / Out / Cache') }}</p>
            <strong class="mt-1 block font-mono text-sm font-medium text-slate-800 dark:text-slate-200">
              {{ analytics ? `${formatCompact(analytics.range_summary.input_tokens)} / ${formatCompact(analytics.range_summary.output_tokens)} · ${rangeCacheHit}%` : '—' }}
            </strong>
          </div>
          <div>
            <p class="text-xs text-slate-500 dark:text-slate-400">{{ copy('平均响应耗时', 'Avg latency') }}</p>
            <strong class="mt-1 block font-mono text-xl font-semibold text-slate-900 dark:text-slate-100">
              {{ analytics ? `${(analytics.range_summary.average_duration_ms / 1000).toFixed(2)}s` : '—' }}
            </strong>
          </div>
        </div>

        <!-- Trend Chart -->
        <div class="mt-4 h-64 w-full">
          <Line v-if="analytics?.trend?.length" :data="trendChartData" :options="trendChartOptions" />
          <div v-else class="flex h-full items-center justify-center text-xs text-slate-400">
            {{ analyticsLoading ? copy('加载趋势图中…', 'Loading chart…') : copy('暂无趋势数据', 'No trend data') }}
          </div>
        </div>

        <!-- Models & Endpoints -->
        <div class="mt-5 grid grid-cols-1 gap-5 lg:grid-cols-2">
          <div class="overflow-hidden rounded-xl border border-slate-200 dark:border-slate-800">
            <div class="border-b border-slate-200 bg-slate-50 px-3.5 py-2 text-xs font-semibold text-slate-700 dark:border-slate-800 dark:bg-slate-800/60 dark:text-slate-200">
              {{ copy('模型分布', 'Models') }}
            </div>
            <div class="max-h-56 overflow-auto">
              <table class="w-full text-left text-xs">
                <thead class="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <tr>
                    <th class="px-3.5 py-2 font-medium">{{ copy('模型', 'Model') }}</th>
                    <th class="px-3.5 py-2 text-right font-medium">{{ copy('请求', 'Reqs') }}</th>
                    <th class="px-3.5 py-2 text-right font-medium">Token</th>
                    <th class="px-3.5 py-2 text-right font-medium">{{ copy('消费', 'Cost') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                  <tr v-for="m in analytics?.models || []" :key="m.model">
                    <td class="px-3.5 py-2 font-mono text-slate-900 dark:text-slate-100">{{ m.model || '—' }}</td>
                    <td class="px-3.5 py-2 text-right font-mono">{{ m.requests.toLocaleString() }}</td>
                    <td class="px-3.5 py-2 text-right font-mono">{{ formatCompact(m.total_tokens) }}</td>
                    <td class="px-3.5 py-2 text-right font-mono font-medium">{{ money(m.cost, 4) }}</td>
                  </tr>
                  <tr v-if="!analytics?.models?.length">
                    <td colspan="4" class="px-3.5 py-6 text-center text-slate-400">{{ copy('暂无模型统计', 'No model data') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div class="overflow-hidden rounded-xl border border-slate-200 dark:border-slate-800">
            <div class="border-b border-slate-200 bg-slate-50 px-3.5 py-2 text-xs font-semibold text-slate-700 dark:border-slate-800 dark:bg-slate-800/60 dark:text-slate-200">
              {{ copy('接入端点分布', 'Inbound endpoints') }}
            </div>
            <div class="max-h-56 overflow-auto">
              <table class="w-full text-left text-xs">
                <thead class="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
                  <tr>
                    <th class="px-3.5 py-2 font-medium">{{ copy('端点', 'Endpoint') }}</th>
                    <th class="px-3.5 py-2 text-right font-medium">{{ copy('请求', 'Reqs') }}</th>
                    <th class="px-3.5 py-2 text-right font-medium">Token</th>
                    <th class="px-3.5 py-2 text-right font-medium">{{ copy('消费', 'Cost') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                  <tr v-for="ep in analytics?.endpoints || []" :key="ep.endpoint">
                    <td class="px-3.5 py-2 font-mono text-slate-900 dark:text-slate-100">{{ ep.endpoint || '—' }}</td>
                    <td class="px-3.5 py-2 text-right font-mono">{{ ep.requests.toLocaleString() }}</td>
                    <td class="px-3.5 py-2 text-right font-mono">{{ formatCompact(ep.total_tokens) }}</td>
                    <td class="px-3.5 py-2 text-right font-mono font-medium">{{ money(ep.cost, 4) }}</td>
                  </tr>
                  <tr v-if="!analytics?.endpoints?.length">
                    <td colspan="4" class="px-3.5 py-6 text-center text-slate-400">{{ copy('暂无端点统计', 'No endpoint data') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </section>

      <!-- Dual-Tab Logs Section -->
      <section class="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs dark:border-slate-800 dark:bg-slate-900">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-4 dark:border-slate-800">
          <div class="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1 dark:border-slate-700 dark:bg-slate-800">
            <button
              type="button"
              data-testid="tab-usage"
              class="rounded-lg px-3.5 py-1.5 text-xs font-semibold transition"
              :class="activeTab === 'usage' ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-700 dark:text-slate-100' : 'text-slate-600 dark:text-slate-300'"
              @click="switchTab('usage')"
            >
              {{ copy('请求明细', 'Request logs') }}
            </button>
            <button
              type="button"
              data-testid="tab-errors"
              class="rounded-lg px-3.5 py-1.5 text-xs font-semibold transition"
              :class="activeTab === 'errors' ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-700 dark:text-slate-100' : 'text-slate-600 dark:text-slate-300'"
              @click="switchTab('errors')"
            >
              {{ copy('异常请求', 'Error requests') }}
            </button>
          </div>

          <form class="flex flex-wrap items-center gap-2" @submit.prevent="applyTableFilters">
            <input v-model.trim="filterModel" type="text" :aria-label="copy('模型名称', 'Model')" :placeholder="copy('模型名称', 'Model')" class="w-36 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-950" />
            <input v-model.trim="filterRequestId" type="text" :aria-label="copy('请求 ID', 'Request ID')" :placeholder="copy('请求 ID', 'Request ID')" class="w-40 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-950" />
            <template v-if="activeTab === 'usage'">
              <div class="w-32">
                <UiSelect
                  :model-value="filterRequestType"
                  :options="requestTypeOptions"
                  size="sm"
                  :aria-label="copy('请求方式', 'Request type')"
                  @update:model-value="(v) => { filterRequestType = String(v ?? '') }"
                />
              </div>
              <div class="w-32">
                <UiSelect
                  :model-value="filterBillingMode"
                  :options="billingModeOptions"
                  size="sm"
                  :aria-label="copy('计费模式', 'Billing mode')"
                  @update:model-value="(v) => { filterBillingMode = String(v ?? '') }"
                />
              </div>
            </template>
            <template v-else>
              <div class="w-36">
                <UiSelect
                  :model-value="filterCategory"
                  :options="categoryOptions"
                  size="sm"
                  :aria-label="copy('错误分类', 'Error category')"
                  @update:model-value="(v) => { filterCategory = String(v ?? '') }"
                />
              </div>
              <input v-model="filterStatusCode" type="number" min="100" max="599" :aria-label="copy('状态码', 'Status')" :placeholder="copy('状态码', 'Status')" class="w-24 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-950" />
            </template>
            <button type="submit" class="rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 dark:bg-slate-100 dark:text-slate-900 dark:hover:bg-white">
              {{ copy('筛选', 'Filter') }}
            </button>
          </form>
        </div>

        <!-- Usage Logs Table -->
        <div v-if="activeTab === 'usage'" class="mt-4 overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
              <tr>
                <th class="py-2.5 pr-3 font-medium">{{ copy('时间', 'Time') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('模型 / 端点', 'Model / Endpoint') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('方式', 'Type') }}</th>
                <th class="px-3 py-2.5 text-right font-medium">{{ copy('输入 / 输出', 'In / Out') }}</th>
                <th class="px-3 py-2.5 text-right font-medium">{{ copy('缓存命中', 'Cache') }}</th>
                <th class="px-3 py-2.5 text-right font-medium">{{ copy('耗时', 'Latency') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('来源 IP', 'Client IP') }}</th>
                <th class="px-3 py-2.5 text-right font-medium">{{ copy('费用', 'Cost') }}</th>
                <th class="py-2.5 pl-3 text-right font-medium">{{ copy('操作', 'Action') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
              <tr v-for="row in logs" :key="row.id" class="hover:bg-slate-50/80 dark:hover:bg-slate-800/40">
                <td class="py-2.5 pr-3 whitespace-nowrap font-mono text-slate-600 dark:text-slate-300">{{ formatDateTime(row.created_at) }}</td>
                <td class="px-3 py-2.5">
                  <div class="font-mono font-medium text-slate-900 dark:text-slate-100">{{ row.model }}</div>
                  <div class="font-mono text-[11px] text-slate-500 dark:text-slate-400">{{ row.inbound_endpoint || '—' }}</div>
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">{{ requestTypeLabel(row) }}</td>
                <td class="px-3 py-2.5 text-right whitespace-nowrap font-mono">{{ row.input_tokens.toLocaleString() }} / {{ row.output_tokens.toLocaleString() }}</td>
                <td class="px-3 py-2.5 text-right whitespace-nowrap font-mono text-emerald-700 dark:text-emerald-400">{{ row.cache_read_tokens.toLocaleString() }}</td>
                <td class="px-3 py-2.5 text-right whitespace-nowrap">
                  <UsageTimingTooltip v-slot="{ firstLabel, firstMs, averageRate }" :row="row">
                    <span class="grid grid-cols-[max-content_auto] gap-x-2 gap-y-1 tabular-nums">
                      <template v-if="firstMs != null">
                        <span class="underline decoration-dotted underline-offset-4">{{ firstLabel }}</span>
                        <span class="text-right">{{ formatUsageDuration(firstMs) }}</span>
                      </template>
                      <span :class="{ 'underline decoration-dotted underline-offset-4': firstMs == null }">{{ copy('总耗时', 'Total') }}</span>
                      <span class="text-right">{{ formatUsageDuration(row.duration_ms) }}</span>
                      <template v-if="averageRate != null">
                        <span>{{ copy('平均 TPS', 'Avg TPS') }}</span>
                        <span class="text-right">{{ formatUsageRate(averageRate) }}</span>
                      </template>
                      <template v-if="usageOutputStageRate(row) != null">
                        <span>{{ copy('输出阶段估算', 'Est. output rate') }}</span>
                        <span class="text-right">{{ formatUsageRate(usageOutputStageRate(row)) }}</span>
                      </template>
                    </span>
                  </UsageTimingTooltip>
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap font-mono text-slate-500 dark:text-slate-400">{{ row.ip_address || '—' }}</td>
                <td class="px-3 py-2.5 text-right whitespace-nowrap font-mono font-semibold text-slate-900 dark:text-slate-100">{{ money(row.cost, 6) }}</td>
                <td class="py-2.5 pl-3 text-right whitespace-nowrap">
                  <button type="button" class="rounded-md border border-slate-200 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800" @click="openLogDetail(row.id)">
                    {{ copy('详情', 'Details') }}
                  </button>
                </td>
              </tr>
              <tr v-if="!logs.length">
                <td colspan="9" class="py-10 text-center text-slate-400">{{ rowsEmptyText }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Error Logs Table -->
        <div v-else class="mt-4 overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
              <tr>
                <th class="py-2.5 pr-3 font-medium">{{ copy('时间', 'Time') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('状态码', 'Status') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('模型 / 端点', 'Model / Endpoint') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('分类', 'Category') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('错误信息', 'Message') }}</th>
                <th class="px-3 py-2.5 font-medium">{{ copy('来源 IP', 'Client IP') }}</th>
                <th class="py-2.5 pl-3 text-right font-medium">{{ copy('操作', 'Action') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
              <tr v-for="errRow in errors" :key="errRow.id" class="hover:bg-slate-50/80 dark:hover:bg-slate-800/40">
                <td class="py-2.5 pr-3 whitespace-nowrap font-mono text-slate-600 dark:text-slate-300">{{ formatDateTime(errRow.created_at) }}</td>
                <td class="px-3 py-2.5 font-mono font-semibold text-rose-600 dark:text-rose-400">{{ errRow.status_code }}</td>
                <td class="px-3 py-2.5">
                  <div class="font-mono font-medium text-slate-900 dark:text-slate-100">{{ errRow.model || '—' }}</div>
                  <div class="font-mono text-[11px] text-slate-500 dark:text-slate-400">{{ errRow.inbound_endpoint || '—' }}</div>
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">{{ errorCategoryLabel(errRow.category) }}</td>
                <td class="max-w-xs truncate px-3 py-2.5 text-slate-700 dark:text-slate-300" :title="errRow.message">{{ errRow.message }}</td>
                <td class="px-3 py-2.5 whitespace-nowrap font-mono text-slate-500 dark:text-slate-400">{{ errRow.client_ip || '—' }}</td>
                <td class="py-2.5 pl-3 text-right whitespace-nowrap">
                  <button type="button" class="rounded-md border border-slate-200 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800" @click="openErrorDetail(errRow.id)">
                    {{ copy('详情', 'Details') }}
                  </button>
                </td>
              </tr>
              <tr v-if="!errors.length">
                <td colspan="7" class="py-10 text-center text-slate-400">{{ rowsEmptyText }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Pagination -->
        <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-slate-200 pt-3 text-xs text-slate-500 dark:border-slate-800 dark:text-slate-400">
          <span>{{ copy(`共 ${totalItems} 条，第 ${page} / ${totalPages} 页`, `${totalItems} total · Page ${page} of ${totalPages}`) }}</span>
          <div class="flex items-center gap-2">
            <button type="button" class="rounded-lg border border-slate-200 px-2.5 py-1 disabled:opacity-40 dark:border-slate-700" :disabled="page <= 1 || rowsLoading" @click="changePage(page - 1)">
              {{ copy('上一页', 'Prev') }}
            </button>
            <button type="button" class="rounded-lg border border-slate-200 px-2.5 py-1 disabled:opacity-40 dark:border-slate-700" :disabled="page >= totalPages || rowsLoading" @click="changePage(page + 1)">
              {{ copy('下一页', 'Next') }}
            </button>
          </div>
        </div>
      </section>
    </main>

    <DownstreamUsageDetailDialog
      v-if="detailOpen"
      :log="selectedLog"
      :loading="detailLoading"
      :error="detailError"
      :zh="zh"
      @close="closeDetail"
    />
    <DownstreamErrorDetailDialog
      v-if="errorDetailOpen"
      :detail="selectedError"
      :loading="errorDetailLoading"
      :error="errorDetailError"
      :category-label="errorCategoryLabel(selectedError?.category)"
      :zh="zh"
      @close="closeDetail"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler, type ChartOptions } from 'chart.js'
import { Line } from 'vue-chartjs'
import { UiSelect, type UiSelectOption } from '@/ui'
import UsageTimingTooltip from '@/components/usage/UsageTimingTooltip.vue'
import { formatUsageDuration, formatUsageRate, usageOutputStageRate } from '@/utils/portalUsage'
import Icon from '@/components/icons/Icon.vue'
import { validUsageDate } from '@/views/portal/usageRoute'
import {
  downstreamAPI,
  DownstreamApiError,
  type DownstreamAnalyticsResponse,
  type DownstreamErrorRequest,
  type DownstreamErrorRequestDetail,
  type DownstreamSummaryResponse,
  type DownstreamUsageLog,
} from '@/api/downstream'
import DownstreamUsageDetailDialog from './DownstreamUsageDetailDialog.vue'
import DownstreamErrorDetailDialog from './DownstreamErrorDetailDialog.vue'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)

const props = defineProps<{
  slug: string
  title: string
  zh: boolean
  dark: boolean
}>()

const emit = defineEmits<{
  'session-expired': [status: number]
  logout: []
  'toggle-locale': []
  'toggle-theme': []
}>()

const copy = (zhText: string, enText: string) => (props.zh ? zhText : enText)
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

function dateText(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const todayDate = new Date()
const sevenDaysAgo = new Date(todayDate.getFullYear(), todayDate.getMonth(), todayDate.getDate() - 6)
const period = ref<'today' | '7d' | 'month'>('7d')
const customDates = ref(false)
const startDate = ref(dateText(sevenDaysAgo))
const endDate = ref(dateText(todayDate))
const appliedRange = ref({ start_date: startDate.value, end_date: endDate.value })
const invalidDates = computed(() =>
  !validUsageDate(startDate.value) || !validUsageDate(endDate.value) || startDate.value > endDate.value,
)
const granularity = ref<'day' | 'hour'>('day')

const summary = ref<DownstreamSummaryResponse | null>(null)
const analytics = ref<DownstreamAnalyticsResponse | null>(null)
const logs = ref<DownstreamUsageLog[]>([])
const errors = ref<DownstreamErrorRequest[]>([])

const summaryLoading = ref(false)
const analyticsLoading = ref(false)
const rowsLoading = ref(false)
const loadFailed = reactive({ summary: false, analytics: false, rows: false })
const pageError = computed(() => [
  loadFailed.summary && copy('加载额度总览失败。', 'Could not load the quota overview.'),
  loadFailed.analytics && copy('加载用量分析失败。', 'Could not load usage analytics.'),
].filter(Boolean).join(' '))

const activeTab = ref<'usage' | 'errors'>('usage')
const page = ref(1)
const pageSize = 20
const totalItems = ref(0)
const totalPages = ref(1)

const filterModel = ref('')
const filterRequestId = ref('')
const filterRequestType = ref('')
const filterBillingMode = ref('')
const filterCategory = ref('')
const filterStatusCode = ref<number | string>('')
const appliedFilters = ref({ model: '', requestId: '', requestType: '', billingMode: '', category: '', statusCode: 0 })
const rowsEmptyText = computed(() => {
  if (rowsLoading.value) return copy('正在加载请求记录…', 'Loading request records…')
  if (loadFailed.rows) return copy('加载请求记录失败，请重试。', 'Could not load request records. Try again.')
  return activeTab.value === 'usage' ? copy('暂无请求记录', 'No request logs') : copy('暂无异常记录', 'No error requests')
})

const detailOpen = ref(false)
const selectedLog = ref<DownstreamUsageLog | null>(null)
const detailLoading = ref(false)
const detailFailed = ref(false)
const detailError = computed(() => detailFailed.value ? copy('无法加载请求详情', 'Failed to load request details') : '')

const errorDetailOpen = ref(false)
const selectedError = ref<DownstreamErrorRequestDetail | null>(null)
const errorDetailLoading = ref(false)
const errorDetailFailed = ref(false)
const errorDetailError = computed(() => errorDetailFailed.value ? copy('无法加载异常详情', 'Failed to load error details') : '')

const periodOptions = computed(() => [
  { value: 'today' as const, label: copy('今天', 'Today') },
  { value: '7d' as const, label: copy('近 7 天', 'Last 7d') },
  { value: 'month' as const, label: copy('本月', 'Month') },
])

const requestTypeOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部方式', 'All types') },
  { value: 'sync', label: copy('同步', 'Sync') },
  { value: 'stream', label: copy('流式', 'Stream') },
  { value: 'ws_v2', label: 'WS' },
  { value: 'live', label: copy('实时', 'Live') },
  { value: 'cyber', label: copy('安全策略拦截', 'Blocked by security policy') },
])

const billingModeOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部模式', 'All modes') },
  { value: 'token', label: 'Token' },
  { value: 'per_request', label: copy('按次', 'Per request') },
  { value: 'image', label: copy('图像', 'Image') },
  { value: 'video', label: copy('视频', 'Video') },
])

function requestTypeLabel(row: DownstreamUsageLog): string {
  if (row.openai_ws_mode || row.request_type === 'ws_v2') return 'WS'
  if (row.request_type === 'live') return copy('实时', 'Live')
  if (row.request_type === 'cyber') return copy('安全策略拦截', 'Blocked by security policy')
  return row.stream || row.request_type === 'stream' ? copy('流式', 'Stream') : copy('同步', 'Sync')
}

const categoryOptions = computed<UiSelectOption[]>(() => [
  { value: '', label: copy('全部分类', 'All categories') },
  { value: 'auth', label: copy('身份验证', 'Authentication') },
  { value: 'service_unavailable', label: copy('服务不可用', 'Service unavailable') },
  { value: 'rate_limit', label: copy('速率限制', 'Rate limit') },
  { value: 'quota', label: copy('额度', 'Quota') },
  { value: 'invalid_request', label: copy('请求参数', 'Invalid request') },
  { value: 'upstream', label: copy('上游服务', 'Upstream') },
  { value: 'internal', label: copy('内部错误', 'Internal') },
  { value: 'cyber', label: copy('安全策略', 'Security policy') },
])

function errorCategoryLabel(value?: string): string {
  if (!value) return '—'
  return categoryOptions.value.find(option => option.value === value)?.label ?? copy('其他', 'Other')
}

const quotaPercent = computed(() => {
  const q = summary.value?.quota
  if (!q || q.unlimited || q.limit <= 0) return 0
  return (q.used / q.limit) * 100
})

const rangeCacheHit = computed(() => {
  const r = analytics.value?.range_summary
  if (!r) return '0.0'
  const denom = r.input_tokens + r.cache_read_tokens
  return denom > 0 ? ((r.cache_read_tokens / denom) * 100).toFixed(1) : '0.0'
})

const trendChartData = computed(() => ({
  labels: (analytics.value?.trend || []).map((p) => p.date),
  datasets: [
    {
      label: copy('消费 ($)', 'Cost ($)'),
      data: (analytics.value?.trend || []).map((p) => p.cost),
      borderColor: props.dark ? '#93c5fd' : '#0f172a',
      backgroundColor: props.dark ? 'rgba(147, 197, 253, 0.14)' : 'rgba(15, 23, 42, 0.08)',
      fill: true,
      tension: 0.25,
      pointRadius: 2,
    },
  ],
}))

const trendChartOptions = computed<ChartOptions<'line'>>(() => ({
  responsive: true,
  maintainAspectRatio: false,
  plugins: {
    legend: { display: false },
  },
  scales: {
    x: {
      ticks: { color: props.dark ? '#94a3b8' : '#64748b', maxTicksLimit: 8 },
      grid: { display: false },
    },
    y: {
      beginAtZero: true,
      ticks: { color: props.dark ? '#94a3b8' : '#64748b' },
      grid: { color: props.dark ? 'rgba(148,163,184,0.12)' : 'rgba(15,23,42,0.06)' },
    },
  },
}))

const money = (value: number, decimals = 4) => `$${(Number.isFinite(value) ? value : 0).toFixed(decimals)}`
const formatCompact = (value: number) => {
  if (!Number.isFinite(value)) return '—'
  if (value >= 1e9) return `${(value / 1e9).toFixed(2)}B`
  if (value >= 1e6) return `${(value / 1e6).toFixed(2)}M`
  if (value >= 1e3) return `${(value / 1e3).toFixed(2)}K`
  return value.toLocaleString()
}
const formatDateTime = (iso: string) => {
  const date = new Date(iso)
  return Number.isFinite(date.getTime()) ? date.toLocaleString(props.zh ? 'zh-CN' : 'en-US') : '—'
}
const windowLabel = (w: string) => {
  if (w === '5h') return copy('5 小时限额', '5h limit')
  if (w === '1d') return copy('日限额', '1d limit')
  if (w === '7d') return copy('7 天限额', '7d limit')
  return w
}

const requests: Partial<Record<'summary' | 'analytics' | 'rows' | 'detail', AbortController>> = {}

function startRequest(section: keyof typeof requests): AbortSignal {
  requests[section]?.abort()
  const controller = new AbortController()
  requests[section] = controller
  return controller.signal
}

function abortRequests() {
  for (const request of Object.values(requests)) request?.abort()
}

function handleExpiredSession(err: unknown): boolean {
  if (err instanceof DownstreamApiError && (err.status === 401 || err.status === 403)) {
    abortRequests()
    emit('session-expired', err.status)
    return true
  }
  return false
}

async function loadSummary() {
  const signal = startRequest('summary')
  summaryLoading.value = true
  loadFailed.summary = false
  try {
    const result = await downstreamAPI.getSummary(props.slug, signal)
    if (!signal.aborted) summary.value = result
  } catch (err) {
    if (!signal.aborted && !handleExpiredSession(err)) loadFailed.summary = true
  } finally {
    if (!signal.aborted) summaryLoading.value = false
  }
}

async function loadAnalytics() {
  const signal = startRequest('analytics')
  analyticsLoading.value = true
  loadFailed.analytics = false
  analytics.value = null
  try {
    const result = await downstreamAPI.getAnalytics(props.slug, {
      ...appliedRange.value,
      granularity: granularity.value,
      timezone,
    }, signal)
    if (!signal.aborted) analytics.value = result
  } catch (err) {
    if (!signal.aborted && !handleExpiredSession(err)) loadFailed.analytics = true
  } finally {
    if (!signal.aborted) analyticsLoading.value = false
  }
}

async function loadRows() {
  const signal = startRequest('rows')
  const tab = activeTab.value
  const filters = appliedFilters.value
  const params = {
    page: page.value,
    page_size: pageSize,
    model: filters.model || undefined,
    request_id: filters.requestId || undefined,
    ...appliedRange.value,
    timezone,
  }
  rowsLoading.value = true
  loadFailed.rows = false
  logs.value = []
  errors.value = []
  totalItems.value = 0
  totalPages.value = Math.max(1, page.value)
  try {
    if (tab === 'usage') {
      const res = await downstreamAPI.listLogs(props.slug, {
        ...params,
        request_type: filters.requestType || undefined,
        billing_mode: filters.billingMode || undefined,
      }, signal)
      if (signal.aborted) return
      logs.value = res.items || []
      totalItems.value = res.total || 0
      totalPages.value = Math.max(1, res.pages || 1)
    } else {
      const res = await downstreamAPI.listErrors(props.slug, {
        ...params,
        category: filters.category || undefined,
        status_code: filters.statusCode || undefined,
      }, signal)
      if (signal.aborted) return
      errors.value = res.items || []
      totalItems.value = res.total || 0
      totalPages.value = Math.max(1, res.pages || 1)
    }
  } catch (err) {
    if (!signal.aborted && !handleExpiredSession(err)) loadFailed.rows = true
  } finally {
    if (!signal.aborted) rowsLoading.value = false
  }
}

async function refreshAll() {
  await Promise.all([loadSummary(), loadAnalytics(), loadRows()])
}

function selectPeriod(next: 'today' | '7d' | 'month') {
  period.value = next
  customDates.value = false
  const now = new Date()
  endDate.value = dateText(now)
  if (next === 'today') {
    startDate.value = dateText(now)
    granularity.value = 'hour'
  } else if (next === '7d') {
    startDate.value = dateText(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6))
    granularity.value = 'day'
  } else {
    startDate.value = dateText(new Date(now.getFullYear(), now.getMonth(), 1))
    granularity.value = 'day'
  }
  applyDateRange()
}

function onCustomDateChange() {
  customDates.value = true
  if (!invalidDates.value) applyDateRange()
}

function applyDateRange() {
  appliedRange.value = { start_date: startDate.value, end_date: endDate.value }
  page.value = 1
  closeDetail()
  void Promise.all([loadAnalytics(), loadRows()])
}

function changeGranularity(g: 'day' | 'hour') {
  granularity.value = g
  void loadAnalytics()
}

function switchTab(tab: 'usage' | 'errors') {
  if (activeTab.value === tab) return
  activeTab.value = tab
  page.value = 1
  closeDetail()
  void loadRows()
}

function applyTableFilters() {
  const statusCode = Number(filterStatusCode.value)
  appliedFilters.value = {
    model: filterModel.value,
    requestId: filterRequestId.value,
    requestType: filterRequestType.value,
    billingMode: filterBillingMode.value,
    category: filterCategory.value,
    statusCode: Number.isInteger(statusCode) && statusCode >= 100 && statusCode <= 599 ? statusCode : 0,
  }
  page.value = 1
  closeDetail()
  void loadRows()
}

function changePage(nextPage: number) {
  page.value = nextPage
  void loadRows()
}

async function openLogDetail(id: number) {
  closeDetail()
  const signal = startRequest('detail')
  detailOpen.value = true
  detailLoading.value = true
  detailFailed.value = false
  try {
    const result = await downstreamAPI.getLogDetail(props.slug, id, signal)
    if (!signal.aborted) selectedLog.value = result
  } catch (err) {
    if (!signal.aborted && !handleExpiredSession(err)) detailFailed.value = true
  } finally {
    if (!signal.aborted) detailLoading.value = false
  }
}

async function openErrorDetail(id: number) {
  closeDetail()
  const signal = startRequest('detail')
  errorDetailOpen.value = true
  errorDetailLoading.value = true
  errorDetailFailed.value = false
  try {
    const result = await downstreamAPI.getErrorDetail(props.slug, id, signal)
    if (!signal.aborted) selectedError.value = result
  } catch (err) {
    if (!signal.aborted && !handleExpiredSession(err)) errorDetailFailed.value = true
  } finally {
    if (!signal.aborted) errorDetailLoading.value = false
  }
}

function closeDetail() {
  requests.detail?.abort()
  detailOpen.value = false
  errorDetailOpen.value = false
  selectedLog.value = null
  selectedError.value = null
}

onBeforeUnmount(abortRequests)
onMounted(() => {
  void refreshAll()
})
</script>
