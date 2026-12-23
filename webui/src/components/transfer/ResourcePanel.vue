<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch, toRefs } from 'vue'
import { useRouter } from 'vue-router'
import MobileBatch from '@/components/transfer/MobileBatch.vue'
import HButton from '@/components/hero/HButton.vue'
import HSegmented from '@/components/hero/HSegmented.vue'
import HSelect from '@/components/hero/HSelect.vue'
import HSpinner from '@/components/hero/HSpinner.vue'
import HSwitch from '@/components/hero/HSwitch.vue'
import HTooltip from '@/components/hero/HTooltip.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import ResourceRow from '@/components/transfer/ResourceRow.vue'
import SubdirPicker from '@/components/transfer/SubdirPicker.vue'
import { transferApi } from '@/api'
import type { ResourceItem, ResourceQuery, SourceKey, TransferSource } from '@/api/transfer'
import { useFeedback } from '@/composables/useFeedback'
import { useStagingSubs } from '@/composables/stagingSubs'
import { useShareStrm } from '@/composables/shareStrm'
import { SOURCE_LABEL, type KindGroup, kindGroup, pixGroup, resourceKey, sortResources } from '@/utils/transferSort'
import { initialDefaults, readDefaults, PIX_OPTIONS, SORT_OPTIONS } from '@/utils/searchDefaults'
import HModal from '@/components/hero/HModal.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import { RefreshCw, SlidersHorizontal } from '@lucide/vue'

/**
 * 一部片的资源面板：每个来源各发一次请求，谁先回来谁先显示（盘搜要好几秒，
 * 不能让它拖住观影）。结果在前端合并，按与后端相同的「推荐」口径重排。
 */
const props = defineProps<{
  query: ResourceQuery
  sources: TransferSource[]
}>()

const router = useRouter()
const { message, dialog } = useFeedback()
const { current: subdir } = useStagingSubs()
// 开了分享 STRM：115 分享的资源多一个「STRM」按钮（不转存，直接生成）
const shareStrm = useShareStrm()

type SourceState =
  | { status: 'loading'; items: ResourceItem[]; note?: string }
  | { status: 'ok'; items: ResourceItem[]; note?: string }
  | { status: 'error'; error: string }
  | { status: 'unavailable'; reason: string }
  | { status: 'off' }

const perSource = ref<Record<string, SourceState>>({})
const rowState = ref<Record<string, { tone: 'busy' | 'ok' | 'err'; text: string }>>({})

// 只看某个来源。必须声明在下面那个 immediate watch 之前：回调在 setup 里当场执行，
// 声明在后就是 TDZ 报错，loadAll 一次都没跑 —— 选完片直接显示「各来源都没有搜到资源」，
// 要点「重新搜索」才有结果
const onlySource = ref<SourceKey | ''>('')

// 过期请求的结果丢掉：换了一部片之后，上一部片慢吞吞回来的盘搜结果不能混进来
let generation = 0

// 多个站点在同一帧返回时只重排一次，不等慢站。换片或停用来源后丢弃旧响应。
let frame = 0
const pending = new Map<SourceKey, { request: SourceState; result: SourceState }>()
function publish(key: SourceKey, request: SourceState, result: SourceState) {
  if (perSource.value[key] !== request) return
  if (!mobile.value) {
    perSource.value[key] = result
    return
  }
  pending.set(key, { request, result })
  if (frame) return
  frame = requestAnimationFrame(() => {
    frame = 0
    for (const [source, entry] of pending) {
      if (perSource.value[source] === entry.request) perSource.value[source] = entry.result
    }
    pending.clear()
  })
}
onUnmounted(() => {
  generation++
  cancelAnimationFrame(frame)
  pending.clear()
})

async function loadSource(key: SourceKey, gen: number, refresh: boolean) {
  // 同一部片刷新时保留上一批结果；切换影片时 loadAll 会先清空。
  const previous = perSource.value[key]
  perSource.value[key] = refresh && previous?.status === 'ok'
    ? { ...previous, status: 'loading' }
    : { status: 'loading', items: [] }
  const request = perSource.value[key]
  try {
    const d = await transferApi.resources(key, props.query, refresh)
    if (gen !== generation) return
    publish(key, request, d.unavailable
      ? { status: 'unavailable', reason: d.unavailable }
      : { status: 'ok', items: d.items ?? [], note: d.note })
  } catch (e) {
    if (gen !== generation) return
    publish(key, request, { status: 'error', error: e instanceof Error ? e.message : '搜索失败' })
  }
}

