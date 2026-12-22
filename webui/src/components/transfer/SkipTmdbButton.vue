<script setup lang="ts">
import { Search } from '@lucide/vue'

defineProps<{ keyword?: string }>()
</script>

<template>
  <button type="button" class="skip">
    <template v-if="keyword">
      <Search :size="14" aria-hidden="true" />
      <span>跳过 TMDB，直接用「{{ keyword }}」搜各站</span>
    </template>
    <template v-else>TMDB 里没有？跳过 TMDB，直接用关键词搜各站</template>
  </button>
</template>

<style scoped>
.skip {
  all: unset;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  overflow-wrap: anywhere;
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--accent);
  cursor: pointer;
}
.skip svg {
  flex: none;
}
.skip:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 3px;
}
.skip:hover {
  text-decoration: underline;
}
</style>
