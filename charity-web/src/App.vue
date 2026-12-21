<template>
  <div class="kc-stage">
    <div class="page">
      <header class="topbar">
        <div class="brand">
          <div class="brand-mark" aria-hidden="true">
            <span class="brand-mark-disc" />
            <span class="brand-mark-square" />
          </div>
          <div>
            <h1>{{ overview?.site_title || 'XJTU Free AI' }}</h1>
            <p class="brand-sub">
              GitHub 登录后按分组领取专属 Key
            </p>
          </div>
        </div>

        <div class="topbar-actions">
          <template v-if="account">
            <span class="account-badge">
              <img v-if="account.github_avatar_url" :src="account.github_avatar_url" alt="" referrerpolicy="no-referrer" />
              <span>@{{ account.github_login }}</span>
            </span>
            <button type="button" class="btn btn-sm" :disabled="loading || accountBusy" @click="handleLogout">
              退出登录
            </button>
          </template>
          <a v-else-if="overview?.github_oauth_ready" :href="charityGitHubLoginURL" class="btn btn-primary btn-sm">
            GitHub 登录
          </a>
          <a href="/docs" class="btn btn-sm">使用文档</a>
          <button type="button" class="btn btn-sm" :disabled="loading || accountBusy" @click="loadOverview">
            {{ loading ? '刷新中…' : '刷新状态' }}
          </button>
          <button type="button" class="btn btn-sm" @click="toggleTheme">
            {{ theme === 'dark' ? '浅色' : '深色' }}
          </button>
        </div>
      </header>

      <div v-if="overview?.site_notice" class="notice-banner">
        {{ overview.site_notice }}
      </div>

      <div v-if="errorMessage" class="alert-banner">
        {{ errorMessage }}
      </div>
      <div v-if="authErrorMessage" class="alert-banner" role="alert">
        {{ authErrorMessage }}
      </div>

      <div v-if="overview && !overview.enabled" class="alert-banner">
        公益池当前由管理员暂时关闭，请稍后再试。
      </div>

      <!-- Viewport 1: Hero Poster + Orbiting Disc (Single Dominant Motion) -->
      <section class="card hero kc-enter">
        <div class="hero-diagonal-bar" aria-hidden="true" />

        <div class="hero-layout">
          <div class="hero-main">
            <div class="hero-top">
              <div>
                <div class="hero-label">
                  <span class="hero-label-tag">共享额度剩余</span>
                  <span v-if="overview" class="hero-label-date tabular">{{ overview.usage_date }}</span>
                </div>
                <div class="hero-amount">
                  <span class="hero-big tabular">
                    {{ !overview ? '—' : overview.daily_budget_usd > 0 ? formatQuota(overview.remaining_today_usd) : '不限' }}
                  </span>
                  <span v-if="overview && overview.daily_budget_usd > 0" class="hero-cap tabular">
                    上限 {{ formatQuota(overview.daily_budget_usd) }}
                  </span>
                </div>
              </div>

              <div class="countdown-box">
                <div class="countdown-label">额度重置倒计时</div>
                <div class="countdown-val mono tabular">
                  {{ overview ? formatCountdown(remainingSeconds) : '—' }}
                </div>
              </div>
            </div>

            <div
              v-if="overview && overview.daily_budget_usd > 0"
              class="progress-track"
              role="progressbar"
              aria-label="共享额度已用比例"
              :aria-valuenow="Math.round(poolPercent)"
              aria-valuemin="0"
              aria-valuemax="100"
            >
              <div
                class="progress-fill"
                :class="{ warn: poolPercent >= 90 }"
                :style="{ transform: `scaleX(${poolPercent / 100})` }"
              />
            </div>

            <p v-if="overview?.enabled && overview.pool_exhausted" class="pool-status">
              共享额度已用完。使用共享额度的分组将在额度重置后恢复。
              <template v-if="ipQuotaExhausted">当前网络的日额度也已用完。</template>
            </p>
            <div v-if="overview?.enabled && overview.pool_exhausted && availableIndependentGroups.length" class="pool-alternatives">
              <span>仍有独立额度的分组</span>
              <ul>
                <li v-for="group in availableIndependentGroups" :key="group.id">
                  <a :href="`#group-${group.id}`">{{ group.name }}</a>
                </li>
              </ul>
            </div>
            <p v-if="!loading && overview?.enabled && overview.pool_exhausted" class="pool-fallback panel-sub">
              也可前往<a href="https://patrickapi.microedulab.com/">主站</a>注册使用。
            </p>
          </div>

          <div class="hero-kinetic-stage" aria-hidden="true">
            <div class="kc-arc" />
            <div class="kc-orbit-axis" />
            <div class="kc-orbit-arm">
              <div class="kc-orbit-disc">
                <span class="kc-orbit-disc-inner">
                  <span>FREE</span>
                  <span>API</span>
                </span>
              </div>
            </div>
          </div>
        </div>

        <div class="hero-stats">
          <div class="stat-item">
            <span class="stat-label">今日全站用量（含独立分组）</span>
            <span class="stat-value tabular">
              {{ overview ? formatQuota(overview.used_today_usd) : '—' }}
            </span>
          </div>
          <div class="stat-item">
            <span class="stat-label">全站实时并发</span>
            <span class="stat-value tabular">
              {{ overview ? `${overview.current_concurrency} / ${overview.max_concurrency > 0 ? overview.max_concurrency : '不限'}` : '—' }}
            </span>
          </div>
          <div class="stat-item">
            <span class="stat-label">今日全站请求</span>
            <span class="stat-value tabular">
              {{ overview ? `${overview.request_count_today.toLocaleString()} 次` : '—' }}
            </span>
          </div>
          <div class="stat-item">
            <span class="stat-label">额度计价</span>
            <span class="stat-value">按折前原价扣减</span>
          </div>
        </div>
      </section>

      <section v-if="overview && accountLimits" class="card panel account-panel kc-enter-delay">
        <h3>我的公益账户与今日限额</h3>
        <p class="panel-sub">
          同一账号的所有分组 Key 共用日额度、并发和每分钟请求上限。
        </p>
        <div v-if="account" class="account-details">
          <span>GitHub 注册于 {{ formatDate(account.github_created_at) }}</span>
          <span class="pill" :class="{ ok: accountEligible, danger: !accountEligible }">{{ accountStatus }}</span>
          <span v-if="account.status === 'banned' && account.ban_reason">{{ account.ban_reason }}</span>
        </div>
        <p v-else class="panel-sub">
          {{ overview.github_oauth_ready ? '使用 GitHub 登录后即可按组领取专属 Key。' : '暂未开放 GitHub 登录。' }}
          <template v-if="overview.min_github_account_age_days > 0">
            GitHub 账号须注册满 {{ overview.min_github_account_age_days }} 天。
          </template>
        </p>
        <div class="kv-list tabular">
          <div class="kv-item">
            <div class="kv-k">{{ account ? '今日已用 / 账号日限额' : '默认每号日限额' }}</div>
            <div class="kv-v">
              <template v-if="account">{{ formatQuota(account.used_today_usd) }} / </template>
              {{ accountLimits.daily_limit_usd > 0 ? formatQuota(accountLimits.daily_limit_usd) : '不限' }}
            </div>
            <div
              v-if="account && accountLimits.daily_limit_usd > 0"
              class="progress-track thin"
              role="progressbar"
              aria-label="账号日额度使用比例"
              :aria-valuenow="Math.round(accountPercent)"
              aria-valuemin="0"
              aria-valuemax="100"
            >
              <div
                class="progress-fill"
                :class="{ warn: accountPercent >= 90 }"
                :style="{ transform: `scaleX(${accountPercent / 100})` }"
              />
            </div>
          </div>
          <div class="kv-item">
            <div class="kv-k">{{ account ? '实时并发 / 账号并发上限' : '默认每号并发上限' }}</div>
            <div class="kv-v">
              <template v-if="account">{{ account.current_concurrency }} / </template>
              {{ accountLimits.max_concurrency > 0 ? accountLimits.max_concurrency : '不限' }}
            </div>
          </div>
          <div class="kv-item">
            <div class="kv-k">{{ account ? '账号每分钟请求上限' : '默认每号每分钟请求上限' }}</div>
            <div class="kv-v">{{ accountLimits.rpm_limit > 0 ? `${accountLimits.rpm_limit} 次/分` : '不限' }}</div>
          </div>
          <div v-if="account" class="kv-item">
            <div class="kv-k">账号今日请求</div>
            <div class="kv-v">{{ account.request_count_today.toLocaleString() }} 次</div>
          </div>
        </div>
      </section>

      <!-- Viewport 2: 各公益分组卡片 + Pendulum Triangle (Single Dominant Motion) -->
      <div id="groups" class="section-head">
        <div class="section-head-copy">
          <span class="section-kicker">01 / CHANNELS</span>
          <h2>公益通道与专属 API Key</h2>
          <p>所有分组的用量都计入全站用量。共享额度用完时，独立分组仍可使用本组剩余额度。</p>
        </div>
        <div class="kc-pendulum-stage" aria-hidden="true">
          <div class="kc-pendulum-pivot" />
          <div class="kc-pendulum-triangle" />
        </div>
      </div>

      <div v-if="overview && overview.groups.length === 0" class="card panel">
        当前暂未开放可用的公益通道，请稍后再访问。
      </div>

      <section v-else class="groups-grid">
        <article
          v-for="(group, index) in overview?.groups ?? []"
          :key="group.id"
          :id="`group-${group.id}`"
          class="card group-card"
          :class="{ selected: selectedGroupId === group.id }"
        >
          <div class="group-meta-strip">
            <span class="group-index tabular">{{ String(index + 1).padStart(2, '0') }}</span>
            <div class="badges">
              <span class="pill">{{ group.platform }}</span>
              <span v-if="group.responses_only" class="pill">仅 Responses</span>
              <span class="pill mode-pill" :class="{ independent: group.daily_limit_usd }">
                {{ group.daily_limit_usd ? '独立额度' : '共享额度' }}
              </span>
              <span class="pill" :class="{ danger: group.exhausted || ipQuotaExhausted, ok: canCallGroup(group) }">
                {{ groupStatus(group) }}
              </span>
            </div>
          </div>

          <div class="group-header">
            <h3 class="group-title">{{ group.name }}</h3>
            <p v-if="group.description" class="group-desc">{{ group.description }}</p>
          </div>

          <div class="quota-box">
            <div class="quota-row">
              <span>
                <template v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0">
                  本组独立额度
                </template>
                <template v-else>
                  本组使用共享额度
                </template>
              </span>
              <strong class="tabular">
                <template v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0">
                  {{ formatQuota(group.used_today_usd) }} / {{ formatQuota(group.daily_limit_usd) }}
                </template>
                <template v-else>
                  本组已用 {{ formatQuota(group.used_today_usd) }}
                </template>
              </strong>
            </div>

            <div
              v-if="group.daily_limit_usd !== null && group.daily_limit_usd > 0"
              class="progress-track thin"
              role="progressbar"
              :aria-label="`${group.name}额度使用比例`"
              :aria-valuenow="Math.round(computePercent(group.used_today_usd, group.daily_limit_usd))"
              aria-valuemin="0"
              aria-valuemax="100"
            >
              <div
                class="progress-fill"
                :class="{ warn: computePercent(group.used_today_usd, group.daily_limit_usd) >= 90 }"
                :style="{ transform: `scaleX(${computePercent(group.used_today_usd, group.daily_limit_usd) / 100})` }"
              />
            </div>

            <div class="quota-meta tabular">
              <span>
                {{ group.daily_limit_usd ? '本组剩余' : '共享剩余' }}
                <strong>
                  {{ group.remaining_today_usd !== null ? formatQuota(group.remaining_today_usd) : '不限' }}
                </strong>
              </span>
              <span>
                实时并发：{{ group.current_concurrency }} /
                {{ group.max_concurrency > 0 ? group.max_concurrency : '全站上限' }}
              </span>
            </div>
          </div>

          <div class="key-box">
            <template v-if="!account">
              <a v-if="overview?.github_oauth_ready" :href="charityGitHubLoginURL" class="btn btn-primary btn-sm">
                使用 GitHub 登录领取专属 Key
              </a>
              <p v-else class="panel-sub">暂未开放 GitHub 登录</p>
            </template>
            <p v-else-if="!accountEligible" class="panel-sub">{{ accountStatus }}，无法管理本组 Key。</p>
            <p v-else-if="!overview?.enabled || !group.enabled" class="panel-sub">当前暂停管理本组 Key。</p>
            <button
              v-else-if="!group.user_api_key"
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="loading || accountBusy"
              @click="requestKeyAction(group, 'claim')"
            >
              领取本组专属 Key
            </button>
            <template v-else>
              <div class="key-line">
                <code class="key-value">
                  {{ revealedKeys[group.group_id] ? group.user_api_key : maskAPIKey(group.user_api_key) }}
                </code>
              </div>
              <p v-if="group.user_api_key_created_at" class="key-created">
                签发于 {{ formatDate(group.user_api_key_created_at) }}
              </p>
              <div class="key-actions">
                <button type="button" class="btn btn-primary btn-sm" :disabled="loading || accountBusy" @click="requestKeyAction(group, 'copy')">
                  复制 Key
                </button>
                <button type="button" class="btn btn-sm" :disabled="loading || accountBusy" @click="requestKeyAction(group, 'reveal')">
                  {{ revealedKeys[group.group_id] ? '隐藏' : '显示完整 Key' }}
                </button>
                <button type="button" class="btn btn-sm" :disabled="loading || accountBusy" @click="requestKeyAction(group, 'guide')">
                  {{ guideKeyGroupId === group.group_id ? '已填入接入指南' : '填入接入指南' }}
                </button>
                <button type="button" class="btn btn-sm" :disabled="loading || accountBusy" @click="requestKeyAction(group, 'reset')">
                  重置 Key
                </button>
              </div>
            </template>
          </div>

          <!-- 可用模型与折前 1x 单价 -->
          <div>
            <button
              type="button"
              class="models-toggle"
              :aria-expanded="!!expandedModels[group.id]"
              @click="toggleModels(group.id)"
            >
              {{
                expandedModels[group.id]
                  ? group.models.length ? '收起模型与价格' : '收起模型获取方式'
                  : group.models.length ? `查看模型与价格（${group.models.length} 个）` : '查看模型获取方式'
              }}
            </button>

            <template v-if="expandedModels[group.id]">
              <div
                v-if="group.models.length"
                class="models-table-wrap"
                role="region"
                :aria-label="`${group.name}的模型价格`"
                tabindex="0"
              >
                <table class="models-table">
                  <caption>每百万 token 的折前价格</caption>
                  <thead>
                    <tr>
                      <th scope="col">模型</th>
                      <th scope="col">输入</th>
                      <th scope="col">输出</th>
                      <th scope="col">缓存读取</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="m in group.models" :key="`${m.platform}:${m.name}`">
                      <td class="mono">{{ m.name }}</td>
                      <td class="tabular">{{ formatPricePerMillion(m.input_price_per_million, m.price_currency) }}</td>
                      <td class="tabular">{{ formatPricePerMillion(m.output_price_per_million, m.price_currency) }}</td>
                      <td class="tabular">{{ formatPricePerMillion(m.cache_read_per_million, m.price_currency) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p v-else class="models-empty">用本组专属 Key 请求 <code>/v1/models</code>，查看当前可用模型。</p>
            </template>
          </div>
        </article>
      </section>

      <!-- 当前网络状态 + Key 状态查询 -->
      <section class="two-col">
        <div class="card panel">
          <h3>当前网络（IP）今日状态</h3>
          <p class="panel-sub">
            当前公网 IP：<code>{{ overview?.ip_status.masked_ip || '—' }}</code>。如果多人共用同一个公网 IP，下方会显示大家的总用量。
          </p>
          <div class="kv-list tabular">
            <div class="kv-item">
              <div class="kv-k">今日已用（折前）</div>
              <div class="kv-v">{{ overview ? formatQuota(overview.ip_status.used_today_usd) : '—' }}</div>
            </div>
            <div class="kv-item">
              <div class="kv-k">单 IP 日限额</div>
              <div v-if="overview" class="kv-v">
                {{ overview.ip_status.daily_limit_usd > 0 ? formatQuota(overview.ip_status.daily_limit_usd) : '不限' }}
              </div>
              <div v-else class="kv-v">—</div>
            </div>
            <div class="kv-item">
              <div class="kv-k">单 IP 并发 / 上限</div>
              <div v-if="overview" class="kv-v">
                {{ overview.ip_status.current_concurrency }} /
                {{ overview.ip_status.max_concurrency > 0 ? overview.ip_status.max_concurrency : '不限' }}
              </div>
              <div v-else class="kv-v">—</div>
            </div>
            <div class="kv-item">
              <div class="kv-k">单 IP 每分钟请求上限</div>
              <div v-if="overview" class="kv-v">
                {{ overview.ip_status.rpm_limit > 0 ? `${overview.ip_status.rpm_limit} 次/分` : '不限' }}
              </div>
              <div v-else class="kv-v">—</div>
            </div>
          </div>
        </div>

        <div class="card panel">
          <h3>查询 Key 实时状态</h3>
          <p class="panel-sub">粘贴公益专属 Key，查看有效状态、分组额度和所属账号用量。</p>
          <form class="lookup-form" @submit.prevent="handleLookupKey">
            <input
              v-model="lookupInput"
              type="text"
              class="input mono"
              placeholder="sk-free-..."
              aria-label="公益专属 Key"
              autocomplete="off"
              spellcheck="false"
            />
            <button type="submit" class="btn btn-primary" :disabled="lookupLoading || !lookupInput.trim()">
              {{ lookupLoading ? '查询中…' : '查询' }}
            </button>
          </form>

          <div v-if="lookupResult" class="lookup-result">
            <template v-if="!lookupResult.found">
              未找到该公益 Key，请检查是否已完整复制，或登录后查看该分组的专属 Key。
            </template>
            <template v-else>
              <div>
                <strong>{{ lookupResult.group_name }}</strong>
                （状态：
                <strong :class="lookupResult.status === 'active' ? 'status-ok' : 'status-danger'">
                  {{ keyLookupLabels[lookupResult.status] }}
                </strong>
                ）
              </div>
              <dl class="lookup-quota tabular">
                <div>
                  <dt>{{ lookupResult.group_daily_limit_usd ? '本组独立额度剩余' : '共享额度剩余' }}</dt>
                  <dd>{{ lookupResult.group_remaining_usd === null ? '不限' : formatQuota(lookupResult.group_remaining_usd) }}</dd>
                </div>
                <template v-if="lookupResult.account_used_today_usd != null">
                  <div>
                    <dt>账号日额度剩余</dt>
                    <dd>
                      {{ lookupResult.account_remaining_usd == null ? '不限' : formatQuota(lookupResult.account_remaining_usd) }}
                    </dd>
                  </div>
                  <div>
                    <dt>账号今日已用 / 日限额</dt>
                    <dd>
                      {{ formatQuota(lookupResult.account_used_today_usd) }} /
                      {{ lookupResult.account_daily_limit_usd ? formatQuota(lookupResult.account_daily_limit_usd) : '不限' }}
                    </dd>
                  </div>
                </template>
                <div>
                  <dt>本组今日已用</dt>
                  <dd>
                    {{ formatQuota(lookupResult.group_used_today_usd) }}
                    <template v-if="lookupResult.group_daily_limit_usd">/ {{ formatQuota(lookupResult.group_daily_limit_usd) }}</template>
                  </dd>
                </div>
              </dl>
            </template>
          </div>
        </div>
      </section>

      <!-- Viewport 3: 快速接入指南 + Marching Blocks (Single Dominant Motion) -->
      <div class="section-head">
        <div class="section-head-copy">
          <span class="section-kicker">02 / INTEGRATION</span>
          <h2>快速接入指南</h2>
          <p>
            <template v-if="activeGroup">
              <strong>{{ activeGroup.name }}</strong>（{{ activeGroup.daily_limit_usd ? '独立额度' : '共享额度' }}）
            </template>
            <template v-else-if="overview">当前没有可生成接入配置的分组。</template>
          </p>
        </div>
        <div class="kc-marching-stage" aria-hidden="true">
          <span class="kc-march-block b1" />
          <span class="kc-march-block b2" />
          <span class="kc-march-block b3" />
          <span class="kc-march-block b4" />
        </div>
      </div>

      <section v-if="activeGroup" class="card panel guide-panel">
        <div class="guide-diagonal-accent" aria-hidden="true" />
        <p v-if="activeGroup.responses_only" class="panel-sub">
          {{ responsesOnlyInstructions }}
          <a href="/docs?page=responses#responses">查看 Responses 文档</a>
        </p>
        <p v-if="!activeGuideKey" class="panel-sub">
          领取本组专属 Key 后，点击「填入接入指南」，用你的 Key 替换示例中的占位符。
        </p>
        <div class="tabs">
          <button
            v-for="tab in availableClientTabs"
            :key="tab.id"
            type="button"
            class="tab"
            :class="{ active: activeClient === tab.id }"
            :aria-pressed="activeClient === tab.id"
            @click="selectedClient = tab.id"
          >
            {{ tab.label }}
          </button>
        </div>

        <div class="code-block" role="region" aria-label="接入代码示例" tabindex="0">
          <pre><code>{{ activeSnippet }}</code></pre>
        </div>

        <div class="guide-actions">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!!activeGuideKey && (loading || accountBusy)"
            @click="copySnippet"
          >
            复制代码片段
          </button>
        </div>
      </section>

      <footer class="footer">
        <span>本站仅用于公益与技术学习交流 · 请合理使用，避免恶意并发与自动化刷量</span>
        <span class="footer-marks" aria-hidden="true">
          <span class="footer-mark-disc" />
          <span class="footer-mark-tri" />
          <span class="footer-mark-sq" />
        </span>
      </footer>

      <dialog
        ref="keyInstructionsDialog"
        class="card panel key-instructions"
        aria-labelledby="key-instructions-title"
        @cancel.prevent="dismissKeyInstructions"
      >
        <h3 id="key-instructions-title" tabindex="-1" autofocus>
          {{ pendingKeyAction?.action === 'reset' ? '重置专属 Key' : '专属 Key 使用说明' }}
        </h3>
        <p class="panel-sub">{{ pendingGroup?.name }}</p>
        <p v-if="pendingKeyAction?.action === 'reset'" class="status-danger">
          重置后，旧 Key 会立即失效。请用新 Key 更新正在使用的客户端。
        </p>
        <ul v-else>
          <li v-for="instruction in personalKeyInstructions" :key="instruction">{{ instruction }}</li>
          <template v-if="pendingGroup?.responses_only">
            <li>{{ responsesOnlyInstructions }}</li>
            <li>{{ responsesRequestInstructions }}</li>
            <li v-if="pendingKeyAction?.action === 'claim' && pendingGroup.platform === 'openai'">
              GPT 请求的输入上下文超过 272,000 token 时，按长上下文规则计费。
            </li>
          </template>
        </ul>
        <p v-if="pendingKeyAction?.action !== 'reset'" class="instruction-links">
          <a href="/docs?page=quick-start#quickstart" target="_blank" rel="noopener">完整使用文档（新标签页）</a>
          <a
            v-if="pendingGroup?.responses_only"
            href="/docs?page=responses#responses"
            target="_blank"
            rel="noopener"
          >Responses 示例（新标签页）</a>
          <a
            v-else-if="pendingGroup?.platform === 'anthropic'"
            href="/docs?page=protocols#anthropic-messages"
            target="_blank"
            rel="noopener"
          >Anthropic Messages 示例（新标签页）</a>
          <a
            v-else-if="pendingGroup?.platform === 'openai'"
            href="/docs?page=chat-completions#chat"
            target="_blank"
            rel="noopener"
          >Chat Completions 示例（新标签页）</a>
        </p>
        <label class="read-confirmation">
          <input v-model="readConfirmed" type="checkbox" />
          {{ pendingKeyAction?.action === 'reset' ? '我确认旧 Key 将立即失效' : '我已阅读并理解以上说明' }}
        </label>
        <div class="dialog-actions">
          <button type="button" class="btn btn-sm" @click="dismissKeyInstructions">取消</button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="!readConfirmed || !pendingGroup || loading || accountBusy"
            @click="confirmKeyInstructions"
          >
            {{ keyActionLabels[pendingKeyAction?.action ?? 'copy'] }}
          </button>
        </div>
      </dialog>

      <div v-if="toastMessage" class="toast" role="status">{{ toastMessage }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useCharityTheme } from './useCharityTheme'
import {
  personalKeyInstructions,
  responsesOnlyInstructions,
  responsesRequestInstructions
} from './charityDocs'
import {
  charityGitHubLoginURL,
  claimCharityGroupKey,
  fetchCharityOverview,
  logoutCharity,
  lookupCharityKeyStatus,
  resetCharityGroupKey,
  type CharityKeyLookupResult,
  type CharityPublicGroup,
  type CharityPublicOverview
} from './api'
import {
  buildIntegrationSnippet,
  computePercent,
  formatCountdown,
  formatPricePerMillion,
  formatQuota,
  maskAPIKey,
  type IntegrationClient
} from './utils'

type KeyAction = 'claim' | 'copy' | 'reveal' | 'guide' | 'copySnippet' | 'reset'

const keyActionLabels: Record<KeyAction, string> = {
  claim: '确认并领取 Key',
  copy: '确认并复制 Key',
  reveal: '确认并显示 Key',
  guide: '确认并填入指南',
  copySnippet: '确认并复制代码',
  reset: '确认重置 Key'
}

const authErrorLabels: Record<string, string> = {
  oauth_unavailable: '暂未开放 GitHub 登录，请稍后再试。',
  oauth_failed: 'GitHub 登录失败，请重新授权。',
  login_expired: '登录已过期，请重新使用 GitHub 登录。',
  account_too_new: 'GitHub 账号注册时间不足，请达到首页的注册天数要求后再试。',
  account_banned: '该公益账号已封禁，无法领取或使用专属 Key。'
}

const keyLookupLabels: Record<CharityKeyLookupResult['status'], string> = {
  active: '有效',
  revoked: '已重置作废或吊销',
  banned: '账号已封禁',
  disabled: '分组已停用',
  not_found: '未找到'
}

const overview = ref<CharityPublicOverview | null>(null)
const loading = ref(false)
const accountBusy = ref(false)
const errorMessage = ref('')
const authErrorMessage = ref('')
const remainingSeconds = ref(0)
const selectedGroupId = ref<number | null>(null)
const guideKeyGroupId = ref<number | null>(null)
const revealedKeys = reactive<Record<number, boolean>>({})
const keyInstructionsDialog = ref<HTMLDialogElement | null>(null)
const pendingKeyAction = ref<{ groupId: number; action: KeyAction } | null>(null)
const readConfirmed = ref(false)
const expandedModels = reactive<Record<number, boolean>>({})
const selectedClient = ref<IntegrationClient>('claude_code')
const lookupInput = ref('')
const lookupLoading = ref(false)
const lookupResult = ref<CharityKeyLookupResult | null>(null)
const toastMessage = ref('')
const { theme, toggleTheme } = useCharityTheme()

let countdownTimer: number | null = null
let toastTimer: number | null = null

const clientTabs: Array<{ id: IntegrationClient; label: string }> = [
  { id: 'claude_code', label: 'Claude Code' },
  { id: 'codex', label: 'OpenAI Codex' },
  { id: 'python', label: 'Python OpenAI SDK' },
  { id: 'curl', label: 'cURL' },
  { id: 'cherry', label: 'Cherry Studio / 通用' }
]

const siteOrigin = computed(() => {
  if (typeof window !== 'undefined' && window.location?.origin) {
    return window.location.origin
  }
  return 'https://free.xjtu.shop'
})

const poolPercent = computed(() => {
  if (!overview.value) return 0
  return computePercent(overview.value.used_today_usd, overview.value.daily_budget_usd)
})

const account = computed(() => overview.value?.account ?? null)
const accountLimits = computed(() => account.value ?? overview.value?.default_account_limits)
const accountEligible = computed(() => account.value?.status === 'active' && account.value.eligible)
const accountPercent = computed(() => account.value ? computePercent(account.value.used_today_usd, account.value.daily_limit_usd) : 0)
const accountStatus = computed(() => {
  if (account.value?.status === 'banned') return '账号已封禁'
  if (accountEligible.value) return '符合领取资格'
  const minDays = overview.value?.min_github_account_age_days ?? 0
  return minDays > 0 ? `GitHub 账号注册未满 ${minDays} 天` : '当前账号暂不符合领取资格'
})

const ipQuotaExhausted = computed(() => {
  const ip = overview.value?.ip_status
  return !!ip && ip.daily_limit_usd > 0 && ip.used_today_usd >= ip.daily_limit_usd
})

const availableIndependentGroups = computed(() => (overview.value?.groups ?? []).filter((group) => group.daily_limit_usd && canCallGroup(group)))
const guideGroups = computed(() => (overview.value?.groups ?? []).filter((group) => group.enabled))
const activeGroup = computed(() => guideGroups.value.find((group) => group.id === selectedGroupId.value) ?? guideGroups.value[0])

const availableClientTabs = computed(() => (
  activeGroup.value?.responses_only ? clientTabs.filter((tab) => tab.id !== 'claude_code') : clientTabs
))
const activeClient = computed(() => (
  availableClientTabs.value.some((tab) => tab.id === selectedClient.value) ? selectedClient.value : 'curl'
))
const pendingGroup = computed(() => overview.value?.groups.find((group) => group.group_id === pendingKeyAction.value?.groupId))
const activeGuideKey = computed(() => {
  const group = activeGroup.value
  return group && canManageKey(group) && guideKeyGroupId.value === group.group_id ? group.user_api_key ?? '' : ''
})

const activeSnippet = computed(() => {
  const group = activeGroup.value
  return buildIntegrationSnippet(activeClient.value, siteOrigin.value, activeGuideKey.value, group?.models[0]?.name ?? '', group?.responses_only)
})

function showToast(msg: string) {
  toastMessage.value = msg
  if (toastTimer !== null) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    toastMessage.value = ''
  }, 2400)
}

function formatDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleDateString('zh-CN', { timeZone: 'Asia/Shanghai' })
}

async function requestKeyAction(group: CharityPublicGroup, action: KeyAction) {
  if (!canManageKey(group) || loading.value || accountBusy.value) return
  if (action === 'reveal' && revealedKeys[group.group_id]) {
    delete revealedKeys[group.group_id]
    return
  }
  pendingKeyAction.value = { groupId: group.group_id, action }
  readConfirmed.value = false
  await nextTick()
  const dialog = keyInstructionsDialog.value
  if (dialog && !dialog.open) dialog.showModal()
}

function dismissKeyInstructions() {
  keyInstructionsDialog.value?.close()
  pendingKeyAction.value = null
  readConfirmed.value = false
}

async function confirmKeyInstructions() {
  const group = pendingGroup.value
  const action = pendingKeyAction.value?.action
  if (!readConfirmed.value || !group || !action || !canManageKey(group) || loading.value || accountBusy.value) return
  dismissKeyInstructions()
  if (action === 'claim' || action === 'reset') {
    await changeGroupKey(group, action)
    return
  }
  if (!group.user_api_key) return
  if (action === 'reveal') {
    revealedKeys[group.group_id] = true
  } else if (action === 'guide') {
    setGuideGroup(group)
    guideKeyGroupId.value = group.group_id
    showToast('已将本组专属 Key 填入下方接入指南')
  } else if (action === 'copySnippet') {
    if (activeGroup.value?.group_id === group.group_id && activeGuideKey.value) {
      await copyValue(activeSnippet.value, '已复制接入配置')
    }
  } else {
    await copyValue(group.user_api_key, `已复制「${group.name}」专属 Key`)
  }
}

