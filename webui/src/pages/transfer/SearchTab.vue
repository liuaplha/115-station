<script setup lang="ts">
import { details } from '@/components/transfer/doubanHero'
import MediaTypeChip from '@/components/MediaTypeChip.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { discoveryHomeRequest } from '@/composables/discoveryHome'
import { useRoute, useRouter } from 'vue-router'
import HButton from '@/components/hero/HButton.vue'
import { ArrowLeft, Compass, BellPlus, BellRing, Check, SlidersHorizontal, Star } from '@lucide/vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import PosterImage from '@/components/PosterImage.vue'
import SkipTmdbButton from '@/components/transfer/SkipTmdbButton.vue'
import CandidateGrid from '@/components/transfer/CandidateGrid.vue'
import HTabs from '@/components/hero/HTabs.vue'
import DoubanPanel from '@/components/transfer/DoubanPanel.vue'
import DiscoverHome from '@/components/transfer/DiscoverHome.vue'
import DiscoverPanel from '@/components/transfer/DiscoverPanel.vue'
import SearchBar from '@/components/transfer/SearchBar.vue'
import ResourcePanel from '@/components/transfer/ResourcePanel.vue'
import SubscribeDialog from '@/components/subscribe/SubscribeDialog.vue'
import type { SubTarget } from '@/components/subscribe/SubscribeDialog.vue'
import type { Subscription } from '@/api/subscribe'
import { useSubscriptions } from '@/composables/subscriptions'
import { resourcesApi, transferApi } from '@/api'
import type { TmdbCandidate, DiscoverCard } from '@/api/resources'
import type { OwnedInfo, ResourceQuery } from '@/api/transfer'
import { useTransferSources } from '@/composables/transferSources'
import { parseLinks, pendingLinkText } from '@/composables/transferLinks'
import { useFeedback } from '@/composables/useFeedback'

const props = defineProps<{ compact?: boolean }>()
const router = useRouter()
const route = useRoute()
const { message } = useFeedback()
const { state: srcState } = useTransferSources()

// ---- 输入框：片名 / TMDB ID。贴了链接就带去「链接转存」页签 ----
const input = ref('')
const busy = ref(false)

const looksLikeLink = computed(() => parseLinks(input.value).length > 0)

function go() {
  if (busy.value) return
  const raw = input.value.trim()
  if (!raw) {
    message.warning('输入片名或 TMDB ID')
    return
  }
  if (looksLikeLink.value) {
    toLinkTab()
    return
  }
  void searchTmdb(raw)
}

function toLinkTab() {
  pendingLinkText.value = input.value
  input.value = ''
  router.push({ name: 'media-transfer', query: { tab: 'link' } })
}

// ---- TMDB 选片 ----
const stage = ref<'idle' | 'pick' | 'resources'>('idle')
const cands = ref<TmdbCandidate[]>([])
const candHint = ref('')
const owned = ref<Record<string, OwnedInfo>>({})
const selected = ref<{ query: ResourceQuery; cand?: TmdbCandidate; keyword?: string } | null>(null)
// 从哪儿点进来的：「换一部」回到榜单还是搜索结果
const from = ref<'pick' | 'idle'>('pick')
// 发现首页点了「查看全部」/「按条件筛选」：换成那个榜单的整页海报墙（null = 首页）
const browse = ref<string | null>(null)

const sourceOptions = [
  { value: 'douban', label: '仅豆瓣' },
  { value: 'tmdb', label: '仅 TMDB' },
  { value: 'both', label: '两者都显示' },
]
const sourceKey = 'discover.sources'
const source = ref('douban')
try {
  const saved = localStorage.getItem(sourceKey)
  if (saved && sourceOptions.some(o => o.value === saved)) source.value = saved
} catch { /* 禁用本地存储时仅在当前页面生效 */ }
watch(source, value => {
  try { localStorage.setItem(sourceKey, value) } catch { /* 仍允许切换 */ }
})

function searchDouban(card: DiscoverCard) {
  input.value = card.title
  if ('douban' in card && card.match) {
    pick(card.match, 'idle')
    return
  }
  void searchTmdb(card.title, card)
}

