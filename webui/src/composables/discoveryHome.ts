import { ref } from 'vue'

// 选片、资源详情和榜单都沿用发现页地址，重复点击导航时路由不会重新挂载。
export const discoveryHomeRequest = ref(0)

export function requestDiscoveryHome(name: string, event: MouseEvent) {
  if (name !== 'media-transfer' || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  discoveryHomeRequest.value++
}
