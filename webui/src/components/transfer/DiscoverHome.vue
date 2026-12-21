<script setup lang="ts">
import HModal from '@/components/hero/HModal.vue'
import HButton from '@/components/hero/HButton.vue'
import { ArrowUp, ArrowDown, Plus, Minus } from '@lucide/vue'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { SlidersHorizontal } from '@lucide/vue'
import { enrichHero, readHero, saveHero } from './doubanHero'
import DiscoverHero from '@/components/transfer/DiscoverHero.vue'
import DiscoverRow from '@/components/transfer/DiscoverRow.vue'
import { resourcesApi, transferApi } from '@/api'
import type { DiscoverList, TmdbCandidate, DoubanCard, DiscoverCard } from '@/api/resources'
import type { OwnedInfo } from '@/api/transfer'

/**
 * 「找资源」没在搜东西时的发现首页：顶上聚光灯横幅（今日趋势里有背景图的前几部），
 * 下面每个榜单一行横向海报带。原来是一个榜单分段器 + 一整块海报墙，一次只能看一个榜单、
 * 切来切去；现在一路往下滑就能逛完（Jellyseerr / MoviePilot「发现」首页的排法）。
 * 「查看全部」与「按条件筛选」交给上层换成整页海报墙（DiscoverPanel），那边能翻页。
 */
const props = defineProps<{ source: string }>()
const doubanHero = ref<DoubanCard[]>(props.source === 'douban' ? readHero() : [])
const doubanRows = [
  { kind: 'movie', tag: '热门', label: '热门电影' },
  { kind: 'tv', tag: '热门', label: '热门剧集' },
  { kind: 'movie', tag: '豆瓣高分', label: '高分电影' },
  { kind: 'tv', tag: '国产剧', label: '国产剧' },
] as const
const emit = defineEmits<{ search: [DiscoverCard]; pick: [TmdbCandidate]; browse: [string] }>()

/** 横幅取哪个榜单、放几部 */
const HERO_LIST = 'trending_day'
const HERO_MAX = 7
/** 给前十名标名次的榜单：只有趋势是按热度实时排的，热门电影那几个排名意义不大 */
const RANKED = new Set(['trending_day', 'trending_week'])

const lists = ref<DiscoverList[]>([])
const hero = ref<TmdbCandidate[]>([])
const heroOwned = ref<Record<string, OwnedInfo>>({})
const loading = ref(true)
const err = ref('')

function refreshOwned(cards: DoubanCard[]) {
  const keys = cards.flatMap(c => c.match ? [c.match.media_type + ':' + c.match.id] : [])
  if (keys.length) void transferApi.owned(keys).then(r => { heroOwned.value = r.data ?? {} }).catch(() => {})
}
let active = true
onUnmounted(() => { active = false })
onMounted(async () => {
  if (props.source === 'douban') {
    try {
      if (doubanHero.value.length) {
        refreshOwned(doubanHero.value)
        return
      }
      const d = await resourcesApi.doubanCards('movie', '热门', 1)
      if (!active) return
      // 与原版一样，第一张的标题和简介一并交给轮播，其余影片继续后台匹配。
      const cards = ref(d.data.slice(0, HERO_MAX))
      await enrichHero(cards.value, () => active, () => {
        if (active) { doubanHero.value = cards.value; loading.value = false }
      })
      if (active) {
        refreshOwned(cards.value)
        if (cards.value.some(it => it.backdrop)) saveHero(cards.value)
      }
    } catch {
      // 横幅保留搜索框，具体错误在对应榜单行显示。
    } finally {
      loading.value = false
    }
    return
  }
  try {
    const d = await resourcesApi.tmdbDiscoverLists()
    lists.value = d.lists ?? []
  } catch (e) {
    err.value = e instanceof Error ? e.message : '榜单读取失败'
    loading.value = false
    return
  }
  const key = lists.value.some((l) => l.key === HERO_LIST) ? HERO_LIST : lists.value[0]?.key
  if (!key) {
    loading.value = false
    return
  }
  try {
    const d = await resourcesApi.tmdbDiscover(key, 1)
    hero.value = (d.data ?? []).filter((c) => c.backdrop).slice(0, HERO_MAX)
    if (hero.value.length) {
      transferApi
        .owned(hero.value.map((c) => `${c.media_type}:${c.id}`))
        .then((r) => (heroOwned.value = r.data ?? {}))
        .catch(() => {})
    }
  } catch {
    // 横幅拉不到就显示「今天想看点什么」，下面的榜单各自报错
  } finally {
    loading.value = false
  }
})