// 历史只记录本页的序号，片名和搜索结果不写入地址栏。保留已挂载的榜单和横向滚动位置。
function snapshot() {
  return { stage: stage.value, browse: browse.value, input: input.value, from: from.value,
    selected: selected.value, candidates: cands.value, hint: candHint.value, owned: owned.value, y: window.scrollY }
}
const historyViews = new Map<string, ReturnType<typeof snapshot>>()
// 刷新后旧序号没有对应的内存快照，回到发现首页。
onMounted(() => {
  if (!props.compact && route.query.view) void router.replace({ query: { ...route.query, view: undefined } })
})
let viewId = Number(route.query.view) || 0
let navigating = false
function remember() {
  if (props.compact) return
  historyViews.set(String(route.query.view ?? ''), snapshot())
}
function visit(replace = false) {
  if (props.compact) return
  const view = String(++viewId)
  historyViews.set(view, { ...snapshot(), y: 0 })
  if (historyViews.size > 40) historyViews.delete([...historyViews.keys()].find(k => k !== '')!)
  navigating = true
  const location = { query: { ...route.query, view } }
  void (replace ? router.replace(location) : router.push(location)).finally(() => { navigating = false })
}
function openList(key: string) {
  remember()
  browse.value = key
  visit()
}
watch(() => route.query.view, key => {
  if (props.compact || navigating || route.name !== 'media-transfer') return
  const saved = historyViews.get(String(key ?? ''))
  if (!saved) {
    leaveList()
    return
  }
  searchSeq++
  busy.value = false
  stage.value = saved.stage
  browse.value = saved.browse
  input.value = saved.stage === 'idle' ? '' : saved.input
  selected.value = saved.selected
  cands.value = saved.candidates
  candHint.value = saved.hint
  owned.value = saved.owned
  from.value = saved.from
  requestAnimationFrame(() => window.scrollTo({ top: saved.y, behavior: 'instant' }))
})

// 返回榜单后，上一部片的迟到响应不能覆盖新选片。
let searchSeq = 0
async function searchTmdb(q: string, card?: DiscoverCard) {
  remember()
  const seq = ++searchSeq
  selected.value = null
  busy.value = true
  stage.value = 'pick'
  owned.value = {}
  cands.value = []
  candHint.value = ''
  visit()
  try {
    // 快速点击时，复用卡片已经发出的匹配请求；超时就让用户手动选片。
    if (card && 'douban' in card && !card.year) {
      const info = await Promise.race([details(card, true), new Promise<null>(resolve => setTimeout(() => resolve(null), 1600))])
      if (seq !== searchSeq) return
      if (info?.year) card.year = info.year
      if (info?.match) {
        owned.value = info.owned ? { [info.match.media_type + ':' + info.match.id]: info.owned } : {}
        pick(info.match, 'pick', q)
        return
      }
    }
    const d = await resourcesApi.tmdbSearch(q)
    if (seq !== searchSeq) return
    const all = d.data ?? []
    const sameKind = card ? all.filter(c => c.media_type === card.media_type) : all
    const exact = card?.year ? sameKind.filter(c => c.year === card.year && (c.title === card.title || c.original_title === card.title)) : []
    cands.value = exact.length ? exact : sameKind
    if (!cands.value.length) candHint.value = d.hint || `TMDB 里没有找到「${q}」`
    if (cands.value.length === 1) {
      if (!card?.year || exact.length) pick(cands.value[0], 'pick', q)
      else candHint.value = '年份或片名与豆瓣不一致，请核对后选择'
    }
    if (cands.value.length) {
      transferApi
        .owned(cands.value.map((c) => `${c.media_type}:${c.id}`))
        .then(r => { if (seq === searchSeq) owned.value = r.data ?? {} })
        .catch(() => {})
    }
  } catch (e) {
    if (seq !== searchSeq) return
    candHint.value = e instanceof Error ? e.message : 'TMDB 搜索失败'
  } finally {
    if (seq === searchSeq) {
      busy.value = false
      remember()
    }
  }
}

function pick(c: TmdbCandidate, origin: 'pick' | 'idle' = 'pick', keyword?: string) {
  const replace = busy.value
  if (!replace) remember()
  if (origin === 'idle') {
    const seq = ++searchSeq
    owned.value = {}
    void transferApi.owned([c.media_type + ':' + c.id]).then(r => {
      if (seq === searchSeq) owned.value = r.data ?? {}
    }).catch(() => {})
  }
  from.value = origin
  selected.value = { ...selection(c), keyword: origin === 'pick' && cands.value.length <= 1 ? keyword ?? input.value.trim() : undefined }
  stage.value = 'resources'
  visit(replace)
}

