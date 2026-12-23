<script setup lang="ts" generic="T">
import { computed, onUnmounted, ref, watch } from 'vue'
import HButton from '@/components/hero/HButton.vue'

// 只限制已挂载的行数，排序、计数、筛选仍使用完整列表。
const props = defineProps<{ items: T[] }>()
const narrow = window.matchMedia('(max-width: 720px)')
const mobile = ref(narrow.matches)
const batch = 20
const limit = ref(batch)
const marker = ref<HTMLElement>()
const shown = computed(() => mobile.value ? props.items.slice(0, limit.value) : props.items)
function resize() {
  mobile.value = narrow.matches
}
narrow.addEventListener('change', resize)
onUnmounted(() => narrow.removeEventListener('change', resize))

// 每批渲染后重新观察，避免高屏或短行使末尾一直可见、无法触发下一批。
watch([marker, limit], ([el], _, cleanup) => {
  if (!el || !('IntersectionObserver' in window)) return
  const io = new IntersectionObserver(entries => {
    if (entries.some(e => e.isIntersecting) && el === marker.value) limit.value += batch
  }, { rootMargin: '0px 0px 360px' })
  io.observe(el)
  cleanup(() => io.disconnect())
}, { flush: 'post' })
</script>

<template>
  <slot :rows="shown" />
  <div v-if="shown.length < items.length" ref="marker" class="batch-end">
    <HButton variant="ghost" size="sm" @click="limit += batch">加载更多（{{ shown.length }}/{{ items.length }}）</HButton>
  </div>
</template>

<style scoped>
.batch-end { grid-column: 1 / -1; text-align: center; }
</style>
