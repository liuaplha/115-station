<script setup lang="ts">
import { ref } from 'vue'
import HButton from '@/components/hero/HButton.vue'
import HSegmented from '@/components/hero/HSegmented.vue'
import HSelect from '@/components/hero/HSelect.vue'
import HSwitch from '@/components/hero/HSwitch.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import { useFeedback } from '@/composables/useFeedback'
import { initialDefaults, readDefaults, saveDefaults, KIND_OPTIONS, PIX_OPTIONS, SORT_OPTIONS } from '@/utils/searchDefaults'

const draft = ref(readDefaults())
const { message } = useFeedback()
function save() {
  try {
    saveDefaults(draft.value)
    message.success('搜索设置已保存，下次搜索生效')
  } catch {
    message.error('保存失败，请检查浏览器是否允许本地存储')
  }
}
</script>

<template>
  <SectionCard title="默认筛选条件" hint="保存在当前浏览器，下次搜索生效。临时调整筛选条件不会改变默认值。">
    <div class="defaults">
      <strong>资源类型</strong>
      <HSegmented v-model="draft.kind" :options="KIND_OPTIONS" aria-label="资源类型" />
      <strong>清晰度</strong>
      <HSegmented v-model="draft.pix" :options="PIX_OPTIONS" aria-label="清晰度" />
      <strong>只看中字</strong>
      <HSwitch v-model="draft.zhOnly" aria-label="只看中字" />
      <strong>排序方式</strong>
      <HSelect v-model="draft.sortKey" :options="SORT_OPTIONS" aria-label="排序方式" />
    </div>
    <div class="actions">
      <HButton variant="primary" @click="save">保存搜索设置</HButton>
      <HButton variant="ghost" @click="draft = { ...initialDefaults }">恢复初始值</HButton>
    </div>
  </SectionCard>
</template>

<style scoped>
.defaults {
  display: grid;
  grid-template-columns: 7em minmax(0, 340px);
  align-items: center;
  gap: 20px;
  font-size: 14px;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 24px;
}
@media (max-width: 720px) {
  .defaults { grid-template-columns: minmax(0, 1fr); gap: 10px; }
  .defaults strong:not(:first-child) { margin-top: 8px; }
}
</style>
