<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowLeft } from '@lucide/vue'
import HTabs from '@/components/hero/HTabs.vue'
import HButton from '@/components/hero/HButton.vue'
import CandidateGrid from './CandidateGrid.vue'
import { resourcesApi } from '@/api'
import type { DoubanCard } from '@/api/resources'

const props = defineProps<{ initial: string }>()
defineEmits<{ search: [string]; back: [] }>()
const kind = ref(props.initial.split(':')[1] ?? 'movie')
const tag = ref(props.initial.split(':')[2] ?? '热门')
const kinds = [{ value: 'movie', label: '电影' }, { value: 'tv', label: '剧集与综艺' }]
const tags = ref<Record<string, string[]>>({})
const options = computed(() => (tags.value[kind.value] ?? []).map(value => ({ value, label: value })))
const items = ref<DoubanCard[]>([])
const loading = ref(false)
const error = ref('')
const more = ref(false)
let page = 0
let generation = 0

async function load() {
  const current = ++generation
  loading.value = true
  error.value = ''
  try {
    if (!tags.value[kind.value]) {
      const d = await resourcesApi.doubanTags()
      if (current !== generation) return
      tags.value = d.tags
    }
    const d = await resourcesApi.doubanCards(kind.value === 'tv' ? 'tv' : 'movie', tag.value, page + 1)
    if (current !== generation) return
    const seen = new Set(items.value.map(it => it.id))
    items.value.push(...d.data.filter(it => !seen.has(it.id)))
    page++
    more.value = d.has_more
  } catch (e) {
    if (current === generation) error.value = e instanceof Error ? e.message : '豆瓣榜单读取失败'
  } finally {
    if (current === generation) loading.value = false
  }
}
watch(kind, () => { tag.value = '热门' }, { flush: 'sync' })
watch([kind, tag], () => {
  page = 0
  items.value = []
  more.value = false
  void load()
}, { immediate: true })
</script>

<template>
  <div class="db-panel">
    <div class="db-head">
      <HButton variant="ghost" size="sm" @click="$emit('back')">
        <template #icon><ArrowLeft :size="15" /></template>返回发现
      </HButton>
      <HTabs v-model="kind" :items="kinds" />
    </div>
    <HTabs v-if="options.length" v-model="tag" variant="secondary" :items="options" />
    <CandidateGrid :items="items" :owned="{}" no-skip @pick="it => $emit('search', it.title)" />
    <div v-if="error || more || loading || !items.length" class="db-state">
      <span v-if="error">{{ error }}</span>
      <HButton v-if="error || more || loading" size="sm" variant="ghost" :loading="loading" @click="load">
        {{ error ? '重试' : loading ? '加载中…' : '加载更多' }}
      </HButton>
      <span v-else>暂无影片</span>
    </div>
  </div>
</template>

<style scoped>
.db-panel { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
.db-head, .db-state { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.db-head { justify-content: space-between; }
.db-state { justify-content: center; color: var(--muted); }
</style>