function copySnippet() {
  if (activeGroup.value && activeGuideKey.value) {
    void requestKeyAction(activeGroup.value, 'copySnippet')
  } else {
    void copyValue(activeSnippet.value, '已复制接入配置')
  }
}

async function changeGroupKey(group: CharityPublicGroup, action: 'claim' | 'reset') {
  accountBusy.value = true
  errorMessage.value = ''
  try {
    const changeKey = action === 'claim' ? claimCharityGroupKey : resetCharityGroupKey
    const key = await changeKey(group.group_id)
    group.user_api_key = key.api_key
    group.user_api_key_created_at = key.created_at
    hideGroupKey(group.group_id)
    if (action === 'reset') clearLookup()
    showToast(action === 'claim' ? '已领取本组专属 Key' : '已重置本组 Key，旧 Key 已失效')
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : '操作失败，请刷新状态后重试。'
    await refreshAfterAccountError()
  } finally {
    accountBusy.value = false
  }
}

function toggleModels(id: number) {
  expandedModels[id] = !expandedModels[id]
}

function canManageKey(group: CharityPublicGroup) {
  return accountEligible.value && overview.value?.enabled && group.enabled
}

function canCallGroup(group: CharityPublicGroup) {
  return !!(overview.value?.enabled && group.enabled && !group.exhausted && !ipQuotaExhausted.value)
}

