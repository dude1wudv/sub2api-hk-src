<template>
  <div class="space-y-6" data-admin-page="charity">
      <!-- 顶部标题与操作条 -->
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div class="flex items-center gap-2.5">
            <h1 class="text-xl font-semibold tracking-tight text-gray-900 dark:text-white">
              公益池管理（free.xjtu.shop）
            </h1>
            <span
              class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium"
              :class="
                settingsForm.enabled
                  ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300'
                  : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
              "
            >
              {{ settingsForm.enabled ? '已开启' : '未开启' }}
            </span>
          </div>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            管理 GitHub 账号、个人限额与公益池用量。用量按 Sub2API 折前 1× 原价累计，含 Fast/Ultra。
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <span
            v-if="overview"
            class="rounded-full px-2.5 py-0.5 text-xs font-medium"
            :class="overview.github_oauth_ready
              ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300'
              : 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-300'"
          >
            GitHub OAuth {{ overview.github_oauth_ready ? '已就绪' : '未就绪' }}
          </span>
          <router-link
            v-if="overview && !overview.github_oauth_ready"
            to="/admin/settings"
            class="btn btn-secondary text-sm"
          >
            前往主站设置
          </router-link>
          <a
            :href="primaryCharityURL"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-secondary text-sm"
          >
            打开公益前端 ↗
          </a>
          <button
            type="button"
            class="btn btn-secondary text-sm"
            :disabled="loading"
            @click="loadAll"
          >
            刷新
          </button>
        </div>
      </div>

      <!-- 实时概览指标卡 -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <div class="card p-4">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            全站今日用量
          </div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
            {{ overview ? `$${formatMoney(overview.used_today_usd)}` : '—' }}
          </div>
          <div class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            所有公益分组合计，含独立额度组
          </div>
        </div>

        <div class="card p-4">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            今日共享剩余
          </div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
            {{ sharedRemainingLabel }}
          </div>
          <div class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            共享上限 {{ sharedCapLabel }}
          </div>
          <div
            v-if="sharedRemaining !== null"
            aria-hidden="true"
            class="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700"
          >
            <div
              class="h-full rounded-full transition-all"
              :class="sharedProgressPercent >= 95 ? 'bg-red-500' : 'bg-emerald-500'"
              :style="{ width: `${sharedProgressPercent}%` }"
            />
          </div>
          <div v-if="sharedQuotaExhausted" class="mt-1.5 text-xs text-amber-700 dark:text-amber-300">
            共享额度组已暂停
          </div>
        </div>

        <div class="card p-4">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            实时在线并发
          </div>
          <div class="mt-1.5 flex items-baseline gap-2">
            <span class="text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
              {{ overview?.current_concurrency ?? 0 }}
            </span>
            <span class="text-sm text-gray-500 dark:text-dark-400">
              / {{ (overview?.settings.max_concurrency ?? 0) > 0 ? overview?.settings.max_concurrency : '不限' }}
            </span>
          </div>
          <div class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            活跃公益分组：{{ enabledGroupCount }} / {{ groups.length }}
          </div>
        </div>

        <div class="card p-4">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            今日公益请求 / Tokens
          </div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums text-gray-900 dark:text-white">
            {{ (overview?.request_count_today ?? 0).toLocaleString() }}
          </div>
          <div class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            Tokens：{{ (overview?.total_tokens_today ?? 0).toLocaleString() }}
          </div>
        </div>

        <div class="card p-4">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            GitHub 账号
          </div>
          <div class="mt-1.5 text-lg font-semibold tabular-nums text-gray-900 dark:text-white">
            {{ overview?.active_accounts_today ?? '—' }} <span class="text-sm font-normal text-gray-500 dark:text-dark-400">今日活跃</span>
          </div>
          <div class="mt-2 text-xs text-gray-500 dark:text-dark-400">
            总数 {{ overview?.total_accounts ?? '—' }} · 已封禁 {{ overview?.banned_accounts ?? '—' }}
          </div>
        </div>
      </div>

      <!-- 全局配置表单 -->
      <form class="card p-5" @submit.prevent="handleSaveSettings">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              全局额度、并发与域名配置
            </h2>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              填 0 表示对应维度不设上限。账号级配置会作用于该账号领取的全部公益分组 Key。
            </p>
          </div>
          <button
            type="submit"
            class="btn btn-primary text-sm"
            :disabled="savingSettings || loading || !overview"
          >
            {{ savingSettings ? '保存中…' : '保存全局配置' }}
          </button>
        </div>

        <div class="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          <label class="flex items-center justify-between rounded-lg border border-gray-200 px-3.5 py-2.5 dark:border-dark-700">
            <div>
              <div class="text-sm font-medium text-gray-900 dark:text-white">开启公益池</div>
              <div class="text-xs text-gray-500 dark:text-dark-400">关闭后公益 Key 立即暂停服务</div>
            </div>
            <input v-model="settingsForm.enabled" type="checkbox" class="h-4 w-4 accent-primary-600" />
          </label>

          <div>
            <label class="input-label">每日共享额度上限（USD，0 = 不限）</label>
            <input
              v-model.number="settingsForm.daily_budget_usd"
              type="number"
              min="0"
              step="any"
              required
              class="input"
            />
          </div>

          <div>
            <label for="charity-account-daily-limit" class="input-label">每号默认日限额（USD，0 = 不限）</label>
            <input id="charity-account-daily-limit" v-model.number="settingsForm.per_account_daily_limit_usd" type="number" min="0" step="any" required class="input" />
          </div>

          <div>
            <label for="charity-account-concurrency" class="input-label">每号默认最大并发（0 = 不限）</label>
            <input id="charity-account-concurrency" v-model.number="settingsForm.per_account_max_concurrency" type="number" min="0" step="1" required class="input" />
          </div>

          <div>
            <label for="charity-account-rpm" class="input-label">每号默认 RPM（0 = 不限）</label>
            <input id="charity-account-rpm" v-model.number="settingsForm.per_account_rpm_limit" type="number" min="0" step="1" required class="input" />
          </div>

          <div>
            <label for="charity-github-account-age" class="input-label">GitHub 账号最低注册天数（0 = 不限）</label>
            <input id="charity-github-account-age" v-model.number="settingsForm.min_github_account_age_days" type="number" min="0" step="1" required class="input" />
          </div>

          <div>
            <label class="input-label">全站公益最大并发数（0 = 不限）</label>
            <input
              v-model.number="settingsForm.max_concurrency"
              type="number"
              min="0"
              step="1"
              required
              class="input"
            />
          </div>

          <div>
            <label class="input-label">单 IP 每日额度上限（USD，0 = 不限）</label>
            <input
              v-model.number="settingsForm.per_ip_daily_limit_usd"
              type="number"
              min="0"
              step="any"
              required
              class="input"
            />
          </div>

          <div>
            <label class="input-label">单 IP 最大并发 / RPM（0 = 不限）</label>
            <div class="grid grid-cols-2 gap-2">
              <input
                v-model.number="settingsForm.per_ip_max_concurrency"
                type="number"
                min="0"
                step="1"
                required
                placeholder="并发"
                class="input"
              />
              <input
                v-model.number="settingsForm.per_ip_rpm_limit"
                type="number"
                min="0"
                step="1"
                required
                placeholder="RPM"
                class="input"
              />
            </div>
          </div>

          <div>
            <label class="input-label">公益站标题</label>
            <input v-model="settingsForm.site_title" type="text" class="input" placeholder="XJTU Free AI" />
          </div>

          <div>
            <label class="input-label">公益站域名白名单（逗号分隔）</label>
            <input
              v-model="hostAllowlistText"
              type="text"
              class="input"
              placeholder="free.xjtu.shop"
            />
          </div>

          <div>
            <label for="charity-reset-timezone" class="input-label">每日额度重置时区</label>
            <input
              id="charity-reset-timezone"
              v-model="settingsForm.rotation_timezone"
              type="text"
              class="input"
              placeholder="Asia/Shanghai"
            />
          </div>

          <div class="md:col-span-2 lg:col-span-3">
            <label class="input-label">公益站公告（可选，展示在 free.xjtu.shop 顶部）</label>
            <input
              v-model="settingsForm.site_notice"
              type="text"
              class="input"
              placeholder="例如：面向西交同学与开源爱好者的免费公益 API，使用 GitHub 登录领取专属 Key。"
            />
          </div>
        </div>
      </form>

      <!-- 公益分组列表 -->
      <div class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700">
          <div>
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              公益专用分组
            </h2>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              共享剩余按所有分组的累计用量计算。达到共享上限时，共享额度组暂停接收新请求，独立额度组可用到各自的上限。
            </p>
          </div>
          <button type="button" class="btn btn-primary text-sm" @click="openAddModal">
            + 添加公益分组
          </button>
        </div>

        <div v-if="groups.length === 0" class="px-5 py-10 text-center text-sm text-gray-500 dark:text-dark-400">
          暂未配置公益分组。点击右上角「+ 添加公益分组」绑定已有分组或一键新建专属公益分组。
        </div>

        <div v-else class="overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50 dark:bg-dark-800/60">
              <tr class="text-left text-xs font-medium uppercase tracking-wider text-gray-500 dark:text-dark-400">
                <th class="px-4 py-3">分组 / 平台</th>
                <th class="px-4 py-3">额度模式与今日用量</th>
                <th class="px-4 py-3">实时并发</th>
                <th class="px-4 py-3">关联账号</th>
                <th class="px-4 py-3">已领专属 Key 的账号数</th>
                <th class="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="item in groups" :key="item.id" class="hover:bg-gray-50/70 dark:hover:bg-dark-800/40">
                <td class="px-4 py-3.5 align-top">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="font-medium text-gray-900 dark:text-white">
                      {{ item.display_name || item.group_name }}
                    </span>
                    <span class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] font-medium uppercase text-gray-600 dark:bg-dark-700 dark:text-dark-300">
                      {{ item.group_platform }}
                    </span>
                    <span
                      v-if="!item.enabled || item.group_status !== 'active'"
                      class="rounded bg-amber-100 px-1.5 py-0.5 text-[11px] text-amber-800 dark:bg-amber-900/40 dark:text-amber-300"
                    >
                      {{ !item.enabled ? '已停用' : '底层分组已停用' }}
                    </span>
                  </div>
                  <div class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                    底层分组 #{{ item.group_id }} · {{ item.group_name }}
                  </div>
                </td>

                <td class="px-4 py-3.5 align-top">
                  <div class="text-xs text-gray-500 dark:text-dark-400">
                    {{ (item.daily_limit_usd ?? 0) > 0 ? '独立额度' : '共享额度' }}
                  </div>
                  <div class="font-medium tabular-nums text-gray-900 dark:text-white">
                    ${{ formatMoney(item.used_today_usd) }}
                    <span
                      v-if="item.daily_limit_usd !== null && item.daily_limit_usd > 0"
                      class="text-xs font-normal text-gray-500 dark:text-dark-400"
                    >
                      / ${{ formatMoney(item.daily_limit_usd) }}
                    </span>
                  </div>
                  <div class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                    {{ item.request_count_today }} 次请求
                  </div>
                  <div
                    v-if="item.enabled && item.group_status === 'active'"
                    class="mt-0.5 text-xs"
                    :class="isGroupQuotaExhausted(item) ? 'text-amber-700 dark:text-amber-300' : 'text-gray-500 dark:text-dark-400'"
                  >
                    {{ isGroupQuotaExhausted(item) ? '额度已用完 · 暂停接收新请求' : '额度未用完' }}
                  </div>
                </td>

                <td class="px-4 py-3.5 align-top tabular-nums text-gray-700 dark:text-gray-200">
                  {{ item.current_concurrency }} / {{ item.max_concurrency > 0 ? item.max_concurrency : '跟随总池' }}
                </td>

                <td class="px-4 py-3.5 align-top">
                  <div class="text-sm text-gray-900 dark:text-white">
                    {{ item.active_account_count }} 可用 / {{ item.account_count }} 总计
                  </div>
                  <router-link
                    :to="{ path: '/admin/accounts', query: { group_id: String(item.group_id) } }"
                    class="mt-0.5 inline-block text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
                  >
                    管理账号 →
                  </router-link>
                </td>

                <td class="px-4 py-3.5 align-top tabular-nums text-gray-700 dark:text-gray-200">
                  {{ item.issued_key_count }}
                </td>

                <td class="px-4 py-3.5 align-top text-right">
                  <div class="inline-flex items-center gap-2">
                    <button
                      type="button"
                      class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
                      @click="openEditModal(item)"
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      class="text-xs font-medium text-red-600 hover:underline dark:text-red-400"
                      @click="handleRemoveGroup(item)"
                    >
                      移出
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <section class="card overflow-hidden" aria-labelledby="charity-accounts-title">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700">
          <h2 id="charity-accounts-title" class="text-base font-semibold text-gray-900 dark:text-white">
            GitHub 账号与个人限额管理
          </h2>
          <form class="flex flex-wrap items-center gap-2" @submit.prevent="applyAccountFilters">
            <label for="charity-account-search" class="sr-only">搜索 GitHub 账号</label>
            <input
              id="charity-account-search"
              v-model="accountFilters.search"
              type="search"
              class="input w-full sm:w-56"
              placeholder="GitHub 用户名、ID 或邮箱"
            />
            <label for="charity-account-status" class="sr-only">账号状态</label>
            <UiSelect
              id="charity-account-status"
              :model-value="accountFilters.status"
              :options="accountStatusOptions"
              :block="false"
              @update:model-value="accountFilters.status = $event === 'active' || $event === 'banned' ? $event : ''"
            />
            <button type="submit" class="btn btn-secondary text-sm">筛选</button>
          </form>
        </div>

        <div v-if="loadingAccounts" role="status" class="px-5 py-8 text-center text-sm text-gray-500 dark:text-dark-400">
          正在加载 GitHub 账号…
        </div>
        <div v-else-if="accountLoadError" role="alert" class="px-5 py-8 text-center text-sm text-red-600 dark:text-red-400">
          {{ accountLoadError }}
          <button type="button" class="ml-2 font-medium underline" @click="loadAccounts()">重试</button>
        </div>
        <div v-else-if="!accounts.length" class="px-5 py-8 text-center text-sm text-gray-500 dark:text-dark-400">
          没有符合条件的 GitHub 账号
        </div>
        <div v-else class="overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50 dark:bg-dark-800/60">
              <tr class="text-left text-xs font-medium text-gray-500 dark:text-dark-400">
                <th scope="col" class="px-4 py-3">GitHub 账号</th>
                <th scope="col" class="whitespace-nowrap px-4 py-3">注册日期</th>
                <th scope="col" class="whitespace-nowrap px-4 py-3">今日用量 / 日限额</th>
                <th scope="col" class="whitespace-nowrap px-4 py-3">实时并发 / RPM</th>
                <th scope="col" class="whitespace-nowrap px-4 py-3">已领 Key</th>
                <th scope="col" class="whitespace-nowrap px-4 py-3">状态</th>
                <th scope="col" class="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="account in accounts" :key="account.id" class="hover:bg-gray-50/70 dark:hover:bg-dark-800/40">
                <td class="px-4 py-3.5 align-top">
                  <div class="flex items-start gap-2">
                    <img
                      v-if="account.github_avatar_url"
                      :src="account.github_avatar_url"
                      alt=""
                      width="32"
                      height="32"
                      loading="lazy"
                      referrerpolicy="no-referrer"
                      class="h-8 w-8 shrink-0 rounded-full bg-gray-100 dark:bg-dark-700"
                    />
                    <div>
                      <div class="font-medium text-gray-900 dark:text-white">
                        @{{ account.github_login }}
                        <span v-if="account.github_name" class="font-normal text-gray-500 dark:text-dark-400">{{ account.github_name }}</span>
                      </div>
                      <div class="text-xs text-gray-500 dark:text-dark-400">
                        GitHub ID {{ account.github_user_id }}<span v-if="account.github_email"> · {{ account.github_email }}</span>
                      </div>
                      <div v-if="account.last_login_at" class="text-xs text-gray-500 dark:text-dark-400">
                        最近登录 {{ formatDateTimeToMinute(account.last_login_at) }}
                      </div>
                    </div>
                  </div>
                </td>
                <td class="whitespace-nowrap px-4 py-3.5 align-top text-gray-700 dark:text-gray-200">
                  {{ formatDateOnly(account.github_created_at) || '—' }}
                  <div class="text-xs text-gray-500 dark:text-dark-400">
                    {{ accountAgeLabel(account.github_created_at) }}
                  </div>
                  <div v-if="account.bypass_age_check" class="text-xs text-primary-600 dark:text-primary-400">
                    已豁免注册天数
                  </div>
                </td>
                <td class="whitespace-nowrap px-4 py-3.5 align-top tabular-nums text-gray-900 dark:text-white">
                  {{ formatAccountUSD(account.used_today_usd) }} / {{ account.daily_limit_usd === 0 ? '不限' : formatAccountUSD(account.daily_limit_usd) }}
                  <div class="text-xs text-gray-500 dark:text-dark-400">
                    {{ limitSource(account.daily_limit_usd_override) }} · {{ account.request_count_today.toLocaleString() }} 次请求
                  </div>
                </td>
                <td class="whitespace-nowrap px-4 py-3.5 align-top tabular-nums text-gray-700 dark:text-gray-200">
                  <div>并发 {{ account.current_concurrency }} / {{ account.max_concurrency || '不限' }}</div>
                  <div>RPM {{ account.rpm_limit || '不限' }}</div>
                </td>
                <td class="px-4 py-3.5 align-top tabular-nums text-gray-700 dark:text-gray-200">
                  {{ account.issued_key_count }}
                </td>
                <td class="px-4 py-3.5 align-top">
                  <span
                    class="whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium"
                    :class="account.status === 'banned'
                      ? 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300'
                      : 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300'"
                  >
                    {{ account.status === 'banned' ? '已封禁' : '正常' }}
                  </span>
                  <div v-if="account.status === 'banned' && account.ban_reason" class="mt-1 max-w-48 break-words text-xs text-gray-500 dark:text-dark-400">
                    {{ account.ban_reason }}
                  </div>
                </td>
                <td class="whitespace-nowrap px-4 py-3.5 text-right align-top">
                  <div class="inline-flex items-center gap-2 text-xs font-medium">
                    <button type="button" class="text-primary-600 hover:underline dark:text-primary-400" @click="openAccountEditor(account)">
                      编辑
                    </button>
                    <button
                      type="button"
                      class="text-amber-700 hover:underline dark:text-amber-300"
                      @click="openAccountEditor(account, account.status === 'banned' ? 'active' : 'banned')"
                    >
                      {{ account.status === 'banned' ? '解封' : '封禁' }}
                    </button>
                    <button
                      type="button"
                      class="text-red-600 hover:underline disabled:opacity-50 dark:text-red-400"
                      :disabled="account.issued_key_count === 0"
                      @click="revokingAccount = account"
                    >
                      吊销全部 Key
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <Pagination
          v-if="!loadingAccounts && !accountLoadError && accountTotal > 0"
          :total="accountTotal"
          :page="accountPage"
          :page-size="accountPageSize"
          :show-page-size-selector="false"
          @update:page="loadAccounts"
        />
      </section>

      <!-- 近 14 天消耗趋势 -->
      <div class="card overflow-hidden">
        <div class="border-b border-gray-100 px-5 py-3.5 dark:border-dark-700">
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">
            近 14 天公益折前消耗汇总
          </h2>
        </div>
        <div v-if="!overview?.trend?.length" class="px-5 py-6 text-center text-sm text-gray-500 dark:text-dark-400">
          暂无历史消耗记录
        </div>
        <div v-else class="overflow-x-auto">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50 dark:bg-dark-800/60">
              <tr class="text-left text-xs font-medium text-gray-500 dark:text-dark-400">
                <th class="px-4 py-2.5">日期</th>
                <th class="px-4 py-2.5">折前总消耗（USD）</th>
                <th class="px-4 py-2.5">请求数</th>
                <th class="px-4 py-2.5">总 Tokens</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="row in overview.trend" :key="row.usage_date">
                <td class="px-4 py-2.5 font-mono text-xs text-gray-700 dark:text-gray-200">{{ row.usage_date }}</td>
                <td class="px-4 py-2.5 font-medium tabular-nums text-gray-900 dark:text-white">${{ formatMoney(row.total_cost_usd) }}</td>
                <td class="px-4 py-2.5 tabular-nums text-gray-700 dark:text-gray-300">{{ row.request_count.toLocaleString() }}</td>
                <td class="px-4 py-2.5 tabular-nums text-gray-700 dark:text-gray-300">{{ row.total_tokens.toLocaleString() }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <BaseDialog
        :show="!!editingAccount"
        :title="`${accountEditAction} @${editingAccount?.github_login ?? ''}`"
        :busy="savingAccount"
        @close="editingAccount = null"
      >
        <form id="charity-account-form" class="space-y-4" @submit.prevent="saveAccount">
          <fieldset v-if="!changingAccountStatus" :disabled="savingAccount" class="space-y-4">
            <p class="text-sm text-gray-500 dark:text-dark-400">
              留空跟随全局默认，填 0 表示不限，填正数设定该账号的独立上限。
            </p>
            <div>
              <label for="charity-override-daily" class="input-label">独立日限额（USD）</label>
              <input id="charity-override-daily" v-model.number="accountForm.daily_limit_usd_override" type="number" min="0" step="any" class="input" />
            </div>
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label for="charity-override-concurrency" class="input-label">独立最大并发</label>
                <input id="charity-override-concurrency" v-model.number="accountForm.max_concurrency_override" type="number" min="0" step="1" class="input" />
              </div>
              <div>
                <label for="charity-override-rpm" class="input-label">独立 RPM</label>
                <input id="charity-override-rpm" v-model.number="accountForm.rpm_limit_override" type="number" min="0" step="1" class="input" />
              </div>
            </div>
            <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-200">
              <input v-model="accountForm.bypass_age_check" type="checkbox" class="h-4 w-4 accent-primary-600" />
              豁免 GitHub 账号最低注册天数
            </label>
            <div>
              <label for="charity-account-notes" class="input-label">管理员备注</label>
              <textarea id="charity-account-notes" v-model="accountForm.notes" rows="2" class="input" />
            </div>
          </fieldset>
          <p v-if="changingAccountStatus" class="text-sm text-gray-700 dark:text-gray-200">
            {{ accountForm.status === 'banned' ? '封禁后，该账号的全部公益 Key 将无法调用。' : '解封后，该账号可以继续使用公益池。' }}
          </p>
          <div v-if="accountForm.status === 'banned'">
            <label for="charity-ban-reason" class="input-label">封禁原因（可选）</label>
            <textarea id="charity-ban-reason" v-model="accountForm.ban_reason" :disabled="savingAccount" rows="2" class="input" />
          </div>
        </form>
        <template #footer>
          <div class="flex justify-end gap-2">
            <button type="button" class="btn btn-secondary" :disabled="savingAccount" @click="editingAccount = null">取消</button>
            <button
              type="submit"
              form="charity-account-form"
              class="btn"
              :class="changingAccountStatus && accountForm.status === 'banned' ? 'btn-danger' : 'btn-primary'"
              :disabled="savingAccount"
            >
              {{ savingAccount ? '提交中…' : changingAccountStatus ? accountEditAction : '保存' }}
            </button>
          </div>
        </template>
      </BaseDialog>

      <BaseDialog
        :show="!!revokingAccount"
        title="吊销全部 Key"
        width="narrow"
        :busy="revokingKeys"
        @close="revokingAccount = null"
      >
        <p class="text-sm text-gray-700 dark:text-gray-200">
          确定吊销 @{{ revokingAccount?.github_login }} 已领取的全部公益 Key？现有 Key 将立即失效。
        </p>
        <template #footer>
          <div class="flex justify-end gap-2">
            <button type="button" class="btn btn-secondary" :disabled="revokingKeys" @click="revokingAccount = null">取消</button>
            <button type="button" class="btn btn-danger" :disabled="revokingKeys" @click="revokeAccountKeys">
              {{ revokingKeys ? '吊销中…' : '确认吊销' }}
            </button>
          </div>
        </template>
      </BaseDialog>

      <!-- 添加 / 编辑公益分组弹窗 -->
      <div
        v-if="showGroupModal"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
        @click.self="closeGroupModal"
      >
        <div class="w-full max-w-lg rounded-xl bg-white p-6 shadow-xl dark:bg-dark-800">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">
            {{ editingGroup ? '编辑公益分组' : '添加公益分组' }}
          </h3>

          <div class="mt-4 space-y-4">
            <template v-if="!editingGroup">
              <div class="flex gap-2">
                <button
                  type="button"
                  class="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                  :class="
                    groupModalMode === 'existing'
                      ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300'
                      : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-dark-300'
                  "
                  @click="groupModalMode = 'existing'"
                >
                  绑定已有分组
                </button>
                <button
                  type="button"
                  class="flex-1 rounded-lg border px-3 py-2 text-xs font-medium"
                  :class="
                    groupModalMode === 'create'
                      ? 'border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300'
                      : 'border-gray-200 text-gray-600 dark:border-dark-600 dark:text-dark-300'
                  "
                  @click="groupModalMode = 'create'"
                >
                  一步新建专属公益分组
                </button>
              </div>

              <div v-if="groupModalMode === 'existing'">
                <label for="charity-existing-group" class="input-label">选择现有分组</label>
                <UiSelect
                  id="charity-existing-group"
                  :model-value="groupForm.group_id"
                  :options="availableBaseGroups.map(group => ({ value: group.id, label: `#${group.id} ${group.name} (${group.platform})` }))"
                  placeholder="请选择一个分组"
                  @update:model-value="groupForm.group_id = typeof $event === 'number' ? $event : null"
                />
              </div>

              <div v-else class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label class="input-label">新分组名称</label>
                  <input v-model="groupForm.create_group_name" type="text" class="input" placeholder="如：公益 Claude 组" />
                </div>
                <div>
                  <label for="charity-group-platform" class="input-label">平台类型</label>
                  <UiSelect
                    id="charity-group-platform"
                    :model-value="groupForm.create_group_platform"
                    :options="groupPlatformOptions"
                    @update:model-value="groupForm.create_group_platform = String($event)"
                  />
                </div>
              </div>
            </template>

            <div>
              <label class="input-label">对外展示名称（留空则沿用底层分组名）</label>
              <input v-model="groupForm.display_name" type="text" class="input" placeholder="如：Claude 公益通道 / GPT 公益通道" />
            </div>

            <div>
              <label class="input-label">分组简介（展示在 free.xjtu.shop 卡片上）</label>
              <input v-model="groupForm.description" type="text" class="input" placeholder="如：支持 Claude Code / Anthropic Messages 协议" />
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <label class="input-label">独立每日额度（USD）</label>
                <input
                  v-model="groupForm.daily_limit_text"
                  type="number"
                  min="0"
                  step="1"
                  class="input"
                  placeholder="留空或填 0 使用共享额度"
                />
              </div>
              <div>
                <label class="input-label">分组并发上限（0=跟随总池）</label>
                <input v-model.number="groupForm.max_concurrency" type="number" min="0" step="1" class="input" />
              </div>
              <div>
                <label class="input-label">排序权重</label>
                <input v-model.number="groupForm.sort_order" type="number" step="1" class="input" />
              </div>
            </div>

            <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-200">
              <input v-model="groupForm.enabled" type="checkbox" class="h-4 w-4 accent-primary-600" />
              启用该公益分组
            </label>
          </div>

          <div class="mt-6 flex justify-end gap-2">
            <button type="button" class="btn btn-secondary text-sm" @click="closeGroupModal">
              取消
            </button>
            <button
              type="button"
              class="btn btn-primary text-sm"
              :disabled="savingGroup"
              @click="handleSaveGroup"
            >
              {{ savingGroup ? '提交中…' : '保存' }}
            </button>
          </div>
        </div>
      </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useAppStore } from '@/stores/app'
