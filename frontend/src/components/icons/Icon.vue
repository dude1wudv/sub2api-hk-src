<template>
  <component
    :is="icons[name]"
    :class="sizes[size]"
    :stroke-width="strokeWidth"
    aria-hidden="true"
  />
</template>

<script lang="ts">
import {
  ArrowDown, ArrowDownWideNarrow, ArrowLeft, ArrowLeftRight, ArrowRight, ArrowUp, ArrowUpDown,
  BadgeCheck, Ban, Bell, BookOpen, Box, Brain, Cable, Calculator, CalendarDays, ChartColumn,
  ChartNoAxesCombined, Check, ChevronDown, ChevronLeft, ChevronRight, ChevronUp, CircleAlert,
  CircleCheck, CircleDollarSign, CircleQuestionMark, CircleUserRound, CircleX, Clipboard, Clock3,
  Cloud, Copy, Cpu, CreditCard, Database, Download, Ellipsis, ExternalLink, Eye, EyeOff,
  FileText, Flame, FlaskConical, Gift, Globe, House, Inbox, Info, KeyRound, LayoutGrid,
  Lightbulb, Link, ListFilter, LockKeyhole, LogIn, Mail, Menu, MessageSquare, MessagesSquare,
  Moon, Play, Plus, RefreshCcw, RefreshCw, Search, Server, Settings, ShieldCheck, Sparkles,
  SquarePen, SquareTerminal, Sun, Trash2, TrendingUp, TriangleAlert, Trophy, Upload, UserRound,
  UserRoundPlus, UsersRound, X, Zap
} from '@lucide/vue'

// Keep existing navigation and action names stable across both consoles.
const icons = {
  play: Play,
  refresh: RefreshCw,
  edit: SquarePen,
  trash: Trash2,
  plus: Plus,
  search: Search,
  more: Ellipsis,
  chart: ChartNoAxesCombined,
  clock: Clock3,
  link: Link,
  sync: RefreshCcw,
  chevronDown: ChevronDown,
  chevronRight: ChevronRight,
  chevronLeft: ChevronLeft,
  check: Check,
  x: X,
  eye: Eye,
  eyeOff: EyeOff,
  cog: Settings,
  grid: LayoutGrid,
  chat: MessagesSquare,
  lightbulb: Lightbulb,
  arrowRight: ArrowRight,
  arrowLeft: ArrowLeft,
  arrowUp: ArrowUp,
  arrowDown: ArrowDown,
  arrowsUpDown: ArrowUpDown,
  chevronUp: ChevronUp,
  externalLink: ExternalLink,
  checkCircle: CircleCheck,
  xCircle: CircleX,
  exclamationCircle: CircleAlert,
  exclamationTriangle: TriangleAlert,
  trophy: Trophy,
  infoCircle: Info,
  questionCircle: CircleQuestionMark,
  user: UserRound,
  userCircle: CircleUserRound,
  userPlus: UserRoundPlus,
  users: UsersRound,
  document: FileText,
  clipboard: Clipboard,
  copy: Copy,
  inbox: Inbox,
  download: Download,
  upload: Upload,
  filter: ListFilter,
  globe: Globe,
  sort: ArrowDownWideNarrow,
  key: KeyRound,
  lock: LockKeyhole,
  shield: ShieldCheck,
  menu: Menu,
  calendar: CalendarDays,
  home: House,
  terminal: SquareTerminal,
  gift: Gift,
  creditCard: CreditCard,
  mail: Mail,
  chartBar: ChartColumn,
  trendingUp: TrendingUp,
  database: Database,
  cube: Box,
  bell: Bell,
  bolt: Zap,
  sparkles: Sparkles,
  cloud: Cloud,
  server: Server,
  sun: Sun,
  moon: Moon,
  book: BookOpen,
  dollar: CircleDollarSign,
  ban: Ban,
  login: LogIn,
  swap: ArrowLeftRight,
  beaker: FlaskConical,
  cpu: Cpu,
  chatBubble: MessageSquare,
  calculator: Calculator,
  fire: Flame,
  badge: BadgeCheck,
  brain: Brain,
  mcp: Cable
}

const sizes = {
  xs: 'h-3 w-3',
  sm: 'h-4 w-4',
  md: 'h-5 w-5',
  lg: 'h-6 w-6',
  xl: 'h-8 w-8'
}
</script>

<script setup lang="ts">
withDefaults(defineProps<{
  name: keyof typeof icons
  size?: keyof typeof sizes
  strokeWidth?: number
}>(), {
  size: 'md',
  strokeWidth: 1.75
})
</script>