function loadAll(refresh = false) {
  const gen = ++generation
  if (!refresh) perSource.value = {}
  for (const s of props.sources) {
    if (!s.enabled) perSource.value[s.key] = { status: 'off' }
    else if (s.reason) perSource.value[s.key] = { status: 'unavailable', reason: s.reason }
    else void loadSource(s.key, gen, refresh)
  }
}

// 搜索页切换页签时保持挂载，每次换片再读取用户明确保存的默认值。
const filters = reactive({ ...initialDefaults })
const { kind, pix, sortKey, zhOnly } = toRefs(filters)
const season = ref('')
const filterOpen = ref(false)
const moreOpen = ref(false)
const screen = window.matchMedia('(max-width: 720px)')
const mobile = ref(screen.matches)
function syncLayout() {
  mobile.value = screen.matches
  filterOpen.value = false
  moreOpen.value = false
}
screen.addEventListener('change', syncLayout)
onUnmounted(() => screen.removeEventListener('change', syncLayout))
const disabledCount = computed(() => props.sources.filter(s => !s.enabled).length)
const visibleSources = computed(() =>
  mobile.value && !moreOpen.value ? props.sources.filter(s => s.enabled) : props.sources,
)

watch(
  () => [props.query.tmdb_id, props.query.type, props.query.title] as const,
  () => {
    Object.assign(filters, readDefaults())
    rowState.value = {}
    season.value = ''
    filterOpen.value = false
    moreOpen.value = false
    onlySource.value = ''
    loadAll()
  },
  { immediate: true },
)

// 来源在设置页里刚登录好 / 刚打开：只补请求这一个，不重搜全部
watch(
  () => props.sources.map((s) => `${s.key}:${s.enabled}:${s.reason}`).join('|'),
  () => {
    for (const s of props.sources) {
      const cur = perSource.value[s.key]
      if (!s.enabled) perSource.value[s.key] = { status: 'off' }
      else if (s.reason) perSource.value[s.key] = { status: 'unavailable', reason: s.reason }
      else if (!cur || cur.status === 'off' || cur.status === 'unavailable') void loadSource(s.key, generation, false)
    }
  },
)

const notes = computed(() => {
  const out: { key: string; text: string; err: boolean; label?: string }[] = []
  for (const s of props.sources) {
    const st = perSource.value[s.key]
    if ((st?.status === 'ok' || st?.status === 'loading') && st.note) out.push({ key: s.key, text: `${s.label}：${st.note}`, err: false })
    if (st?.status === 'error') out.push({ key: s.key, label: s.label, text: st.error, err: true })
  }
  return out
})

const loadingCount = computed(() => Object.values(perSource.value).filter((s) => s.status === 'loading').length)

const allItems = computed(() => {
  const out: ResourceItem[] = []
  for (const s of Object.values(perSource.value)) if (s.status === 'ok' || s.status === 'loading') out.push(...s.items)
  return out
})

// ---- 筛选 ----
const showIrrelevant = ref(false)

const isTv = computed(() => props.query.type === 'tv')

const seasonOptions = computed(() => {
  const set = new Set<string>()
  for (const it of allItems.value) if (it.tags.season) set.add(it.tags.season)
  const list = [...set].sort((a, b) => (a === '全集' ? 1 : b === '全集' ? -1 : a.localeCompare(b)))
  return [{ label: '全部季', value: '' }, ...list.map((s) => ({ label: s, value: s }))]
})

/** 除「来源」以外的条件都过一遍，来源条上的计数也用它 */
function passFilters(it: ResourceItem) {
  if (kind.value !== 'all' && kindGroup(it) !== kind.value) return false
  if (pix.value !== 'all' && pixGroup(it.tags.pix) !== pix.value) return false
  if (season.value && it.tags.season !== season.value) return false
  if (zhOnly.value && !it.tags.zh) return false
  return true
}

// 每条资源只过一次筛选，来源计数仍包含未选中的站点。
const matches = computed(() => {
  const counts = new Map<SourceKey, number>()
  const list = allItems.value.filter(it => {
    if (!passFilters(it)) return false
    if (it.relevant) counts.set(it.source, (counts.get(it.source) ?? 0) + 1)
    return !onlySource.value || it.source === onlySource.value
  })
  return { counts, list }
})
const filtered = computed(() => sortResources(matches.value.list, sortKey.value))
const batchKey = computed(() => JSON.stringify([props.query.tmdb_id, props.query.title, props.query.type, filters, season.value, onlySource.value]))
const relevantList = computed(() => filtered.value.filter((it) => it.relevant))
const irrelevantList = computed(() => filtered.value.filter((it) => !it.relevant))

function countOf(key: SourceKey) {
  return matches.value.counts.get(key) ?? 0
}