import { groupsAPI } from '@/api/admin/groups'
import {
  adminCharityAPI,
  type CharityAccountStatus,
  type CharityAdminAccount,
  type CharityAdminGroup,
  type CharityAdminOverview
} from '@/api/admin/charity'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import type { AdminGroup } from '@/types'
import { UiSelect } from '@/ui'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateOnly, formatDateTimeToMinute } from '@/utils/format'

const appStore = useAppStore()

const loading = ref(false)
const savingSettings = ref(false)
const overview = ref<CharityAdminOverview | null>(null)
const allBaseGroups = ref<AdminGroup[]>([])

const settingsForm = reactive({
  enabled: false,
  daily_budget_usd: 100,
  max_concurrency: 20,
  per_ip_daily_limit_usd: 0,
  per_ip_max_concurrency: 0,
  per_ip_rpm_limit: 0,
  per_account_daily_limit_usd: 5,
  per_account_max_concurrency: 2,
  per_account_rpm_limit: 20,
  min_github_account_age_days: 30,
  rotation_timezone: 'Asia/Shanghai',
  site_title: 'XJTU Free AI',
  site_notice: ''
})
const hostAllowlistText = ref('free.xjtu.shop')

const accountStatusOptions = [
  { value: '', label: '全部状态' },
  { value: 'active', label: '正常' },
  { value: 'banned', label: '已封禁' }
]
const accountFilters = reactive({ search: '', status: '' as CharityAccountStatus | '' })
const appliedAccountFilters = ref({ ...accountFilters })
const accounts = ref<CharityAdminAccount[]>([])
const accountPage = ref(1)
const accountPageSize = ref(20)
const accountTotal = ref(0)
const loadingAccounts = ref(false)
const accountLoadError = ref('')
let accountRequestID = 0
const editingAccount = ref<CharityAdminAccount | null>(null)
const savingAccount = ref(false)
const revokingAccount = ref<CharityAdminAccount | null>(null)
const revokingKeys = ref(false)
const accountForm = reactive({
  status: 'active' as CharityAccountStatus,
  ban_reason: '',
  notes: '',
  bypass_age_check: false,
  daily_limit_usd_override: '' as number | '',
  max_concurrency_override: '' as number | '',
  rpm_limit_override: '' as number | ''
})
const changingAccountStatus = computed(() => editingAccount.value?.status !== accountForm.status)
const accountEditAction = computed(() => {
  if (!changingAccountStatus.value) return '编辑账号'
  return accountForm.status === 'banned' ? '封禁' : '解封'
})

