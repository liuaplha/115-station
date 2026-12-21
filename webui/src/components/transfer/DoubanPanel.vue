<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import HTabs from '@/components/hero/HTabs.vue'
import HButton from '@/components/hero/HButton.vue'
import HSpinner from '@/components/hero/HSpinner.vue'
import PosterImage from '@/components/PosterImage.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import { resourcesApi } from '@/api'
import type { DoubanSubject } from '@/api/resources'

defineEmits<{ search: [string] }>()
const kinds = [{ value: 'movie', label: '电影' }, { value: 'tv', label: '剧集与综艺' }]
const kind = ref('movie')
const tag = ref('热门')
const tags = ref<Record<string, string[]>>({})
const options = computed(() => (tags.value[kind.value] ?? []).map(value => ({ value, label: value })))
const items = ref<DoubanSubject[]>([])
const page = ref(1)
const more = ref(false)
const loading = ref(false)
const error = ref('')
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
    const d = await resourcesApi.doubanDiscover(kind.value, tag.value, page.value)
    if (current !== generation) return
    items.value = d.data
    more.value = d.has_more
  } catch (e) {
    if (current === generation) error.value = e instanceof Error ? e.message : '豆瓣榜单读取失败'
  } finally {
    if (current === generation) loading.value = false
  }
}

watch(kind, () => { tag.value = '热门' }, { flush: 'sync' })
watch([kind, tag], () => { page.value = 1 }, { flush: 'sync' })
watch([kind, tag, page], () => {
  items.value = []
  more.value = false
  void load()
}, { immediate: true })
</script>

<template>
  <SectionCard title="豆瓣榜单">
    <template #extra><HTabs v-model="kind" :items="kinds" /></template>
    <HTabs v-if="options.length" v-model="tag" variant="secondary" :items="options" />
    <div v-if="loading" class="db-state"><HSpinner size="sm" />加载豆瓣榜单…</div>
    <div v-else-if="error" class="db-state">
      {{ error }}
      <HButton size="sm" variant="ghost" @click="load">重试</HButton>
    </div>
    <div v-else-if="!items.length" class="db-state">暂无影片</div>
    <div v-else class="db-grid">
      <button v-for="item in items" :key="item.id" type="button" class="db-film"
        :title="item.title" @click="$emit('search', item.title)">
        <PosterImage :src="item.cover" no-referrer />
        <span>{{ item.title }}</span>
        <small>{{ item.rate ? '豆瓣 ' + item.rate : '暂无评分' }}</small>
      </button>
    </div>
    <div v-if="page > 1 || more" class="db-state">
      <HButton size="sm" variant="ghost" :disabled="loading || page === 1" @click="page--">上一页</HButton>
      第 {{ page }} 页
      <HButton size="sm" variant="ghost" :disabled="loading || !more" @click="page++">下一页</HButton>
    </div>
  </SectionCard>
</template>

<style scoped>
.db-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(126px, 1fr));
  gap: 16px 12px;
  margin-top: 14px;
}
.db-film {
  text-align: left;
  min-width: 0;
  cursor: pointer;
}
.db-film span {
  display: block;
  margin-top: 6px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.db-film:hover, .db-film small { color: var(--accent); }
.db-state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  margin-top: 16px;
  color: var(--muted);
}
@media (max-width: 720px) {
  .db-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px 8px; }
}
</style>
