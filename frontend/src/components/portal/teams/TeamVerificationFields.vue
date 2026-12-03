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
  <fieldset :disabled="disabled" class="space-y-3">
    <legend class="mb-2 text-sm font-medium">{{ t('stepUp.title') }}</legend>
    <label class="block text-sm">
      {{ t('teams.security.passwordOptional') }}
      <input v-model="password" type="password" autocomplete="current-password" class="atelier-input block w-full" />
    </label>
    <label class="block text-sm">
      {{ t('teams.security.totpOptional') }}
      <input v-model.trim="totpCode" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{6}" maxlength="6" class="atelier-input block w-full" />
    </label>
    <UiButton variant="secondary" size="sm" @click="$emit('stepUp')">{{ t('teams.security.verifySession') }}</UiButton>
  </fieldset>
</template>