const showGroupModal = ref(false)
const editingGroup = ref<CharityAdminGroup | null>(null)
const groupModalMode = ref<'existing' | 'create'>('existing')
const savingGroup = ref(false)
const groupPlatformOptions = ['openai', 'anthropic', 'gemini', 'deepseek', 'composite', 'antigravity', 'grok']
  .map(value => ({ value, label: value === 'composite' ? 'composite（多平台聚合）' : value }))
const groupForm = reactive({
  group_id: null as number | null,
  create_group_name: '',
  create_group_platform: 'openai',
  display_name: '',
  description: '',
  daily_limit_text: '' as string | number,
  max_concurrency: 0,
  sort_order: 0,
  enabled: true
})

const groups = computed(() => overview.value?.groups ?? [])
const enabledGroupCount = computed(() => groups.value.filter(g => g.enabled).length)

const primaryCharityURL = computed(() => {
  const firstHost = (overview.value?.settings.host_allowlist?.[0] || 'free.xjtu.shop').trim()
  return `https://${firstHost}`
})

const sharedCap = computed(() => overview.value?.settings.daily_budget_usd ?? 0)
const sharedRemaining = computed(() => overview.value?.remaining_today_usd ?? null)
const sharedCapLabel = computed(() => {
  if (!overview.value) return '—'
  return sharedCap.value > 0 ? `$${formatMoney(sharedCap.value)}` : '不限'
})

