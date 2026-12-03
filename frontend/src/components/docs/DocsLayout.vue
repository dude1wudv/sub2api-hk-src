<!-- The documentation layout follows kiss-kedaya/sub2api 071d6e862 (LGPL-3.0). -->
<template>
  <div class="api-docs" :class="{ 'docs-dark': dark }">
    <a class="docs-skip" href="#docs-content" @click="skipToContent">{{ label('跳到正文', 'Skip to content') }}</a>
    <header class="docs-header">
      <div class="docs-bar">
        <a :href="homeHref" class="docs-brand" @click="followSiteLink($event, homeHref)">
          <slot name="brand-mark"><img v-if="siteLogo" :src="siteLogo" alt="" width="28" height="28" /></slot>
          <strong>{{ siteName }}</strong>
        </a>
        <button class="docs-search-trigger" type="button" :aria-label="label('搜索文档', 'Search documentation')" @click="openSearch">
          <Icon name="search" /><span>{{ label('搜索文档…', 'Search docs…') }}</span><kbd>{{ shortcut }}</kbd>
        </button>
        <nav class="docs-header-links" :aria-label="label('站点导航', 'Site navigation')">
          <a v-if="consoleHref" :href="consoleHref" @click="followSiteLink($event, consoleHref)">{{ consoleLabel || label('API 控制台', 'API console') }}</a>
          <a v-if="modelsHref" :href="modelsHref" @click="followSiteLink($event, modelsHref)">{{ label('模型', 'Models') }}</a>
          <span aria-current="page">{{ label('文档', 'Docs') }}</span>
          <slot name="locale" />
          <button type="button" class="docs-icon-button" :aria-label="label('切换明暗主题', 'Toggle theme')" @click="emit('toggle-theme')">
            <Icon :name="dark ? 'sun' : 'moon'" />
          </button>
        </nav>
      </div>
      <div class="docs-tabs">
        <span class="docs-desktop-title"><Icon name="book" />{{ label('API 文档', 'API docs') }}</span>
        <button class="docs-mobile-title" type="button" aria-controls="docs-sidebar" :aria-expanded="mobileOpen" @click="mobileOpen = !mobileOpen">
          <Icon name="menu" />{{ label('API 文档', 'API docs') }}
        </button>
        <nav :aria-label="label('文档分类', 'Documentation categories')">
          <a v-for="group in groups" :key="group.category" :href="pageHref(group.pages[0].id)" :aria-current="page?.category === group.category ? 'true' : undefined" @click="follow($event, group.pages[0].id)">{{ categoryLabel(group.category) }}</a>
        </nav>
      </div>
    </header>

    <button v-if="mobileOpen" class="docs-backdrop" type="button" :aria-label="label('关闭文档目录', 'Close documentation navigation')" @click="mobileOpen = false" />
    <aside id="docs-sidebar" class="docs-sidebar" :class="{ 'is-open': mobileOpen }" :aria-label="label('文档导航', 'Documentation navigation')">
      <label class="docs-filter">
        <Icon name="search" />
        <input v-model="filter" type="search" name="docs-filter" autocomplete="off" :aria-label="label('筛选文档', 'Filter pages')" :placeholder="label('搜索文档', 'Search docs')" />
      </label>
      <nav class="docs-sidebar-nav">
        <p v-if="!filteredGroups.length" class="docs-empty">{{ label('没有找到相关文档', 'No matching pages') }}</p>
        <div v-for="group in filteredGroups" :key="group.category">
          <button class="docs-group" type="button" :aria-expanded="groupOpen(group.category)" :aria-controls="`docs-group-${group.category}`" @click="toggleGroup(group.category)">
            <strong>{{ categoryLabel(group.category) }}</strong><span>{{ group.pages.length }} <Icon name="chevronRight" /></span>
          </button>
          <ul v-show="groupOpen(group.category)" :id="`docs-group-${group.category}`">
            <li v-for="entry in group.pages" :key="entry.id">
              <a :href="pageHref(entry.id)" :aria-current="entry.id === page?.id ? 'page' : undefined" @click="follow($event, entry.id)">{{ entry.title }}</a>
            </li>
          </ul>
        </div>
      </nav>
    </aside>

    <main v-if="page" id="docs-content" class="docs-main" tabindex="-1">
      <div class="docs-grid">
        <article>
          <header class="docs-article-header">
            <div class="docs-meta">
              <nav class="docs-breadcrumbs" :aria-label="label('面包屑导航', 'Breadcrumbs')">
                <a :href="homeHref" :aria-label="label('首页', 'Home')" @click="followSiteLink($event, homeHref)"><Icon name="home" /></a><Icon name="chevronRight" />
                <a :href="pageHref(categoryPage.id)" @click="follow($event, categoryPage.id)">{{ categoryLabel(page.category) }}</a>
                <Icon name="chevronRight" /><span aria-current="page">{{ page.title }}</span>
              </nav>
              <span class="docs-reading"><Icon name="clock" />{{ label(`约 ${minutes} 分钟阅读`, `${minutes} min read`) }}</span>
            </div>
            <h1>{{ page.title }}</h1>
            <p>{{ page.description }}</p>
            <div v-if="page.quickActions?.length" class="docs-actions">
              <template v-for="action in page.quickActions" :key="action.label">
                <a v-if="actionHref(action)" :href="actionHref(action)" :class="{ 'docs-primary': action.variant === 'primary' }" @click="followAction($event, action)">{{ actionLabel(action) }}<Icon name="arrowRight" /></a>
              </template>
            </div>
          </header>

          <details v-if="page.sections.length > 1" :key="page.id" class="docs-mobile-toc">
            <summary>{{ label('本页目录', 'On this page') }}</summary>
            <nav :aria-label="label('本页目录', 'On this page')">
              <a v-for="section in page.sections" :key="section.id" :href="`#${section.id}`" @click="follow($event, page.id, section.id)">{{ section.title }}</a>
            </nav>
          </details>

          <div v-if="page.summaryCards?.length" class="docs-cards">
            <a v-for="card in page.summaryCards" :key="card.sectionId" :href="`#${card.sectionId}`" @click="follow($event, page.id, card.sectionId)">
              <strong>{{ card.title }} <Icon name="arrowRight" /></strong>
              <div v-if="card.method || card.path" class="docs-card-route"><span v-if="card.method" class="docs-method" :data-method="card.method">{{ card.method }}</span><code v-if="card.path">{{ card.path }}</code></div>
              <p>{{ card.subtitle }}</p>
            </a>
          </div>

          <div class="docs-sections" :class="{ 'docs-stepped': page.stepped }">
            <section v-for="(section, index) in page.sections" :id="section.id" :key="`${page.id}/${section.id}`" class="docs-section">
              <span v-if="page.stepped" class="docs-step" aria-hidden="true">{{ index + 1 }}</span>
              <h2><a :href="`#${section.id}`" @click="follow($event, page.id, section.id)">{{ section.title }}<span aria-hidden="true">#</span></a></h2>
              <div v-if="section.endpoint" class="docs-endpoint">
                <span class="docs-method" :data-method="section.endpoint.method">{{ section.endpoint.method }}</span>
                <code>{{ section.endpoint.path }}</code>
                <span class="docs-auth"><Icon name="key" />{{ section.endpoint.auth === 'apiKey' ? label('API 密钥', 'API key') : label('登录令牌', 'Login token') }}</span>
                <button type="button" class="docs-icon-button" :aria-label="label('复制接口路径', 'Copy endpoint path')" @click="copyEndpoint(section)">
                  <Icon :name="endpointCopied === section.id ? 'check' : 'copy'" />
                </button>
                <small v-if="endpointCopyFailed === section.id" class="docs-endpoint-error" role="status">{{ label('复制失败，请手动复制接口路径。', 'Copy failed. Select the endpoint path to copy it manually.') }}</small>
              </div>
              <p v-for="paragraph in section.paragraphs" :key="paragraph">{{ paragraph }}</p>
              <div v-if="section.note" class="docs-callout" :data-tone="section.noteTone || 'info'">
                <strong>{{ section.noteTitle || noteLabel(section.noteTone) }}</strong>
                <p>{{ section.note }}</p>
              </div>
              <div v-if="section.action && actionHref(section.action)" class="docs-section-action">
                <div><strong>{{ section.action.title }}</strong><p>{{ section.action.description }}</p></div>
                <a class="docs-primary" :href="actionHref(section.action)" @click="followAction($event, section.action)">{{ actionLabel(section.action) }}</a>
              </div>
              <div v-if="section.fields?.length" class="docs-table">
                <table>
                  <thead><tr><th scope="col">{{ label('参数', 'Parameter') }}</th><th scope="col">{{ label('说明', 'Description') }}</th></tr></thead>
                  <tbody><tr v-for="field in section.fields" :key="field.name"><td><code>{{ field.name }}</code><small>{{ field.type }} <span v-if="field.required">{{ label('必填', 'Required') }}</span></small></td><td>{{ field.description }}</td></tr></tbody>
                </table>
              </div>
              <DocsCodeBlock v-if="section.examples" :examples="section.examples" :locale="locale" :preferred="preferredLanguage" @language="preferredLanguage = $event" />
              <ul v-if="section.links?.length" class="docs-related">
                <li v-for="link in section.links" :key="link.label">
                  <a v-if="link.page" :href="pageHref(link.page, link.hash)" @click="follow($event, link.page, link.hash)">{{ link.label }} <Icon name="arrowRight" /></a>
                  <a v-else-if="link.href" :href="link.href" @click="followSiteLink($event, link.href)">{{ link.label }} <Icon name="arrowRight" /></a>
                </li>
              </ul>
              <slot name="section-extra" :section="section" :page="page" />
            </section>
          </div>

          <nav class="docs-pagination" :aria-label="label('相邻文档', 'Adjacent pages')">
            <a v-if="previous" :href="pageHref(previous.id)" @click="follow($event, previous.id)"><small>{{ label('上一篇', 'Previous') }}</small><strong>{{ previous.title }}</strong></a>
            <a v-if="next" class="docs-next" :href="pageHref(next.id)" @click="follow($event, next.id)"><small>{{ label('下一篇', 'Next') }}</small><strong>{{ next.title }}</strong></a>
          </nav>
        </article>

        <aside class="docs-toc" :aria-label="label('本页目录', 'On this page')">
          <nav>
            <strong>{{ label('本页目录', 'On this page') }}</strong>
            <a v-for="section in page.sections" :key="section.id" :href="`#${section.id}`" :aria-current="activeSection === section.id ? 'location' : undefined" @click="follow($event, page.id, section.id)">{{ section.title }}</a>
          </nav>
        </aside>
      </div>
    </main>

    <dialog ref="searchDialog" class="docs-dialog" :aria-label="label('搜索文档', 'Search documentation')" @click.self="searchDialog?.close()">
      <div class="docs-dialog-panel">
        <div class="docs-dialog-input">
          <Icon name="search" />
          <input ref="searchInput" v-model="query" type="search" :placeholder="label('搜索页面、章节、接口…', 'Search pages, headings or endpoints…')" :aria-label="label('搜索关键词', 'Search terms')" @keydown.down.prevent="moveResult(1)" @keydown.up.prevent="moveResult(-1)" @keydown.enter.prevent="openResult" />
          <button type="button" class="docs-icon-button" :aria-label="label('关闭搜索', 'Close search')" @click="searchDialog?.close()"><Icon name="x" /></button>
        </div>
        <p v-if="!results.length" class="docs-empty">{{ label('没有找到相关内容', 'No matches found') }}</p>
        <ul v-else class="docs-results">
          <li v-for="(result, index) in results" :key="`${result.page.id}/${result.section?.id || ''}`">
            <a :href="pageHref(result.page.id, result.section?.id)" :aria-current="resultIndex === index ? 'true' : undefined" @pointerenter="resultIndex = index" @click="follow($event, result.page.id, result.section?.id)">
              <span>{{ result.section?.title || result.page.title }}</span>
              <small>{{ result.section ? result.page.title : categoryLabel(result.page.category) }}</small>
            </a>
          </li>
        </ul>
      </div>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import Icon from '../icons/Icon.vue'