function selection(c: TmdbCandidate) {
  return {
    cand: c,
    query: { tmdb_id: c.id, type: c.media_type, title: c.title, original_title: c.original_title, year: c.year },
  }
}

// ---- 订阅：选定影片后可以直接订阅，订阅过的显示进度、点了在原地打开详情抽屉 ----
// 订阅过没有直接看页面上那份订阅列表：抽屉里取消订阅、改状态都会刷新它，这里跟着变
const subs = useSubscriptions()
onMounted(() => {
  if (props.compact) void subs.load()
})
const sub = computed(() => {
  const c = selected.value?.cand
  return c ? subs.findSub(c.id, c.media_type) : null
})
const subOpen = ref(false)
const subTarget = computed<SubTarget | null>(() => {
  const c = selected.value?.cand
  return c ? { tmdb_id: c.id, media_type: c.media_type, title: c.title, year: c.year, poster: c.poster } : null
})
function subLabel(s: Subscription) {
  if (s.state === 'done') return '已订阅 · 已完成'
  if (s.media_type === 'movie') return '已订阅'
  return s.missing ? `已订阅 · 缺 ${s.missing} 集` : '已订阅'
}

function skipTmdb() {
  // 自动命中后沿用本次搜索词，避免把 TMDB 规范片名或尚未提交的输入带到各站。
  const original = selected.value?.keyword
  const kw = original || input.value.trim()
  if (!kw) return
  remember()
  input.value = kw
  selected.value = { query: { title: kw } }
  from.value = 'pick'
  stage.value = 'resources'
  visit(!!original)
}

const returnsToPicker = computed(() =>
  stage.value === 'resources' && from.value === 'pick' && cands.value.length > 1,
)

function back() {
  if (!props.compact && route.query.view && historyViews.has(String(route.query.view))) {
    router.back()
    return
  }
  if (returnsToPicker.value) stage.value = 'pick'
  else toDiscover()
}

// 从搜索结果回到榜单
function toDiscover() {
  input.value = ''
  selected.value = null
  searchSeq++
  busy.value = false
  owned.value = {}
  cands.value = []
  candHint.value = ''
  stage.value = 'idle'
}
function returnHome() {
  leaveList()
  if (route.query.view) void router.replace({ query: { ...route.query, view: undefined } })
  requestAnimationFrame(() => window.scrollTo({ top: historyViews.get('')?.y ?? 0, behavior: 'instant' }))
}
function leaveList() {
  browse.value = null
  toDiscover()
}
watch(discoveryHomeRequest, () => {
  if (props.compact) return
  historyViews.clear()
  leaveList()
  window.scrollTo({ top: 0, behavior: 'instant' })
})

function toFolder() {
  router.push({ name: 'accounts', query: { tab: 'library' } })
}
const img = (p: string | undefined, size: string) => (p ? resourcesApi.tmdbImageUrl(p, size) : null)

const sources = computed(() => srcState.value?.sources ?? [])
const folderPath = computed(() => srcState.value?.folder_path || srcState.value?.folder || '')
const selOwned = computed(() => {
  const c = selected.value?.cand
  return c ? owned.value[`${c.media_type}:${c.id}`] : undefined
})
</script>