const sharedRemainingLabel = computed(() => {
  if (!overview.value) return '—'
  return sharedRemaining.value === null ? '不限' : `$${formatMoney(sharedRemaining.value)}`
})

const sharedQuotaExhausted = computed(() => sharedRemaining.value === 0)
const sharedProgressPercent = computed(() => {
  if (sharedCap.value <= 0 || sharedRemaining.value === null) return 0
  return Math.min(100, ((sharedCap.value - sharedRemaining.value) / sharedCap.value) * 100)
})

const availableBaseGroups = computed(() => {
  const bound = new Set(groups.value.map(g => g.group_id))
  return allBaseGroups.value.filter(g => !bound.has(g.id))
})

function formatMoney(v: number): string {
  if (!Number.isFinite(v)) return '0.00'
  return v >= 1 ? v.toFixed(2) : v.toFixed(4)
}

function isGroupQuotaExhausted(group: CharityAdminGroup): boolean {
  const limit = group.daily_limit_usd
  return limit !== null && limit > 0 ? group.used_today_usd >= limit : sharedQuotaExhausted.value
}

function accountAgeLabel(createdAt: string): string {
  const created = Date.parse(createdAt)
  if (!Number.isFinite(created)) return ''
  const days = Math.max(0, Math.floor((Date.now() - created) / 86_400_000))
  return `已注册 ${days.toLocaleString()} 天`
}

