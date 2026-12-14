<script setup lang="ts">
/**
 * 导航进度条组件
 * 在页面顶部显示加载进度，提供导航反馈
 */
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNavigationLoadingState } from '@/composables/useNavigationLoading'

const { isLoading, routeLoadFailed, failedRouteHref } = useNavigationLoadingState()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))

// 进度条可见性
const isVisible = computed(() => isLoading.value)

function reloadPage() {
  // A failed dynamic import stays failed for this document. Reopen the requested page.
  const target = failedRouteHref.value
  if (target && target.startsWith('/') && new URL(target, location.origin).origin === location.origin) {
    window.location.assign(target)
    return
  }
  window.location.reload()
}
</script>

<template>
  <Transition name="progress-fade">
    <div
      v-show="isVisible"
      class="navigation-progress"
      role="progressbar"
      aria-label="Loading"
      aria-valuenow="0"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div class="navigation-progress-bar" />
    </div>
  </Transition>
  <div
    v-if="routeLoadFailed"
    role="alert"
    class="navigation-recovery flex flex-wrap items-center gap-3 rounded-lg border border-gray-200 bg-white p-3 text-sm shadow-lg dark:border-dark-600 dark:bg-dark-800"
  >
    <span>{{ zh ? '页面加载失败，请重新打开。' : 'The page failed to load. Try opening it again.' }}</span>
    <button class="btn btn-secondary btn-sm" type="button" @click="reloadPage">
      {{ zh ? '重新打开' : 'Try again' }}
    </button>
  </div>
</template>

<style scoped>
.navigation-recovery {
  position: fixed;
  top: max(1rem, env(safe-area-inset-top));
  inset-inline-end: 1rem;
  max-width: calc(100vw - 2rem);
  z-index: 9999;
}

.navigation-progress {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: 3px;
  z-index: 9999;
  overflow: hidden;
  background: transparent;
}

.navigation-progress-bar {
  height: 100%;
  width: 100%;
  background: linear-gradient(
    90deg,
    transparent 0%,
    theme('colors.primary.400') 20%,
    theme('colors.primary.500') 50%,
    theme('colors.primary.400') 80%,
    transparent 100%
  );
  animation: progress-slide 1.5s ease-in-out infinite;
}

/* 暗色模式下的进度条颜色 */
:root.dark .navigation-progress-bar {
  background: linear-gradient(
    90deg,
    transparent 0%,
    theme('colors.primary.500') 20%,
    theme('colors.primary.400') 50%,
    theme('colors.primary.500') 80%,
    transparent 100%
  );
}

/* 进度条滑动动画 */
@keyframes progress-slide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(100%);
  }
}

/* 淡入淡出过渡 */
.progress-fade-enter-active {
  transition: opacity 0.15s ease-out;
}

.progress-fade-leave-active {
  transition: opacity 0.3s ease-out;
}

.progress-fade-enter-from,
.progress-fade-leave-to {
  opacity: 0;
}

/* 减少动画模式 */
@media (prefers-reduced-motion: reduce) {
  .progress-fade-enter-active,
  .progress-fade-leave-active {
    transition: none;
  }

  .navigation-progress-bar {
    animation: none;
  }
}
</style>
