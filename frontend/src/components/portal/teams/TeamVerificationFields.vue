<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { UiButton } from '@/ui'

const password = defineModel<string>('password', { required: true })
const totpCode = defineModel<string>('totpCode', { required: true })
defineProps<{ disabled: boolean }>()
defineEmits<{ stepUp: [] }>()
const { t } = useI18n()
</script>

<template>
  <fieldset :disabled="disabled" class="min-w-0 space-y-3">
    <legend class="mb-2 text-sm font-medium">{{ t('stepUp.title') }}</legend>
    <label class="block min-w-0">
      <span class="input-label">{{ t('teams.security.passwordOptional') }}</span>
      <input v-model="password" type="password" autocomplete="current-password" class="atelier-input block" />
    </label>
    <label class="block min-w-0">
      <span class="input-label">{{ t('teams.security.totpOptional') }}</span>
      <input v-model.trim="totpCode" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{6}" maxlength="6" class="atelier-input block" />
    </label>
    <UiButton variant="secondary" size="sm" @click="$emit('stepUp')">{{ t('teams.security.verifySession') }}</UiButton>
  </fieldset>
</template>