import { copyDocsText } from './copyDocsText'
import DocsCodeBlock from './DocsCodeBlock.vue'
import { DOCS_DEFAULT_PAGE, type DocsCategory, type DocsLanguage, type DocsPage, type DocsQuickAction, type DocsSection, type DocsSectionAction } from './types'

const props = defineProps<{
  pages: DocsPage[]
  locale: string
  siteName: string
  siteLogo?: string
  homeHref: string
  consoleHref?: string
  consoleLabel?: string
  modelsHref?: string
  keyHref?: string
  authenticated?: boolean
  dark: boolean
  legacySections?: Record<string, string>
  routePath?: string
  pushRoute?: (href: string) => void
}>()

const emit = defineEmits<{ 'toggle-theme': [] }>()
const label = (zh: string, en: string) => props.locale.startsWith('zh') ? zh : en
const categories: DocsCategory[] = ['start', 'guides', 'media', 'integrations', 'account', 'reference']
const categoryNames: Record<DocsCategory, [string, string]> = {
  start: ['开始使用', 'Getting started'], guides: ['API 指南', 'API guides'], media: ['图像与视频', 'Images & video'],
  integrations: ['模型接入', 'Integrations'], account: ['密钥与账号', 'Keys & account'], reference: ['API 参考', 'API reference']
}
const categoryLabel = (category: DocsCategory) => label(...categoryNames[category])
const noteNames = { info: ['说明', 'Note'], tip: ['建议', 'Tip'], warning: ['注意', 'Warning'], danger: ['重要警示', 'Important'] } as const
const noteLabel = (tone: DocsSection['noteTone']) => label(...(noteNames[tone || 'info'] as readonly [string, string]))
const shortcut = /Mac|iPhone|iPad/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K'
const location = ref(readLocation())
const page = computed(() => props.pages.find(entry => entry.id === location.value.page) || props.pages[0])
const pageIndex = computed(() => props.pages.indexOf(page.value))
const previous = computed(() => props.pages[pageIndex.value - 1])
const next = computed(() => props.pages[pageIndex.value + 1])
const mobileOpen = ref(false)
const activeSection = ref('')
const endpointCopied = ref('')
const endpointCopyFailed = ref('')
let resetEndpointCopy: ReturnType<typeof setTimeout> | undefined
const preferredLanguage = ref<DocsLanguage>()
const filter = ref('')
const expanded = ref(new Set<DocsCategory>())
const query = ref('')
const searchDialog = ref<HTMLDialogElement>()
const searchInput = ref<HTMLInputElement>()
const resultIndex = ref(0)
const groups = computed(() => categories.map(category => ({ category, pages: props.pages.filter(entry => entry.category === category) })).filter(group => group.pages.length))
const categoryPage = computed(() => groups.value.find(group => group.category === page.value?.category)?.pages[0] || page.value)
const filteredGroups = computed(() => {
  const term = filter.value.trim().toLowerCase()
  if (!term) return groups.value
  return groups.value.map(group => ({
    ...group,
    pages: group.pages.filter(entry => matchesPage(entry, term) || entry.sections.some(section => matchesSection(section, term)))
  })).filter(group => group.pages.length)
})
const minutes = computed(() => {
  const length = page.value?.sections.flatMap(section => section.paragraphs || []).join('').length || 0
  return Math.max(1, Math.ceil(length / (props.locale.startsWith('zh') ? 500 : 1200)))
})
const results = computed(() => {
  const term = query.value.trim().toLowerCase()
  const entries: { page: DocsPage; section?: DocsSection }[] = []
  for (const entry of props.pages) {
    if (matchesPage(entry, term)) entries.push({ page: entry })
    if (!term) continue
    for (const section of entry.sections) {
      if (matchesSection(section, term)) entries.push({ page: entry, section })
    }
  }
  return entries.slice(0, 30)
})

