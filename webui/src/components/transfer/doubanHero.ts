import { resourcesApi, transferApi } from '@/api'
import type { OwnedInfo } from '@/api/transfer'
import type { DoubanCard, DoubanDetail } from '@/api/resources'

// 同一标签页刷新时先用上次的榜单，避免首屏重复等待豆瓣和 TMDB。
const snapshotKey = 'discover.doubanHero.v2'
export function readHero(): DoubanCard[] {
  try {
    const saved = JSON.parse(sessionStorage.getItem(snapshotKey) || 'null')
    if (saved?.until > Date.now() && Array.isArray(saved.cards)) return saved.cards
  } catch { /* 浏览器禁止存储时正常联网读取 */ }
  return []
}

export function saveHero(cards: DoubanCard[]) {
  try {
    sessionStorage.setItem(snapshotKey, JSON.stringify({ cards, until: Date.now() + 30 * 60 * 1000 }))
  } catch { /* 存储空间不足不影响轮播 */ }
}

type Detail = DoubanDetail & { owned?: OwnedInfo }
type Job = { card: DoubanCard; resolve: (value: Detail) => void }
const queue: Job[] = []
const pending = new Map<string, Promise<Detail>>()
let timer: number | undefined

// 同一帧进入视口的卡片合并请求。首页首张单独发，避免等待最慢的一张。
export function details(card: DoubanCard, priority = false) {
  const key = card.media_type + ':' + card.id
  const existing = pending.get(key)
  if (existing) return existing
  const task = new Promise<Detail>(resolve => {
    const job = { card, resolve }
    if (priority) void batch([job])
    else {
      queue.push(job)
      timer ??= window.setTimeout(() => {
        timer = undefined
        while (queue.length) void batch(queue.splice(0, 6))
      }, 35)
    }
  }).finally(() => pending.delete(key))
  pending.set(key, task)
  return task
}

async function batch(jobs: Job[]) {
  try {
    const { data } = await resourcesApi.doubanDetails(jobs.map(j => j.card))
    const keys = data.map(d => d.match ? d.match.media_type + ':' + d.match.id : '')
    let owned: Record<string, OwnedInfo> = {}
    if (keys.some(Boolean)) {
      try { owned = (await transferApi.owned(keys.filter(Boolean))).data } catch { /* 入库状态不阻塞选片 */ }
    }
    jobs.forEach((j, i) => j.resolve({ ...data[i], owned: owned[keys[i]] }))
  } catch {
    jobs.forEach(j => j.resolve({ year: '' }))
  }
}

export async function enrichHero(cards: DoubanCard[], active: () => boolean, ready: () => void) {
  async function load(card: DoubanCard, first: boolean) {
    const { year, match } = await details(card, first)
    if (!active()) return
    card.year = year
    if (match) {
      card.match = match
      card.overview = match.overview
      card.backdrop = match.backdrop
      card.tmdbPoster = match.poster
    }
  }
  if (!cards.length) return ready()
  const first = load(cards[0], true)
  const rest = cards.slice(1).map(card => load(card, false))
  await Promise.race([first, new Promise(resolve => setTimeout(resolve, 1500))])
  ready()
  await Promise.all([first, ...rest])
}