function groupStatus(group: CharityPublicGroup) {
  if (!overview.value?.enabled || !group.enabled) return '服务暂停'
  if (group.exhausted) return group.exhausted_reason === 'group_limit_exhausted' ? '独立额度已用完' : '共享额度已用完'
  if (ipQuotaExhausted.value) return '当前网络额度已用完'
  return '有额度'
}

function setGuideGroup(group: CharityPublicGroup | undefined) {
  selectedGroupId.value = group?.id ?? null
  selectedClient.value = group?.responses_only ? 'codex' : group?.platform === 'anthropic' ? 'claude_code' : 'curl'
}

async function copyValue(value: string, successText: string) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    showToast(successText)
  } catch {
    showToast('复制失败，请手动选中复制')
  }
}

function hideGroupKey(groupId: number) {
  delete revealedKeys[groupId]
  if (guideKeyGroupId.value === groupId) guideKeyGroupId.value = null
}

function clearLookup() {
  lookupInput.value = ''
  lookupResult.value = null
}

function applyOverview(data: CharityPublicOverview) {
  const previous = overview.value
  const changedAccount = previous?.account?.github_login !== data.account?.github_login
  if (changedAccount) clearLookup()
  for (const group of previous?.groups ?? []) {
    const updatedGroup = data.groups.find((item) => item.group_id === group.group_id)
    if (changedAccount || !data.account?.eligible || data.account.status !== 'active' || !data.enabled ||
        !updatedGroup?.enabled || updatedGroup.user_api_key !== group.user_api_key ||
        updatedGroup.responses_only !== group.responses_only) {
      hideGroupKey(group.group_id)
    }
  }
  overview.value = data
  remainingSeconds.value = Math.max(0, Math.floor(data.seconds_until_reset || 0))
  if (data.site_title) document.title = `${data.site_title} · 公益 API`
  if (selectedGroupId.value !== (activeGroup.value?.id ?? null)) setGuideGroup(activeGroup.value)
}