function formatAccountUSD(amount: number): string {
  return `$${amount.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 8 })}`
}

function limitSource(override: number | null): string {
  return override == null ? '全局默认' : '账号覆盖'
}

async function loadAll() {
  await Promise.all([loadPool(), loadAccounts()])
}

async function loadPool() {
  loading.value = true
  try {
    const [ov, baseGroups] = await Promise.all([
      adminCharityAPI.getOverview(),
      groupsAPI.getAll().catch(() => [] as AdminGroup[])
    ])
    overview.value = ov
    allBaseGroups.value = baseGroups
    Object.assign(settingsForm, {
      enabled: ov.settings.enabled,
      daily_budget_usd: ov.settings.daily_budget_usd,
      max_concurrency: ov.settings.max_concurrency,
      per_ip_daily_limit_usd: ov.settings.per_ip_daily_limit_usd,
      per_ip_max_concurrency: ov.settings.per_ip_max_concurrency,
      per_ip_rpm_limit: ov.settings.per_ip_rpm_limit,
      per_account_daily_limit_usd: ov.settings.per_account_daily_limit_usd,
      per_account_max_concurrency: ov.settings.per_account_max_concurrency,
      per_account_rpm_limit: ov.settings.per_account_rpm_limit,
      min_github_account_age_days: ov.settings.min_github_account_age_days,
      rotation_timezone: ov.settings.rotation_timezone || 'Asia/Shanghai',
      site_title: ov.settings.site_title || 'XJTU Free AI',
      site_notice: ov.settings.site_notice || ''
    })
    hostAllowlistText.value = (ov.settings.host_allowlist || ['free.xjtu.shop']).join(', ')
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, '加载公益池数据失败'))
  } finally {
    loading.value = false
  }
}