const kindOptions = computed(() => {
  const n = (g: KindGroup) => allItems.value.filter((it) => it.relevant && kindGroup(it) === g).length
  return [
    { label: '全部', value: 'all' as const },
    { label: `115 分享 ${n('share115')}`, value: 'share115' as const },
    { label: `磁力 / ed2k ${n('download')}`, value: 'download' as const },
  ]
})
const summary = computed(() => [
  kind.value === 'download' ? '磁力 / ed2k' : kind.value === 'share115' ? '115 分享' : '',
  pix.value !== 'all' && PIX_OPTIONS.find(o => o.value === pix.value)?.label,
  zhOnly.value && '中字',
  sortKey.value !== 'recommend' && SORT_OPTIONS.find(o => o.value === sortKey.value)?.label,
].filter(Boolean))

function toggleSource(key: SourceKey) {
  onlySource.value = onlySource.value === key ? '' : key
}

function sourceHint(s: TransferSource): string {
  const st = perSource.value[s.key]
  if (!st) return ''
  switch (st.status) {
    case 'loading':
      return '搜索中…'
    case 'ok':
      return st.note || `${st.items.length} 条结果，${st.items.filter((it) => it.relevant).length} 条对得上片名`
    case 'error':
      return st.error
    case 'unavailable':
      return `${st.reason}，点击去设置`
    case 'off':
      return '已在设置里关闭，点击去打开'
  }
  return ''
}

function onSourceClick(s: TransferSource) {
  const st = perSource.value[s.key]
  if (st?.status === 'unavailable' || st?.status === 'off') {
    router.push({ name: 'media-transfer', query: { tab: 'sources', sec: s.key } })
    return
  }
  if (st?.status === 'error') {
    void loadSource(s.key, generation, true)
    return
  }
  toggleSource(s.key)
}

// ---- 提交 ----
async function act(it: ResourceItem, strm = false) {
  const k = resourceKey(it)
  if (rowState.value[k]?.tone === 'busy') return
  if (it.action === 'open') {
    if (it.url) window.open(it.url, '_blank', 'noopener')
    rowState.value[k] = { tone: 'ok', text: it.code ? `已打开，提取码 ${it.code}` : '已打开原链接，请在对应网盘里手动转存' }
    return
  }
  if (it.action === 'unlock') {
    const pts = it.points
    // 磁力 / ed2k 资源解锁出来是离线链接（癫影一条可能是一批 ed2k，一条一个离线任务）
    const then =
      it.kind === 'magnet' || it.kind === 'ed2k'
        ? '拿到链接后提交 115 离线下载（一批链接会逐条提交，每条占一个离线配额）'
        : strm
          ? '拿到 115 分享后不转存、直接生成 STRM'
          : '拿到 115 分享后直接转存到转存目录'
    const ok = await dialog.confirm({
      title: `解锁${SOURCE_LABEL[it.source] ?? ''}资源`,
      content: it.owned
        ? `这条资源已经解锁过，再次获取不扣积分。${then}。`
        : `解锁这条资源会消耗 ${pts != null ? `${pts} 个` : '若干'}站内积分，扣了不退。${then}；都不是的会把链接交给你手动处理。`,
      actions: [
        { label: '取消', value: false, variant: 'tertiary' },
        { label: it.owned ? '获取并转存' : '确认解锁', value: true, variant: 'primary' },
      ],
    })
    if (!ok) return
  } else if (!strm && it.submitted_at && rowState.value[k]?.tone !== 'ok') {
    const ok = await dialog.confirm({
      title: '这条链接提交过',
      content: `${new Date(it.submitted_at * 1000).toLocaleString()} 提交过同一条链接。再提交一次会在转存目录里多出一份，确定吗？`,
      actions: [
        { label: '取消', value: false, variant: 'tertiary' },
        { label: '再提交一次', value: true, variant: 'primary' },
      ],
    })
    if (!ok) return
  }
  rowState.value[k] = {
    tone: 'busy',
    text: strm ? '生成 STRM 中…' : it.action === 'transfer' ? '转存中…' : it.action === 'unlock' ? '解锁中…' : '提交 115 离线下载中…',
  }
  try {
    const r = await transferApi.submit({
      source: it.source,
      action: it.action,
      url: it.url,
      code: it.code,
      ref: it.ref,
      title: it.title,
      confirm: it.action === 'unlock',
      points: it.points ?? undefined,
      subdir: strm ? undefined : subdir.value || undefined,
      strm: strm || undefined,
      tmdb_id: props.query.tmdb_id || undefined,
      media_type: props.query.tmdb_id ? props.query.type || undefined : undefined,
    })
    if (r.open_url) window.open(r.open_url, '_blank', 'noopener')
    const text = r.message + (r.code ? `（提取码 ${r.code}）` : '')
    rowState.value[k] = { tone: 'ok', text }
    if (it.action === 'unlock') {
      it.owned = true
    } else {
      it.submitted_at = Math.floor(Date.now() / 1000)
    }
  } catch (e) {
    const text = e instanceof Error ? e.message : '提交失败'
    rowState.value[k] = { tone: 'err', text }
    message.error(text)
  }
}
</script>

