export type DocsCategory = 'start' | 'guides' | 'media' | 'integrations' | 'account' | 'reference'
export type DocsLanguage = 'curl' | 'python' | 'node' | 'json' | 'toml' | 'shell'

export interface DocsField {
  name: string
  type: string
  required?: boolean
  description: string
}

export interface DocsEndpoint {
  method: 'GET' | 'POST' | 'PUT' | 'DELETE'
  path: string
  // apiKey: sent with an API key like model requests. session: sent with the login token the web console uses.
  auth: 'apiKey' | 'session'
}

export interface DocsQuickAction {
  kind: 'createKey' | 'manageKeys' | 'doc'
  label: string
  unauthenticatedLabel?: string
  page?: string
  variant?: 'primary' | 'secondary' | 'ghost'
}

export interface DocsSummaryCard {
  sectionId: string
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  badge?: string
  badgeTone?: 'blue' | 'emerald' | 'amber' | 'slate'
  title: string
  subtitle: string
  path?: string
}

export interface DocsSectionAction {
  kind: 'createKey' | 'manageKeys' | 'doc'
  title: string
  description: string
  label: string
  unauthenticatedLabel?: string
  page?: string
}

export interface DocsSection {
  id: string
  title: string
  endpoint?: DocsEndpoint
  paragraphs?: string[]
  note?: string
  noteTone?: 'info' | 'tip' | 'warning' | 'danger'
  noteTitle?: string
  action?: DocsSectionAction
  fields?: DocsField[]
  examples?: Partial<Record<DocsLanguage, string>>
  links?: { label: string; href?: string; page?: string; hash?: string }[]
}

export interface DocsPage {
  id: string
  category: DocsCategory
  title: string
  description: string
  stepped?: boolean
  quickActions?: DocsQuickAction[]
  summaryCards?: DocsSummaryCard[]
  sections: DocsSection[]
}

export const DOCS_DEFAULT_PAGE = 'quick-start'