async function handleSaveSettings() {
  if (savingSettings.value || loading.value || !overview.value) return
  savingSettings.value = true
  try {
    const hosts = hostAllowlistText.value
      .split(',')
      .map(s => s.trim())
      .filter(Boolean)
    await adminCharityAPI.updateSettings({
      ...settingsForm,
      host_allowlist: hosts.length > 0 ? hosts : ['free.xjtu.shop']
    })
    appStore.showSuccess('公益池全局配置已保存')
    await loadAll()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, '保存失败'))
  } finally {
    savingSettings.value = false
  }
}

function applyAccountFilters() {
  appliedAccountFilters.value = { ...accountFilters, search: accountFilters.search.trim() }
  void loadAccounts(1)
}

async function loadAccounts(page = accountPage.value) {
  const requestID = ++accountRequestID
  accountPage.value = page
  loadingAccounts.value = true
  accountLoadError.value = ''
  try {
    const { search, status } = appliedAccountFilters.value
    const result = await adminCharityAPI.listAccounts({
      search: search || undefined,
      status: status || undefined,
      page,
      page_size: accountPageSize.value
    })
    if (requestID !== accountRequestID) return
    const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
    if (result.page > lastPage) {
      await loadAccounts(lastPage)
      return
    }
    accounts.value = result.items ?? []
    accountPage.value = result.page
    accountPageSize.value = result.page_size
    accountTotal.value = result.total
  } catch (err: unknown) {
    if (requestID === accountRequestID) {
      accountLoadError.value = extractApiErrorMessage(err, '加载 GitHub 账号失败')
    }
  } finally {
    if (requestID === accountRequestID) loadingAccounts.value = false
  }
}