function matchesPage(entry: DocsPage, term: string) {
  return `${entry.title} ${entry.description}`.toLowerCase().includes(term)
}

function matchesSection(section: DocsSection, term: string) {
  const searchable = [section.title, section.endpoint?.path, ...(section.paragraphs || []), section.note, ...(section.fields || []).map(field => field.name)]
  return searchable.some(value => value?.toLowerCase().includes(term))
}

function readLocation() {
  const url = new URL(window.location.href)
  const hash = url.hash.slice(1)
  const legacy = !url.searchParams.has('page') && props.legacySections?.[hash]
  if (typeof legacy === 'string' && legacy) {
    const [page, section = ''] = legacy.split('#')
    return { page, section }
  }
  const sectionPage = hash && props.pages.find(entry => entry.sections.some(section => section.id === hash))
  return { page: url.searchParams.get('page') || (sectionPage ? sectionPage.id : DOCS_DEFAULT_PAGE), section: hash }
}

function pageHref(pageId: string, sectionId = '') {
  return `/docs?page=${encodeURIComponent(pageId)}${sectionId ? `#${encodeURIComponent(sectionId)}` : ''}`
}

function syncLocation() {
  location.value = readLocation()
  const category = page.value?.category
  if (category) expanded.value.add(category)
  void syncScroll()
}