<template>
  <SectionCard class="resources" title="各站资源">
    <template v-if="mobile" #extra>
      <HButton variant="ghost" size="sm" class="refresh" :disabled="loadingCount > 0" @click="loadAll(true)">
        <template #icon><RefreshCw :size="13" /></template>
        {{ loadingCount ? '搜索中…' : '重新搜索' }}
      </HButton>
    </template>
    <div class="panel">
      <div class="src-bar">
        <HTooltip v-for="s in visibleSources" :key="s.key" :content="sourceHint(s)">
          <button
            type="button"
            class="src"
            :class="[perSource[s.key]?.status, { on: onlySource === s.key }]"
            @click="onSourceClick(s)"
          >
            <HSpinner v-if="perSource[s.key]?.status === 'loading'" size="sm" />
            <span v-else class="dot" />
            {{ s.label }}
            <b v-if="perSource[s.key]?.status === 'ok'">{{ countOf(s.key) }}</b>
            <span v-else-if="perSource[s.key]?.status === 'error'" class="src-sub">失败，点击重试</span>
            <span v-else-if="perSource[s.key]?.status === 'unavailable'" class="src-sub">未配置</span>
            <span v-else-if="perSource[s.key]?.status === 'off'" class="src-sub">已关闭</span>
          </button>
        </HTooltip>
        <HButton v-if="mobile && disabledCount" size="sm" variant="ghost" :aria-expanded="moreOpen" @click="moreOpen = !moreOpen">
          {{ moreOpen ? '收起' : '更多 ' + disabledCount }} {{ moreOpen ? '▴' : '▾' }}
        </HButton>
        <HButton v-if="!mobile" variant="ghost" size="sm" class="refresh" :disabled="loadingCount > 0" @click="loadAll(true)">
          <template #icon><RefreshCw :size="13" /></template>
          {{ loadingCount ? '搜索中…' : '重新搜索' }}
        </HButton>
      </div>

      <!-- 触屏上没有悬停提示：来源的说明与失败原因要直接写出来 -->
      <template v-for="n in notes" :key="n.key">
        <details v-if="n.err" class="note">
          <summary>{{ n.label }}暂时不可用，点击上方来源重试 · 查看详情</summary>
          <div class="failure-detail">{{ n.text }}</div>
        </details>
        <p v-else class="note">{{ n.text }}</p>
      </template>

      <div class="filters">
        <template v-if="mobile">
          <HButton size="sm" :variant="summary.length ? 'secondary' : 'ghost'" @click="filterOpen = true">
            <template #icon><SlidersHorizontal :size="15" /></template>
            筛选
          </HButton>
          <button v-if="summary.length" type="button" class="summary" :aria-label="summary.join('，')" @click="filterOpen = true">
            <span v-for="label in summary" :key="String(label)">{{ label }}</span>
          </button>
          <div v-if="isTv && seasonOptions.length > 1" class="w-season">
            <HSelect v-model="season" :options="seasonOptions" aria-label="季" />
          </div>
        </template>
        <component
          :is="mobile ? HModal : 'div'"
          v-bind="mobile ? { title: '资源筛选', closeOnBlank: true, show: filterOpen, description: '仅对本次搜索生效。默认值可在「搜索设置」中修改。' } : { class: 'inline-controls' }"
          @update:show="filterOpen = $event"
        >
          <div :class="mobile ? 'sheet-controls' : 'inline-controls'">
            <strong v-if="mobile">资源类型</strong>
            <HSegmented v-model="kind" size="sm" :options="kindOptions" aria-label="资源类型" />
            <strong v-if="mobile">清晰度</strong>
            <HSegmented v-model="pix" size="sm" :options="PIX_OPTIONS" aria-label="分辨率" />
            <div v-if="!mobile && isTv && seasonOptions.length > 1" class="w-season">
              <HSelect v-model="season" :options="seasonOptions" aria-label="季" />
            </div>
            <label class="zh">
              <HSwitch v-model="zhOnly" size="sm" aria-label="只看中字" />
              只看中字
            </label>
            <div class="w-sort">
              <HSelect v-model="sortKey" :options="SORT_OPTIONS" aria-label="排序" />
            </div>
          </div>
          <template v-if="mobile" #footer>
            <HButton @click="filterOpen = false">显示 {{ relevantList.length }} 条资源</HButton>
          </template>
        </component>
        <SubdirPicker class="w-subdir" />
      </div>

      <div class="list">
        <MobileBatch :key="batchKey" v-slot="{ rows: batch }" :items="relevantList">
          <ResourceRow
            v-for="it in batch"
            :key="resourceKey(it)"
            :item="it"
            :state="rowState[resourceKey(it)]"
            @act="act(it)"
            :strm="shareStrm.enabled.value"
            @strm="act(it, true)"
          />
        </MobileBatch>
        <div v-if="!relevantList.length && loadingCount" class="state"><HSpinner size="sm" /><span>各来源搜索中…</span></div>
        <EmptyState
          v-else-if="!relevantList.length"
          :text="allItems.length ? '没有符合筛选条件、且片名对得上的资源' : '各来源都没有搜到资源'"
        />

        <button v-if="irrelevantList.length" type="button" class="more" @click="showIrrelevant = !showIrrelevant">
          {{ showIrrelevant ? '收起' : '另有' }} {{ irrelevantList.length }} 条片名对不上的结果{{ showIrrelevant ? '' : '，展开看看' }}
        </button>
        <template v-if="showIrrelevant">
          <MobileBatch :key="batchKey + '-other'" v-slot="{ rows: batch }" :items="irrelevantList">
            <ResourceRow
              v-for="it in batch"
              :key="resourceKey(it)"
              :item="it"
              :state="rowState[resourceKey(it)]"
              @act="act(it)"
              :strm="shareStrm.enabled.value"
              @strm="act(it, true)"
            />
          </MobileBatch>
        </template>
      </div>
    </div>
  </SectionCard>