async function refreshAfterAccountError() {
  try {
    applyOverview(await fetchCharityOverview())
  } catch {
    errorMessage.value += ' 刷新状态失败，请稍后重试。'
  }
}

async function loadOverview() {
  if (loading.value || accountBusy.value) return
  loading.value = true
  errorMessage.value = ''
  try {
    applyOverview(await fetchCharityOverview())
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : '加载公益池状态失败，请稍后刷新'
  } finally {
    loading.value = false
  }
}

async function handleLogout() {
  if (loading.value || accountBusy.value) return
  accountBusy.value = true
  errorMessage.value = ''
  try {
    await logoutCharity()
    const current = overview.value
    if (current) {
      applyOverview({
        ...current,
        account: null,
        groups: current.groups.map((group) => ({ ...group, user_api_key: null, user_api_key_created_at: null }))
      })
    }
    dismissKeyInstructions()
    authErrorMessage.value = ''
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : '退出登录失败，请重试。'
    await refreshAfterAccountError()
    return
  } finally {
    accountBusy.value = false
  }
  await loadOverview()
}

async function handleLookupKey() {
  const key = lookupInput.value.trim()
  if (!key || lookupLoading.value) return
  lookupLoading.value = true
  lookupResult.value = null
  try {
    const result = await lookupCharityKeyStatus(key)
    if (lookupInput.value.trim() === key) lookupResult.value = result
  } catch (err: unknown) {
    showToast(err instanceof Error ? err.message : '查询失败')
  } finally {
    lookupLoading.value = false
  }
}