async function syncScroll() {
  await nextTick()
  if (location.value.section) {
    const target = document.getElementById(location.value.section)
    if (target) {
      target.scrollIntoView()
      activeSection.value = location.value.section
      return
    }
  }
  window.scrollTo(0, 0)
  updateActiveSection()
}

function navigate(pageId: string, sectionId = '') {
  mobileOpen.value = false
  searchDialog.value?.close()
  if (location.value.page !== pageId || location.value.section !== sectionId) {
    const href = pageHref(pageId, sectionId)
    if (props.pushRoute) {
      props.pushRoute(href)
      return
    }
    window.history.pushState(null, '', href)
  }
  syncLocation()
}

function isPlainClick(event: MouseEvent) {
  return !event.defaultPrevented && event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
}

function follow(event: MouseEvent, pageId: string, sectionId?: string) {
  if (!isPlainClick(event)) return
  event.preventDefault()
  navigate(pageId, sectionId)
}

function followSiteLink(event: MouseEvent, href: string) {
  if (!props.pushRoute || !href.startsWith('/') || href.startsWith('//') || !isPlainClick(event)) return
  event.preventDefault()
  props.pushRoute(href)
}

function skipToContent(event: MouseEvent) {
  if (!isPlainClick(event)) return
  event.preventDefault()
  document.getElementById('docs-content')?.focus()
}

