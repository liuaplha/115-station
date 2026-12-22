import type { KindGroup, SortKey } from './transferSort'

export const KIND_OPTIONS = [
  { label: '全部', value: 'all' as const },
  { label: '115 分享', value: 'share115' as const },
  { label: '磁力 / ed2k', value: 'download' as const },
]
export const PIX_OPTIONS = [
  { label: '全部', value: 'all' as const },
  { label: '4K', value: '4k' as const },
  { label: '1080P', value: '1080' as const },
  { label: '其他', value: 'other' as const },
]
export const SORT_OPTIONS = [
  { label: '推荐排序', value: 'recommend' as const },
  { label: '体积从大到小', value: 'size' as const },
  { label: '最新发布', value: 'time' as const },
  { label: '做种最多', value: 'seeds' as const },
]


export interface SearchDefaults {
  kind: KindGroup | 'all'
  pix: (typeof PIX_OPTIONS)[number]['value']
  sortKey: SortKey
  zhOnly: boolean
}

export const initialDefaults: SearchDefaults = { kind: 'all', pix: 'all', sortKey: 'recommend', zhOnly: false }
const key = 'transfer.searchDefaults.v1'

export function readDefaults(): SearchDefaults {
  try {
    const saved = JSON.parse(localStorage.getItem(key) || '{}')
    return {
      kind: KIND_OPTIONS.find(o => o.value === saved?.kind)?.value ?? 'all',
      pix: PIX_OPTIONS.find(o => o.value === saved?.pix)?.value ?? 'all',
      sortKey: SORT_OPTIONS.find(o => o.value === saved?.sortKey)?.value ?? 'recommend',
      zhOnly: saved?.zhOnly === true,
    }
  } catch {
    return { ...initialDefaults }
  }
}

export function saveDefaults(settings: SearchDefaults) {
  localStorage.setItem(key, JSON.stringify(settings))
}
