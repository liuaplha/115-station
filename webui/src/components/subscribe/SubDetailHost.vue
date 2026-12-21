<script setup lang="ts">
import { ref } from 'vue'
import type { Subscription } from '@/api/subscribe'
import { useSubscriptions } from '@/composables/subscriptions'
import SubDetail from './SubDetail.vue'
import SubscribeDialog from './SubscribeDialog.vue'

// 发现页与全局搜片共用订阅详情，避免同时打开两个抽屉。
const subs = useSubscriptions()
const editing = ref<Subscription | null>(null)
const editOpen = ref(false)
function onEdit(s: Subscription) {
  editing.value = s
  editOpen.value = true
}
function onSaved() {
  void subs.load()
  if (subs.detailOpen.value) {
    // 让抽屉自己的 watch 重新拉：关一下再开会闪
    const id = subs.detailId.value
    subs.detailId.value = null
    setTimeout(() => (subs.detailId.value = id), 0)
  }
}
function onRemoved(id: number) {
  subs.rows.value = subs.rows.value.filter((r) => r.id !== id)
}
</script>

<template>
  <SubDetail
    v-model:show="subs.detailOpen.value"
    :sub-id="subs.detailId.value"
    @edit="onEdit"
    @changed="subs.load()"
    @removed="onRemoved"
  />
  <SubscribeDialog v-model:show="editOpen" :edit="editing" @saved="onSaved" />
</template>