<template>
  <div class="stack">
    <!-- 发现首页时搜索框嵌在横幅里，其余时候单独一行；同一个 v-model，切过去输入不丢 -->
    <SearchBar
      v-if="compact || stage !== 'idle' || browse"
      v-model="input"
      :busy="busy"
      :looks-like-link="looksLikeLink"
      :folder-path="folderPath"
      :ready="!!srcState"
      @go="go"
      @to-link="toLinkTab"
      @folder="toFolder"
    />

    <!-- 发现页用 v-show 保活：点进一部再「换一部」回来，滑到的位置、翻到的页数还在 -->
    <div v-if="!compact" v-show="stage === 'idle'">
      <div v-show="!browse" class="stack">
        <HTabs v-model="source" :items="sourceOptions" />
        <DiscoverHome :key="source" :source="source" @search="searchDouban" @pick="(c) => pick(c, 'idle')" @browse="openList">
          <template #search>
            <SearchBar
              v-if="stage === 'idle' && !browse"
              v-model="input"
              overlay
              :busy="busy"
              :looks-like-link="looksLikeLink"
              :folder-path="folderPath"
              :ready="!!srcState"
              @go="go"
              @to-link="toLinkTab"
              @folder="toFolder"
            />
          </template>
        </DiscoverHome>
      </div>
      <SectionCard v-if="browse">
        <DoubanPanel v-if="browse.startsWith('douban:')" :initial="browse" @search="searchDouban" @back="back" />
        <DiscoverPanel v-else :key="browse" :initial="browse" @pick="(c) => pick(c, 'idle')" @back="back" />
      </SectionCard>
    </div>

    <SectionCard v-if="stage === 'pick'">
      <div class="stack">
        <HButton v-if="!compact" variant="tertiary" size="sm" class="hs-back" @click="back">
          <template #icon><ArrowLeft :size="15" /></template>
          换一部
        </HButton>
        <strong>选择影片</strong>
        <CandidateGrid :items="cands" :owned="owned" :loading="busy" :hint="candHint" @pick="pick" @skip="skipTmdb" />
      </div>
    </SectionCard>

    <template v-else-if="stage === 'resources' && selected">
      <!-- 选定影片的头图：背景图铺底（没有就拿海报放大虚化），海报 + 片名 + 简介 + 订阅 -->
      <section class="hero-sel on-dark">
        <div class="hs-bg" aria-hidden="true">
          <img
            v-if="selected.cand?.backdrop"
            class="hs-img"
            decoding="async"
            :srcset="img(selected.cand.backdrop, 'w780') + ' 780w, ' + img(selected.cand.backdrop, 'w1280') + ' 1280w'"
            sizes="(max-width: 720px) 100vw, 1280px"
            :src="img(selected.cand.backdrop, 'w1280')!"
            alt=""
          />
          <img v-else-if="selected.cand?.poster" class="hs-blur" :src="img(selected.cand.poster, 'w342')!" alt="" />
        </div>
        <div class="hs-scrim" aria-hidden="true" />
        <div class="hs-inner">
          <div class="hs-nav">
            <HButton v-if="returnsToPicker && !compact" variant="tertiary" size="sm" class="hs-back" @click="returnHome">
              <template #icon><Compass :size="15" /></template>
              返回发现
            </HButton>
            <HButton variant="tertiary" size="sm" class="hs-back" @click="back">
              <template #icon><ArrowLeft :size="15" /></template>
              {{ returnsToPicker ? '重新选片' : '换一部' }}
            </HButton>
          </div>
          <div class="hs-body">
            <PosterImage
              v-if="selected.cand"
              class="hs-poster"
              :src="img(selected.cand.poster, 'w342')"
              :alt="selected.cand.title"
              :icon-size="26"
            />
            <div class="hs-text">
              <h2 class="hs-title">{{ selected.query.title }}</h2>
              <div class="hs-meta">
                <MediaTypeChip v-if="selected.cand" :type="selected.cand.media_type" />
                <span v-if="selected.query.year">{{ selected.query.year }}</span>
                <span v-if="selected.cand?.vote" class="hs-rating">
                  <Star :size="13" :stroke-width="0" fill="currentColor" />{{ selected.cand.vote.toFixed(1) }}
                </span>
                <span
                  v-if="selected.cand?.original_title && selected.cand.original_title !== selected.query.title"
                  class="hs-orig"
                >{{ selected.cand.original_title }}</span>
                <span v-if="selOwned" class="hs-owned">
                  <Check :size="12" :stroke-width="3" />已入库{{ selOwned.category ? ` · ${selOwned.category}` : '' }}
                </span>
              </div>
              <p v-if="selected.cand?.overview" class="hs-overview">{{ selected.cand.overview }}</p>
              <p v-else-if="!selected.cand" class="hs-overview">
                直接用关键词搜，没经过 TMDB：结果不做片名比对，RE0 与癫影不可用（它们按 TMDB 条目查资源）。
              </p>
              <div v-if="selected.cand" class="hs-actions">
                <HButton v-if="sub" variant="primary" @click="subs.openDetail(sub.id)">
                  <template #icon><BellRing :size="15" /></template>
                  {{ subLabel(sub) }}
                </HButton>
                <template v-else>
                  <!-- 一键订阅按默认值；要改范围 / 资源条件再点旁边的「自定义订阅」开弹窗 -->
                  <HButton
                    variant="primary"
                    :loading="subs.quickBusy.value.has(`${selected.cand.media_type}:${selected.cand.id}`)"
                    :title="selected.cand.media_type === 'tv' ? '按默认设置补缺集，在播的多季剧只订最新一季' : '找到资源自动转存入库'"
                    @click="subs.quickSubscribe(selected.cand.id, selected.cand.media_type)"
                  >
                    <template #icon><BellPlus :size="15" /></template>
                    订阅
                  </HButton>
                  <HButton variant="tertiary" title="自己选范围、资源条件后再订阅" @click="subOpen = true">
                    <template #icon><SlidersHorizontal :size="15" /></template>
                    自定义订阅
                  </HButton>
                </template>
              </div>
            </div>
          </div>
        </div>
      </section>
      <SkipTmdbButton v-if="selected.keyword" :keyword="selected.keyword" @click="skipTmdb" />
      <ResourcePanel :query="selected.query" :sources="sources" />
    </template>
    <SubscribeDialog v-model:show="subOpen" :target="subTarget" @saved="subs.load()" />
  </div>