</template>

<style scoped>
.panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.src-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.src {
  all: unset;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 13px;
  line-height: 20px;
  background: var(--default);
  color: var(--foreground);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
}
.src:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
.src b {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.src.on {
  background: var(--accent);
  color: var(--accent-foreground);
}
.src .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--success);
}
.src.error .dot {
  background: var(--danger);
}
.src.unavailable .dot,
.src.off .dot {
  background: var(--muted);
}
.src.unavailable,
.src.off {
  color: var(--muted);
}
.src-sub {
  font-size: 12px;
  color: var(--muted);
}
.src.error .src-sub {
  color: var(--danger);
}
.refresh {
  margin-left: auto;
}
.note {
  margin: -4px 0 0;
  font-size: 12px;
  color: var(--muted);
}
.note summary { cursor: pointer; color: var(--muted); }
.failure-detail { overflow-wrap: anywhere; }
.note.err {
  color: var(--danger);
}
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}
/* 同时覆盖 HeroUI 外层和触发器的 160px 最小宽度，避免越过卡片内边距。 */
.w-sort :deep(.select),
.w-sort :deep(.h-select-trigger),
.w-season :deep(.select),
.w-season :deep(.h-select-trigger) {
  min-width: 0;
  width: 100%;
}
.w-season {
  width: 110px;
}
.w-sort {
  width: 140px;
  margin-left: auto;
}
.zh {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--foreground);
  cursor: pointer;
}
.list {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 30px 0;
  font-size: 13px;
  color: var(--muted);
}
.more {
  all: unset;
  align-self: center;
  margin: 12px 0 4px;
  font-size: 12.5px;
  color: var(--accent);
  cursor: pointer;
}
.more:hover {
  text-decoration: underline;
}
.inline-controls { display: contents; }
.sheet-controls {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sheet-controls .w-sort { width: 100%; }
.summary {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 1;
  min-width: 0;
  min-height: 36px;
  overflow-x: auto;
  scrollbar-width: none;
  white-space: nowrap;
}
.summary span {
  padding: 2px 4px;
  border-radius: 6px;
  background: var(--default);
  color: var(--foreground);
  font-size: 12px;
  font-weight: 500;
}
@media (max-width: 720px) {
  .src-bar {
    flex-wrap: nowrap;
    overflow-x: auto;
    padding: 3px;
  }
  .src-bar > * { flex-shrink: 0; white-space: nowrap; }
  .resources :deep(.section-head) { align-items: center; flex-wrap: nowrap; }
  .w-season { margin-left: auto; flex: 0 0 88px; min-width: 0; }
  .w-season :deep(.h-select-trigger) { padding-inline: 8px; font-size: 13px; }
  .filters { gap: 6px; flex-wrap: nowrap; }
}
</style>
