<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { redemptionPath, isBranchSite } from '@/hk/branchSite'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { UiTabs } from '@/ui'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'

const props = defineProps<{ active: 'purchase' | 'orders' | 'original' | 'subscriptions' }>()
const { locale } = useI18n()
const router = useRouter()
const auth = useAuthStore()
const app = useAppStore()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en

const tabs = computed(() => {
  const items = []
  if (!auth.isSimpleMode) {
    items.push({
      value: 'purchase',
      label: isBranchSite ? copy('兑换', 'Redeem') : copy('充值与兑换', 'Top up & redeem'),
      path: redemptionPath,
    })
    items.push({ value: 'orders', label: copy('兑换记录', 'Redemption history'), path: '/orders' })
    if (isBranchSite) {
      items.push({ value: 'original', label: copy('原站历史', 'Original site history'), path: '/orders?source=original' })
    }
  }
  if (resolveFeatureFlag(app.cachedPublicSettings, FeatureFlags.subscription)) {
    items.push({ value: 'subscriptions', label: copy('订阅计划', 'Subscriptions'), path: '/subscriptions' })
  }
  return items
})

function navigate(value: string) {
  const tab = tabs.value.find(item => item.value === value)
  if (tab && value !== props.active) void router.push(tab.path)
}
</script>

<template>
  <UiTabs
    v-if="tabs.length > 1"
    sliding
    :model-value="active"
    :tabs="tabs"
    :aria-label="copy('计费与兑换导航', 'Billing and redemption navigation')"
    @update:model-value="navigate"
  />
</template>