function openAccountEditor(account: CharityAdminAccount, status = account.status) {
  Object.assign(accountForm, {
    status,
    ban_reason: status === 'banned' ? account.ban_reason : '',
    notes: account.notes,
    bypass_age_check: account.bypass_age_check,
    daily_limit_usd_override: account.daily_limit_usd_override ?? '',
    max_concurrency_override: account.max_concurrency_override ?? '',
    rpm_limit_override: account.rpm_limit_override ?? ''
  })
  editingAccount.value = account
}

async function refreshAccountData() {
  await Promise.all([
    loadAccounts(),
    adminCharityAPI.getOverview()
      .then(data => { overview.value = data })
      .catch(err => appStore.showError(extractApiErrorMessage(err, '刷新公益池总览失败')))
  ])
}

async function saveAccount() {
  if (!editingAccount.value || savingAccount.value) return
  savingAccount.value = true
  try {
    const { daily_limit_usd_override, max_concurrency_override, rpm_limit_override } = accountForm
    await adminCharityAPI.updateAccount(editingAccount.value.id, {
      ...accountForm,
      daily_limit_usd_override: daily_limit_usd_override === '' ? null : daily_limit_usd_override,
      max_concurrency_override: max_concurrency_override === '' ? null : max_concurrency_override,
      rpm_limit_override: rpm_limit_override === '' ? null : rpm_limit_override
    })
    editingAccount.value = null
    appStore.showSuccess('公益账号已更新')
    await refreshAccountData()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, '更新公益账号失败'))
  } finally {
    savingAccount.value = false
  }
}

