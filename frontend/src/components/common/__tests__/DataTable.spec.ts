import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import DataTable from '../DataTable.vue'
import { UiSelect } from '@/ui'
import { MOBILE_CONTENT_QUERY } from '@/utils/responsive'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key
  })
}))

const stubDesktopMatchMedia = () => {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: query !== MOBILE_CONTENT_QUERY,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn()
    }))
  })
}

const stubMobileMatchMedia = () => {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: query === MOBILE_CONTENT_QUERY,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn()
    }))
  })
}

describe('DataTable', () => {
  beforeEach(() => {
    stubDesktopMatchMedia()
    localStorage.clear()
  })

  it('keeps a visual affordance for horizontally scrollable desktop tables', () => {
    const source = readFileSync(resolve(process.cwd(), 'src/components/common/DataTable.vue'), 'utf8')
    expect(source).toContain('class="table-wrapper-shell"')
    expect(source).toContain('@scroll="updateScrollState"')
    expect(source).toContain('class="table-scroll-affordance"')
    expect(source).toContain('canScrollRight')
  })

  it('renders paired sort arrows and highlights the active direction', async () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [
          { key: 'name', label: 'Name', sortable: true },
          { key: 'created_at', label: 'Created', sortable: true }
        ],
        data: [
          { id: 1, name: 'Beta', created_at: '2026-01-02T00:00:00Z' },
          { id: 2, name: 'Alpha', created_at: '2026-01-01T00:00:00Z' }
        ],
        defaultSortKey: 'name',
        defaultSortOrder: 'asc'
      },
      slots: {
        'header-name': '<span data-test="custom-name-header">Name</span>'
      }
    })

    await wrapper.vm.$nextTick()

    const nameHeader = wrapper.findAll('th')[0]
    expect(nameHeader.find('[data-test="custom-name-header"]').exists()).toBe(true)
    expect(nameHeader.attributes('aria-sort')).toBe('ascending')
    expect(nameHeader.attributes('tabindex')).toBe('0')
    expect(nameHeader.attributes('aria-label')).toContain('common.sortBy')
    expect(nameHeader.findAll('svg')).toHaveLength(2)
    expect(nameHeader.findAll('svg')[0].classes()).toContain('text-primary-600')
    expect(nameHeader.findAll('svg')[1].classes()).toContain('text-gray-300')

    await nameHeader.trigger('click')
    await wrapper.vm.$nextTick()

    expect(nameHeader.attributes('aria-sort')).toBe('descending')
    expect(nameHeader.findAll('svg')[0].classes()).toContain('text-gray-300')
    expect(nameHeader.findAll('svg')[1].classes()).toContain('text-primary-600')
  })

  it('sorts a column from Enter or Space without requiring a mouse click', async () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name', sortable: true }],
        data: [{ id: 1, name: 'Alpha' }]
      }
    })

    const header = wrapper.get('th')
    await header.trigger('keydown', { key: 'Enter' })
    await header.trigger('keydown', { key: ' ' })

    expect(header.attributes('aria-sort')).toBe('descending')
    wrapper.unmount()
  })

  it('activates clickable rows with Enter and Space from the keyboard', async () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: [{ id: 1, name: 'Alpha' }],
        rowKey: 'id',
        clickableRows: true
      }
    })

    const row = wrapper.get('tbody tr[data-index="0"]')
    expect(row.attributes('tabindex')).toBe('0')
    await row.trigger('keydown', { key: 'Enter' })
    await row.trigger('keydown', { key: ' ' })

    expect(wrapper.emitted('rowClick')).toEqual([[{ id: 1, name: 'Alpha' }], [{ id: 1, name: 'Alpha' }]])
    wrapper.unmount()
  })

  it('keeps nested action controls from triggering a clickable row', async () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }, { key: 'actions', label: 'Actions' }],
        data: [{ id: 1, name: 'Alpha' }],
        rowKey: 'id',
        clickableRows: true
      },
      slots: {
        'cell-actions': '<button type="button">Edit</button>'
      }
    })

    await wrapper.get('tbody tr[data-index="0"] button').trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('rowClick')).toBeUndefined()
    wrapper.unmount()
  })

  it('sorts mobile cards through the server, persists the choice and shares it with desktop headers', async () => {
    stubMobileMatchMedia()
    const columns = [
      { key: 'name', label: 'Name', sortable: true },
      { key: 'id', label: 'ID', sortable: true },
      { key: 'platform_type', label: 'Platform / Type', sortable: true },
      { key: 'actions', label: 'Actions', sortable: false }
    ]
    const props = {
      columns,
      data: [{ id: 1, name: 'Beta' }, { id: 2, name: 'Alpha' }],
      serverSideSort: true,
      mobileSort: true,
      defaultSortKey: 'name',
      sortStorageKey: 'account-table-sort'
    }
    const wrapper = mount(DataTable, { props })
    await flushPromises()

    const picker = wrapper.get('[data-test="mobile-sort-key"]').getComponent(UiSelect)
    expect(picker.props('modelValue')).toBe('name')
    expect((picker.props('options') as Array<{ value: string }>).map(option => option.value)).toEqual(['name', 'id', 'platform_type'])
    picker.vm.$emit('update:modelValue', 'id')
    await flushPromises()
    expect(wrapper.emitted('sort')?.at(-1)).toEqual(['id', 'asc'])

    await wrapper.get('[data-test="mobile-sort-order"]').trigger('click')
    expect(wrapper.emitted('sort')?.at(-1)).toEqual(['id', 'desc'])
    expect(wrapper.get('[data-test="mobile-sort-order"]').attributes('aria-label')).toBe('common.switchToAscending')
    picker.vm.$emit('update:modelValue', 'platform_type')
    await flushPromises()
    expect(wrapper.emitted('sort')?.at(-1)).toEqual(['platform_type', 'desc'])
    expect(JSON.parse(localStorage.getItem('account-table-sort')!)).toEqual({ key: 'platform_type', order: 'desc' })
    expect((wrapper.vm as any).sortedData).toEqual(props.data)

    const media = vi.mocked(window.matchMedia).mock.results.at(-1)!.value
    const change = media.addEventListener.mock.calls.find(([event]: [string]) => event === 'change')[1]
    change({ matches: false })
    await flushPromises()
    expect(wrapper.find('[data-test="mobile-sort"]').exists()).toBe(false)
    expect(wrapper.findAll('th')[2].attributes('aria-sort')).toBe('descending')
    wrapper.unmount()

    const restored = mount(DataTable, { props })
    await flushPromises()
    expect(restored.get('[data-test="mobile-sort-key"]').getComponent(UiSelect).props('modelValue')).toBe('platform_type')
    expect(restored.get('[data-test="mobile-sort-order"]').text()).toBe('common.descending')
    expect(restored.emitted('sort')).toBeUndefined()
    restored.unmount()
  })

  it('keeps the optional mobile sort controls out of other lists and disables them while loading', async () => {
    stubMobileMatchMedia()
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name', sortable: true }],
        data: [],
        defaultSortKey: 'name'
      }
    })
    await flushPromises()
    expect(wrapper.find('[data-test="mobile-sort"]').exists()).toBe(false)
    await wrapper.setProps({ mobileSort: true, loading: true })
    expect(wrapper.get('[data-test="mobile-sort-key"]').getComponent(UiSelect).props('disabled')).toBe(true)
    expect(wrapper.get<HTMLButtonElement>('[data-test="mobile-sort-order"]').element.disabled).toBe(true)
    wrapper.unmount()
  })

  it('renders every row with no virtual padding spacer for small datasets (virtualization off)', async () => {
    const data = Array.from({ length: 8 }, (_, i) => ({ id: i + 1, name: `Row ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data
      }
    })

    await wrapper.vm.$nextTick()

    // Virtualization is OFF for a small list…
    expect((wrapper.vm as any).shouldVirtualize).toBe(false)
    // …every row is in the DOM…
    expect(wrapper.findAll('tbody tr[data-index]')).toHaveLength(data.length)
    // …and there are no aria-hidden virtual padding spacer rows.
    expect(wrapper.findAll('tbody tr[aria-hidden="true"]')).toHaveLength(0)
  })

  it('switches to windowed rendering once row count exceeds virtualizeThreshold', async () => {
    const data = Array.from({ length: 12 }, (_, i) => ({ id: i + 1, name: `Row ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data,
        virtualizeThreshold: 3
      }
    })

    await wrapper.vm.$nextTick()

    // Virtualization is ON: the mode-switch decision flipped…
    expect((wrapper.vm as any).shouldVirtualize).toBe(true)
    // …and the virtualizer drives off the full row count.
    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    expect(instance.options.count).toBe(data.length)
  })

  it('uses the compact virtual row estimate independently of obsolete density preferences', () => {
    localStorage.setItem('table-density', 'comfortable')
    localStorage.setItem('glacier-table-density', 'comfortable')
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: [{ id: 1, name: 'One' }]
      }
    })
    const exposed = (wrapper.vm as any).virtualizer
    const virtualizer = exposed?.value ?? exposed
    expect(virtualizer.options.estimateSize(0)).toBe(44)
    expect(wrapper.get('.table-wrapper').attributes('data-density')).toBeUndefined()
    wrapper.unmount()
  })

  it('keeps custom row height estimates available to virtualized tables', async () => {
    const data = Array.from({ length: 12 }, (_, id) => ({ id, name: `Row ${id}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data,
        rowKey: 'id',
        virtualizeThreshold: 3,
        estimateRowHeight: 72
      }
    })
    await wrapper.vm.$nextTick()
    const exposed = (wrapper.vm as any).virtualizer
    const virtualizer = exposed?.value ?? exposed
    expect((wrapper.vm as any).shouldVirtualize).toBe(true)
    expect(virtualizer.options.estimateSize(0)).toBe(72)
    await wrapper.setProps({ estimateRowHeight: 60 })
    expect(virtualizer.options.estimateSize(0)).toBe(60)
    wrapper.unmount()
  })

  it('keys the virtualizer size cache by row identity, not index (avoids stale heights on sort/filter)', async () => {
    const data = Array.from({ length: 12 }, (_, i) => ({ id: 100 + i, name: `Row ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data,
        rowKey: 'id',
        virtualizeThreshold: 3
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    // getItemKey must resolve to the row's stable key (id), not the positional index.
    expect(instance.options.getItemKey(0)).toBe(100)
    expect(instance.options.getItemKey(5)).toBe(105)
  })

  it('clears stale row and element caches when pagination replaces the row ID set', async () => {
    const firstPage = Array.from({ length: 100 }, (_, i) => ({ id: i + 1, name: `First ${i + 1}` }))
    const secondPage = Array.from({ length: 100 }, (_, i) => ({ id: i + 101, name: `Second ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: firstPage,
        rowKey: 'id',
        virtualizeThreshold: 1
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    const firstPageIDs = firstPage.map(row => row.id)
    ;(instance as any).itemSizeCache = new Map(firstPageIDs.map(id => [id, 156]))
    instance.elementsCache.clear()
    for (const id of firstPageIDs) {
      instance.elementsCache.set(id, document.createElement('tr'))
    }
    const measureElementSpy = vi.spyOn(instance, 'measureElement')

    await wrapper.setProps({ data: secondPage })
    await wrapper.vm.$nextTick()

    const sizeCache = (instance as any).itemSizeCache as Map<number, number>
    expect(sizeCache.size).toBeLessThanOrEqual(secondPage.length)
    expect(instance.elementsCache.size).toBeLessThanOrEqual(secondPage.length)
    expect(firstPageIDs.some(id => sizeCache.has(id))).toBe(false)
    expect(firstPageIDs.some(id => instance.elementsCache.has(id))).toBe(false)
    expect(measureElementSpy.mock.calls.some(([node]) => node === null)).toBe(true)
  })

  it('clears stale caches when equal-length pages replace rows without stable keys', async () => {
    const firstPage = Array.from({ length: 12 }, (_, i) => ({ name: `First ${i + 1}` }))
    const secondPage = Array.from({ length: 12 }, (_, i) => ({ name: `Second ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: firstPage,
        virtualizeThreshold: 1
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    const measureElementSpy = vi.spyOn(instance, 'measureElement')

    await wrapper.setProps({ data: secondPage })
    await wrapper.vm.$nextTick()

    expect(measureElementSpy.mock.calls.some(([node]) => node === null)).toBe(true)
  })

  it('conservatively clears caches when duplicate row-key multiplicity changes', async () => {
    const firstPage = [
      { id: 1, name: 'First A' },
      { id: 1, name: 'First B' },
      { id: 2, name: 'First C' }
    ]
    const secondPage = [
      { id: 1, name: 'Second A' },
      { id: 2, name: 'Second B' },
      { id: 2, name: 'Second C' }
    ]
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: firstPage,
        rowKey: 'id',
        virtualizeThreshold: 1
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    const measureElementSpy = vi.spyOn(instance, 'measureElement')

    await wrapper.setProps({ data: secondPage })
    await wrapper.vm.$nextTick()

    expect(measureElementSpy.mock.calls.some(([node]) => node === null)).toBe(true)
  })

  it('preserves cache when rows without stable keys only reorder the same objects', async () => {
    const data = Array.from({ length: 12 }, (_, i) => ({ name: `Row ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data,
        virtualizeThreshold: 1
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    const measureSpy = vi.spyOn(instance, 'measure')

    await wrapper.setProps({ data: [...data].reverse() })
    await wrapper.vm.$nextTick()

    expect(measureSpy).not.toHaveBeenCalled()
  })

  it('preserves stable row height cache when the same row IDs are only reordered', async () => {
    const data = Array.from({ length: 100 }, (_, i) => ({ id: i + 1, name: `Row ${i + 1}` }))
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data,
        rowKey: 'id',
        virtualizeThreshold: 1
      }
    })

    await wrapper.vm.$nextTick()

    const exposed = (wrapper.vm as any).virtualizer
    const instance = exposed?.value ?? exposed
    ;(instance as any).itemSizeCache = new Map(data.map(row => [row.id, 156]))
    const measureSpy = vi.spyOn(instance, 'measure')

    await wrapper.setProps({ data: [...data].reverse() })
    await wrapper.vm.$nextTick()

    const sizeCache = (instance as any).itemSizeCache as Map<number, number>
    expect(measureSpy).not.toHaveBeenCalled()
    expect(sizeCache.size).toBe(100)
  })

  it('emits controlled current-page selection while preserving off-page keys', async () => {
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: [
          { id: 1, name: 'One' },
          { id: 2, name: 'Two' }
        ],
        rowKey: 'id',
        selectable: true,
        selectedKeys: [99]
      }
    })

    await wrapper.get('[data-test="select-all"]').setValue(true)

    const selectedAll = wrapper.emitted('update:selectedKeys')?.at(-1)?.[0]
    expect(selectedAll).toEqual([99, 1, 2])

    await wrapper.setProps({ selectedKeys: selectedAll as number[] })
    const rowCheckboxes = wrapper.findAll<HTMLInputElement>('[data-test="select-row"]')
    expect(rowCheckboxes.every((checkbox) => checkbox.element.checked)).toBe(true)

    await rowCheckboxes[0].setValue(false)

    expect(wrapper.emitted('update:selectedKeys')?.at(-1)?.[0]).toEqual([99, 2])
    expect(wrapper.emitted('selectionChange')?.at(-1)?.[0]).toEqual([99, 2])
  })

  it('keeps the single usage field shrinkable in a 320px mobile card', () => {
    stubMobileMatchMedia()
    const viewport = document.createElement('div')
    viewport.style.width = '320px'
    document.body.appendChild(viewport)
    const wrapper = mount(DataTable, {
      attachTo: viewport,
      props: {
        columns: [{ key: 'usage', label: 'Usage' }],
        data: [{ id: 1, usage: 'snapshot' }],
        rowKey: 'id'
      },
      slots: {
        'cell-usage': '<div data-test="usage-cell">snapshot</div>'
      }
    })

    expect(viewport.style.width).toBe('320px')
    expect(wrapper.findAll('[data-field="usage"]')).toHaveLength(1)
    expect(wrapper.find('[data-field="ollama_cloud_usage"]').exists()).toBe(false)
    const field = wrapper.get('[data-field="usage"]')
    expect(field.classes()).toContain('min-w-0')
    expect(field.get('div').classes()).toEqual(expect.arrayContaining(['min-w-0', 'max-w-full']))
    expect(wrapper.findAll('[data-test="usage-cell"]')).toHaveLength(1)

    wrapper.unmount()
    viewport.remove()
  })

  it('offers current-page select all in the mobile card layout', async () => {
    stubMobileMatchMedia()
    const wrapper = mount(DataTable, {
      props: {
        columns: [{ key: 'name', label: 'Name' }],
        data: [
          { id: 1, name: 'One' },
          { id: 2, name: 'Two' }
        ],
        rowKey: 'id',
        selectable: true,
        selectedKeys: [99]
      }
    })

    await wrapper.get('[data-test="select-all-mobile"]').setValue(true)

    expect(wrapper.emitted('update:selectedKeys')?.at(-1)?.[0]).toEqual([99, 1, 2])
  })
})
