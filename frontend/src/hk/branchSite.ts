import type { CustomMenuItem } from '@/types'

export const isBranchSite = import.meta.env.VITE_BRANCH_SITE === 'true'

export const redemptionPath = isBranchSite ? '/redeem' : '/purchase'

export function isBranchShopLink(item: CustomMenuItem): boolean {
  return isBranchSite && (
    /云猫|卡网|发卡|查单|购买兑换码|catfk|card[- ]shop/i.test(item.label) ||
    /^(?:https?:)?\/\/(?:[\w-]+\.)*catfk\.com(?:[:/?#]|$)/i.test(item.url?.trim())
  )
}
