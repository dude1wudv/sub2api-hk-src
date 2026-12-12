<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
    class="shrink-0"
  >
    <path fill="currentColor" d="M2 1H14.5A8.5 8.5 0 0 1 14.5 18H11V13H14.5A3.5 3.5 0 0 0 14.5 6H2ZM2 8H7V23H2ZM9 8H14.5A1.5 1.5 0 0 1 14.5 11H9Z" />
  </svg>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: number | string
  }>(),
  { size: 22 }
)
</script>