// 横幅已经是今日趋势了，下面那一行就不再重复
const rows = computed(() => lists.value.filter((l) => !(hero.value.length && l.key === HERO_LIST)))
const defaults = computed(() => [
  ...(props.source === 'tmdb' ? [] : doubanRows.map(d => ({
    key: 'douban:' + d.kind + ':' + d.tag, label: '豆瓣 · ' + d.label, douban: d,
  }))),
  ...rows.value.map(l => ({ ...l, douban: undefined })),
])
// 其他豆瓣分类默认隐藏，按后端返回的清单提供可选项。
const categories = ref<Record<string, string[]>>({})
onMounted(() => {
  if (props.source !== 'tmdb') {
    void resourcesApi.doubanTags().then(d => { categories.value = d.tags }).catch(() => {})
  }
})
const options = computed(() => {
  const base = defaults.value
  const extra = (['movie', 'tv'] as const).flatMap(kind =>
    (categories.value[kind] ?? []).map(tag => ({
      key: 'douban:' + kind + ':' + tag,
      label: '豆瓣 · ' + tag + (kind === 'movie' ? '电影' : ''),
      douban: { kind, tag },
    })),
  )
  return [...base, ...extra.filter(row => !base.some(b => b.key === row.key))]
})
const prefKey = 'discover.rows.' + props.source
const editing = ref(false)
const draft = ref<string[]>([])
const selected = ref<string[] | null>(null)
try {
  const saved = JSON.parse(localStorage.getItem(prefKey) || 'null')
  if (Array.isArray(saved)) selected.value = [...new Set(saved.filter(k => typeof k === 'string'))]
} catch { /* 存储禁用时用默认顺序 */ }
const visibleRows = computed(() => {
  if (!selected.value) return defaults.value
  const picked = selected.value.flatMap(k => options.value.filter(l => l.key === k))
  return picked.length ? picked : defaults.value
})
function move(index: number, delta: number) {
  const [item] = draft.value.splice(index, 1)
  draft.value.splice(index + delta, 0, item)
}
function saveRows() {
  selected.value = [...draft.value]
  try { localStorage.setItem(prefKey, JSON.stringify(selected.value)) } catch { /* 仅本次生效 */ }
  editing.value = false
}
</script>

<template>
  <div class="home">
    <DiscoverHero v-if="source === 'douban'" :loading="loading" :items="doubanHero" :owned="heroOwned" @pick="c => emit('search', c)">
      <template #search><slot name="search" /></template>
    </DiscoverHero>
    <DiscoverHero v-else :items="hero" :owned="heroOwned" :loading="loading" @pick="(c) => emit('pick', c)">
      <template #search><slot name="search" /></template>
    </DiscoverHero>
    <div class="toolbar">
      <HButton v-if="rows.length" size="sm" variant="ghost" @click="emit('browse', 'filter')">按地区 / 题材筛选</HButton>
      <HButton size="sm" variant="ghost" :disabled="(loading && source !== 'douban') || !options.length" @click="draft = visibleRows.map(l => l.key); editing = true">
        <template #icon><SlidersHorizontal :size="14" /></template>自定义榜单
      </HButton>
    </div>
    <p v-if="err" class="err">{{ err }}</p>
    <DiscoverRow
      v-for="l in visibleRows" :key="l.key" :list="l" :douban="l.douban" :ranked="RANKED.has(l.key)"
      @search="item => emit('search', item)" @pick="c => emit('pick', c)" @more="k => emit('browse', k)"
    />
    <HModal v-model:show="editing" title="自定义榜单" description="按当前来源保存显示顺序，至少保留一个榜单。">
      <div v-for="(key, i) in draft" :key="key" class="pref-row">
        <span>{{ options.find(l => l.key === key)?.label }}</span>
        <HButton variant="ghost" icon-only :disabled="!i" aria-label="上移" @click="move(i,-1)"><ArrowUp :size="16" /></HButton>
        <HButton variant="ghost" icon-only :disabled="i === draft.length-1" aria-label="下移" @click="move(i,1)"><ArrowDown :size="16" /></HButton>
        <HButton variant="ghost" icon-only aria-label="隐藏" @click="draft.splice(i,1)"><Minus :size="16" /></HButton>
      </div>
      <HButton v-for="l in options.filter(o => !draft.includes(o.key))" :key="l.key" variant="ghost" size="sm" @click="draft.push(l.key)">
        <Plus :size="15" />{{ l.label }}
      </HButton>
      <template #footer>
        <HButton variant="ghost" @click="draft = defaults.map(l => l.key)">恢复默认</HButton>
        <HButton variant="ghost" @click="editing = false">取消</HButton>
        <HButton :disabled="!draft.length" @click="saveRows">保存</HButton>
      </template>
    </HModal>
  </div>
</template>

<style scoped>
.home {
  display: flex;
  flex-direction: column;
  gap: 26px;
  min-width: 0;
}
.toolbar {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  margin: -12px 0 -14px;
}
.pref-row { display: flex; align-items: center; gap: 4px; }
.pref-row span { flex: 1; }
.err {
  margin: 0;
  padding: 32px 0;
  text-align: center;
  font-size: 13px;
  color: var(--muted);
}
</style>