onMounted(() => {
  const url = new URL(window.location.href)
  const authError = url.searchParams.get('auth_error')
  if (authError !== null) {
    authErrorMessage.value = Object.hasOwn(authErrorLabels, authError) ? authErrorLabels[authError] : authErrorLabels.oauth_failed
    url.searchParams.delete('auth_error')
    window.history.replaceState(window.history.state, '', url)
  }
  void loadOverview()
  countdownTimer = window.setInterval(() => {
    if (remainingSeconds.value > 0) {
      remainingSeconds.value -= 1
      if (remainingSeconds.value === 0) void loadOverview()
    }
  }, 1000)
})

onUnmounted(() => {
  if (countdownTimer !== null) window.clearInterval(countdownTimer)
  if (toastTimer !== null) window.clearTimeout(toastTimer)
})
</script>

<style scoped>
.key-instructions {
  width: min(560px, calc(100% - 32px));
  max-height: calc(100% - 32px);
  color: var(--ink);
  border: 3px solid var(--ink);
  border-top: 10px solid var(--color-red);
  border-radius: 0;
}

.key-instructions::backdrop {
  background: rgb(23 19 14 / 72%);
}

.key-instructions ul {
  margin: 16px 0;
  padding-inline-start: 1.3em;
}

.key-instructions li + li {
  margin-top: 8px;
}

.instruction-links,
.dialog-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
}

.instruction-links a,
.panel-sub a {
  color: var(--link);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.read-confirmation {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-top: 16px;
  font-weight: var(--font-weight-black);
}

.read-confirmation input {
  accent-color: var(--color-red);
}

.dialog-actions {
  justify-content: flex-end;
  margin-top: 20px;
}
</style>
