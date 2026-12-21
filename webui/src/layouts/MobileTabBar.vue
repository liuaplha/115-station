<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { ArrowDown, ArrowUp, Ellipsis, Minus, Plus } from '@lucide/vue'
import { requestDiscoveryHome } from '@/composables/discoveryHome'
import { navItems } from './navItems'
import { recordStats } from '@/stores/recordStats'

import HModal from '@/components/hero/HModal.vue'
import HButton from '@/components/hero/HButton.vue'
import { useShareStrm } from '@/composables/shareStrm'
import { useFeedback } from '@/composables/useFeedback'

const KEY = 'ui.mobile.tabs'
const DEFAULTS = ['dashboard', 'files', 'local', 'tasks']
/** 底栏上的标签只有四五个字宽，用短名 */
const SHORT: Record<string, string> = {
  dashboard: '总览',
  files: '网盘',
  local: '本地',
  tasks: '任务',
  accounts: '账号',
  'media-transfer': '发现',
  sync: 'STRM',
  'share-strm': '分享',
  organize: '整理',
  scrape: '刮削',
  settings: '设置',
  message: '消息',
  plugins: '扩展',
  logs: '日志',
}

const emit = defineEmits<{ more: [] }>()
const route = useRoute()

const editing = defineModel<boolean>('editing', { required: true })
const { message } = useFeedback()
const shareStrm = useShareStrm()
const available = computed(() => navItems.filter(i => !i.feature || shareStrm.enabled.value))

function readTabs(): string[] {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) || 'null')
    if (Array.isArray(raw)) {
      const names = [...new Set<string>(raw.filter(n => navItems.some(i => i.name === n)))]
      if (names.length) return names.slice(0, DEFAULTS.length)
    }
  } catch {
    // 浏览器禁用存储或配置损坏时使用默认入口。
  }
  return DEFAULTS
}

const saved = ref(readTabs())
const draft = ref<string[]>([])
function items(names: string[]) {
  return names.map(n => available.value.find(i => i.name === n)).filter(i => i !== undefined)
}
const tabs = computed(() => {
  const visible = items(saved.value)
  return visible.length ? visible : items(DEFAULTS)
})
const inMore = computed(() => !tabs.value.some(t => t.name === route.name))
watch(editing, open => {
  if (open) draft.value = tabs.value.map(t => t.name)
})
function move(index: number, step: number) {
  const [name] = draft.value.splice(index, 1)
  draft.value.splice(index + step, 0, name)
}
function save() {
  saved.value = [...draft.value]
  try {
    localStorage.setItem(KEY, JSON.stringify(saved.value))
  } catch {
    message.warning('浏览器无法保存设置，本次修改仅当前页面有效')
  }
  editing.value = false
}
const awaiting = computed(() => recordStats.value.awaiting || 0)
</script>

<template>
  <nav class="tabbar" aria-label="主导航">
    <RouterLink
      v-for="t in tabs"
      :key="t.name"
      :to="{ name: t.name }"
      @click="requestDiscoveryHome(t.name, $event)"
      class="tab"
      :class="{ 'is-active': route.name === t.name }"
    >
      <span class="tab-icon">
        <component :is="t.icon" :size="20" :stroke-width="1.9" />
        <span v-if="t.name === 'tasks' && awaiting" class="tab-dot" :aria-label="`${awaiting} 项待确认`" />
      </span>
      <span class="tab-label">{{ SHORT[t.name] ?? t.label }}</span>
    </RouterLink>
    <button type="button" class="tab" :class="{ 'is-active': inMore }" @click="emit('more')">
      <span class="tab-icon"><Ellipsis :size="20" :stroke-width="1.9" /></span>
      <span class="tab-label">更多</span>
    </button>
    <HModal v-model:show="editing" title="自定义底部导航" width="460px"
      description="选择 1 至 4 个入口，按从左到右的顺序排列。「更多」固定在末尾。设置仅保存在此浏览器。">
      <div class="heading">已选 · {{ draft.length }}/{{ DEFAULTS.length }}</div>
      <div v-for="(t, index) in items(draft)" :key="t.name" class="entry">
        <component :is="t.icon" :size="18" />
        <span class="entry-name">{{ t.label }}</span>
        <HButton variant="ghost" icon-only :disabled="index === 0" :aria-label="'上移' + t.label" @click="move(index, -1)">
          <ArrowUp :size="17" />
        </HButton>
        <HButton variant="ghost" icon-only :disabled="index === draft.length - 1" :aria-label="'下移' + t.label" @click="move(index, 1)">
          <ArrowDown :size="17" />
        </HButton>
        <HButton variant="ghost" icon-only :aria-label="'移除' + t.label" @click="draft.splice(index, 1)">
          <Minus :size="18" />
        </HButton>
      </div>
      <div class="heading choices">{{ draft.length === DEFAULTS.length ? '已选满，移除入口后可添加' : '可添加' }}</div>
      <div class="options">
        <HButton v-for="t in available.filter(i => !draft.includes(i.name))" :key="t.name"
          :disabled="draft.length >= DEFAULTS.length" @click="draft.push(t.name)">
          <Plus :size="15" />{{ t.label }}
        </HButton>
      </div>
      <template #footer>
        <HButton variant="ghost" class="reset" @click="draft = [...DEFAULTS]">恢复默认</HButton>
        <HButton @click="editing = false">取消</HButton>
        <HButton variant="primary" :disabled="!draft.length" @click="save">保存</HButton>
      </template>
    </HModal>
  </nav>
</template>

<style scoped>
.tabbar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 20;
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  height: calc(var(--tabbar-h) + env(safe-area-inset-bottom));
  padding: 6px 8px env(safe-area-inset-bottom);
  background: var(--glass-bg-bar);
  backdrop-filter: var(--glass-blur);
  -webkit-backdrop-filter: var(--glass-blur);
  border-top: 1px solid var(--glass-border);
  box-shadow: var(--glass-hi);
}

.tab {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  border: 0;
  background: none;
  padding: 0;
  color: var(--muted);
  font: inherit;
  text-decoration: none;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}
.tab-icon {
  display: grid;
  place-items: center;
  width: 48px;
  height: 28px;
  border-radius: 999px;
  transition:
    background-color 150ms ease,
    transform 150ms ease;
}
.tab-icon {
  position: relative;
}
.tab-dot {
  position: absolute;
  top: 3px;
  right: 11px;
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: var(--warning);
  box-shadow: 0 0 0 2px var(--surface);
}
.tab:active .tab-icon {
  transform: scale(0.92);
}
.tab-label {
  font-size: 11px;
  line-height: 1.2;
}
.tab.is-active {
  color: var(--foreground);
}
.tab.is-active .tab-icon {
  background: var(--accent-soft);
  color: var(--accent-soft-foreground);
}
.tab.is-active .tab-label {
  font-weight: 600;
}
.heading {
  color: var(--muted);
  font-size: 13px;
  margin-bottom: 8px;
}
.entry {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 46px;
  border-bottom: 1px solid var(--separator);
}
.entry-name {
  flex: 1;
  margin-left: 6px;
  font-size: 14px;
}
.choices {
  margin-top: 20px;
}
.options {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.reset {
  margin-right: auto;
}
</style>