function groupOpen(category: DocsCategory) {
  return expanded.value.has(category)
}

function toggleGroup(category: DocsCategory) {
  if (groupOpen(category)) expanded.value.delete(category)
  else expanded.value.add(category)
}

function actionHref(action: DocsQuickAction | DocsSectionAction) {
  return action.kind === 'doc' && action.page ? pageHref(action.page) : props.keyHref
}

function actionLabel(action: DocsQuickAction | DocsSectionAction) {
  return props.authenticated ? action.label : action.unauthenticatedLabel || action.label
}

function followAction(event: MouseEvent, action: DocsQuickAction | DocsSectionAction) {
  if (action.kind === 'doc' && action.page) follow(event, action.page)
  else if (props.keyHref) followSiteLink(event, props.keyHref)
}

async function copyEndpoint(section: DocsSection) {
  if (!section.endpoint) return
  clearTimeout(resetEndpointCopy)
  const copied = await copyDocsText(section.endpoint.path)
  endpointCopied.value = copied ? section.id : ''
  endpointCopyFailed.value = copied ? '' : section.id
  if (copied) resetEndpointCopy = setTimeout(() => { endpointCopied.value = '' }, 2000)
}

function updateActiveSection() {
  const sections = page.value?.sections || []
  let current = sections[0]?.id || ''
  for (const section of sections) {
    const element = document.getElementById(section.id)
    if (element && element.getBoundingClientRect().top <= 152) current = section.id
  }
  activeSection.value = current
}

function openSearch() {
  if (!searchDialog.value || searchDialog.value.open) return
  query.value = ''
  resultIndex.value = 0
  searchDialog.value.showModal()
  searchInput.value?.focus()
}

function moveResult(direction: number) {
  if (!results.value.length) return
  resultIndex.value = (resultIndex.value + direction + results.value.length) % results.value.length
  void nextTick(() => searchDialog.value?.querySelector('.docs-results [aria-current="true"]')?.scrollIntoView({ block: 'nearest' }))
}

function openResult() {
  const result = results.value[resultIndex.value]
  if (result) navigate(result.page.id, result.section?.id)
}

function onKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    openSearch()
  }
  if (event.key === 'Escape') mobileOpen.value = false
}

watch(() => page.value?.category, (category) => {
  if (category) expanded.value = new Set([category])
}, { immediate: true })
watch(filter, (value) => {
  expanded.value = new Set(value.trim() ? filteredGroups.value.map(group => group.category) : page.value ? [page.value.category] : [])
})
watch(query, () => { resultIndex.value = 0 })
watch(() => props.routePath, syncLocation)

onMounted(() => {
  if (!props.pushRoute) {
    window.addEventListener('popstate', syncLocation)
    window.addEventListener('hashchange', syncLocation)
  }
  window.addEventListener('scroll', updateActiveSection, { passive: true })
  window.addEventListener('keydown', onKeydown)
  if (location.value.section) void syncScroll()
  else updateActiveSection()
})
onUnmounted(() => {
  clearTimeout(resetEndpointCopy)
  window.removeEventListener('popstate', syncLocation)
  window.removeEventListener('hashchange', syncLocation)
  window.removeEventListener('scroll', updateActiveSection)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<style scoped src="./docsLayout.css"></style>