async function revokeAccountKeys() {
  if (!revokingAccount.value || revokingKeys.value) return
  revokingKeys.value = true
  try {
    await adminCharityAPI.revokeAccountKeys(revokingAccount.value.id)
    revokingAccount.value = null
    appStore.showSuccess('已吊销该账号的全部公益 Key')
    await refreshAccountData()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, '吊销 Key 失败'))
  } finally {
    revokingKeys.value = false
  }
}

function openAddModal() {
  editingGroup.value = null
  groupModalMode.value = availableBaseGroups.value.length > 0 ? 'existing' : 'create'
  Object.assign(groupForm, {
    group_id: availableBaseGroups.value[0]?.id ?? null,
    create_group_name: '',
    create_group_platform: 'openai',
    display_name: '',
    description: '',
    daily_limit_text: '',
    max_concurrency: 0,
    sort_order: groups.value.length,
    enabled: true
  })
  showGroupModal.value = true
}

function openEditModal(item: CharityAdminGroup) {
  editingGroup.value = item
  Object.assign(groupForm, {
    group_id: item.group_id,
    display_name: item.display_name,
    description: item.description,
    daily_limit_text: item.daily_limit_usd !== null && item.daily_limit_usd > 0 ? String(item.daily_limit_usd) : '',
    max_concurrency: item.max_concurrency,
    sort_order: item.sort_order,
    enabled: item.enabled
  })
  showGroupModal.value = true
}

function closeGroupModal() {
  showGroupModal.value = false
}

function parseOptionalLimit(val: string | number): number | null {
  const s = String(val ?? '').trim()
  if (!s) return null
  const n = Number(s)
  if (!Number.isFinite(n) || n <= 0) return null
  return n
}

async function handleSaveGroup() {
  savingGroup.value = true
  try {
    const dailyLimit = parseOptionalLimit(groupForm.daily_limit_text)
    if (editingGroup.value) {
      await adminCharityAPI.updateGroup(editingGroup.value.id, {
        display_name: groupForm.display_name,
        description: groupForm.description,
        enabled: groupForm.enabled,
        daily_limit_usd: dailyLimit,
        max_concurrency: groupForm.max_concurrency,
        sort_order: groupForm.sort_order
      })
      appStore.showSuccess('公益分组已更新')
    } else {
      await adminCharityAPI.addGroup({
        group_id: groupModalMode.value === 'existing' ? groupForm.group_id : null,
        create_group_name: groupModalMode.value === 'create' ? groupForm.create_group_name : undefined,
        create_group_platform: groupModalMode.value === 'create' ? groupForm.create_group_platform : undefined,
        create_group_description: groupModalMode.value === 'create' ? groupForm.description : undefined,
        display_name: groupForm.display_name,
        description: groupForm.description,
        enabled: groupForm.enabled,
        daily_limit_usd: dailyLimit,
        max_concurrency: groupForm.max_concurrency,
        sort_order: groupForm.sort_order
      })
      appStore.showSuccess('已加入公益池')
    }
    showGroupModal.value = false
    await loadPool()
  } catch (err: unknown) {
    appStore.showError(err instanceof Error ? err.message : '保存公益分组失败')
  } finally {
    savingGroup.value = false
  }
}

async function handleRemoveGroup(item: CharityAdminGroup) {
  if (!window.confirm(`确定将「${item.display_name || item.group_name}」移出公益池？该分组的公益 Key 将无法调用。`)) {
    return
  }
  try {
    await adminCharityAPI.removeGroup(item.id)
    appStore.showSuccess('已移出公益池')
    await loadAll()
  } catch (err: unknown) {
    appStore.showError(err instanceof Error ? err.message : '移出失败')
  }
}

onMounted(() => {
  void loadAll()
})
</script>