</template>

<style scoped>
.stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

/* ---- 选定影片的头图（与发现页横幅同一套暗底，字是浅色 .on-dark） ---- */
.hero-sel {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  border-radius: var(--r-card);
  background: oklch(0.2 0.03 50);
  box-shadow: 0 30px 60px -36px rgb(0 0 0 / 0.7);
}
.hs-bg {
  position: absolute;
  inset: 0;
  z-index: -2;
}
.hs-img,
.hs-blur {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.hs-img {
  object-position: center 25%;
  animation: hs-zoom 14s ease-out both;
}
/* 没有背景图时的替身：海报放大、重度虚化，只取它的色调 */
.hs-blur {
  filter: blur(48px) saturate(1.4) brightness(0.7);
  transform: scale(1.3);
}
@keyframes hs-zoom {
  from {
    transform: scale(1.06);
  }
  to {
    transform: scale(1);
  }
}
.hs-scrim {
  position: absolute;
  inset: 0;
  z-index: -1;
  background:
    linear-gradient(to right, rgb(0 0 0 / 0.88) 0%, rgb(0 0 0 / 0.6) 50%, rgb(0 0 0 / 0.25) 100%),
    linear-gradient(to top, rgb(0 0 0 / 0.6) 0%, rgb(0 0 0 / 0) 50%);
}
.hs-inner {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 26px 24px;
}
.hs-nav {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.hs-back {
  align-self: flex-start;
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
}
.hs-body {
  display: flex;
  align-items: flex-end;
  gap: 24px;
}
.hs-poster {
  width: 150px;
  flex: none;
  border-radius: 12px;
  box-shadow:
    0 24px 48px -18px rgb(0 0 0 / 0.85),
    0 0 0 1px rgb(255 255 255 / 0.12);
}
.hs-text {
  min-width: 0;
  flex: 1;
  max-width: 760px;
}
.hs-title {
  margin: 0;
  font-size: clamp(24px, 3vw, 36px);
  font-weight: 800;
  line-height: 1.15;
  letter-spacing: -0.025em;
  text-shadow: 0 2px 20px rgb(0 0 0 / 0.5);
}
.hs-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  margin-top: 10px;
  font-size: 13.5px;
  color: var(--muted);
}
.hs-rating {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 700;
  color: oklch(0.86 0.15 85);
}
.hs-orig {
  font-style: italic;
}
.hs-owned {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 0 8px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 20px;
  background: var(--success);
  color: var(--success-foreground);
}
.hs-overview {
  margin: 12px 0 0;
  font-size: 13.5px;
  line-height: 1.7;
  color: rgb(255 255 255 / 0.8);
  display: -webkit-box;
  -webkit-line-clamp: 4;
  line-clamp: 4;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.hs-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}
.hs-actions .button--tertiary {
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
}
@media (prefers-reduced-motion: reduce) {
  .hs-img {
    animation: none;
  }
}
@media (max-width: 720px) {
  .hero-sel {
    border-radius: var(--r-xl);
  }
  .hs-inner {
    padding: 12px 16px 18px;
  }
  .hs-body {
    gap: 14px;
    align-items: flex-start;
  }
  .hs-poster {
    width: 92px;
  }
  .hs-overview {
    -webkit-line-clamp: 3;
    line-clamp: 3;
    font-size: 13px;
  }
}
@media (max-width: 720px) {
  .hs-back, .hs-actions .button--tertiary {
    backdrop-filter: blur(5px);
    -webkit-backdrop-filter: blur(5px);
  }
}
</style>
