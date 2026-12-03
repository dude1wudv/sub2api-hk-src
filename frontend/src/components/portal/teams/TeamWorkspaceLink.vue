<script setup lang="ts">
import { useAppStore } from '@/stores/app'
import { useI18n } from 'vue-i18n'
const app = useAppStore()
const { t } = useI18n()
</script>

<template>
  <div v-if="app.cachedPublicSettings?.teams_enabled === true" class="flex justify-end">
    <RouterLink to="/teams" class="atelier-btn atelier-btn-ghost h-8 px-3 text-xs">{{ t('teams.actions.goToWorkspace') }}</RouterLink>
  </div>
</template>
