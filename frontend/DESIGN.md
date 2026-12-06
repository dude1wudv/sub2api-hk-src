# Patrick API / Sub2API Console Design System (Locked)

This specification locks the approved Phase 1 refined design direction (**Warm Ivory-Grey × Pine Green Console**). All shared primitives, shell surfaces, and portal views must adhere to these tokens and rules.

## 1. Palette & Surface Ladder
- **No green background wash, no cold blue-grey, no purple accents, no solid black primary buttons.**
- **Light mode**: Warm ivory-grey canvas (`#f4f2ec`), crisp warm-white panels (`#fefdfb`), neutral warm-stone sidebar (`#efece5`) and subtle wells (`#ece9e1`), subtle header bands (`#f8f7f3`), warm charcoal ink (`#1e1c18`).
- **Dark mode**: Neutral warm-graphite elevation ladder (`#1a1917` canvas → `#23221f` surface → `#2c2a27` subtle, sidebar `#161513`), off-white ink (`#f3f1ec`), zero drop-shadow glow.
- **Brand signal**: Restrained pine green (`#146c43` light / `#4dc48c` dark with dark ink `#112219`) strictly reserved for the single primary action per workspace, active tab underline, selected row rule, and keyboard focus ring.
- **Semantic platform chips**: Low-saturation category accents to isolate technical text without clutter — OpenAI teal, Anthropic amber-clay, Gemini cobalt, Creative plum.
- **Status semantics**: Always icon + text, never color alone. Healthy progress bars use `--atelier-ok` (never solid ink black).

## 2. Controls & Accessibility
- **One filled primary CTA per workspace** (`.atelier-btn-primary`); table row actions and pagination use secondary/ghost variants.
- **Crafted selects & inputs**: Tactile `--atelier-shadow-control`, `--atelier-field-border` (≥ 3:1 contrast in both modes), custom chevrons (no raw OS arrows), instant `:focus-visible` outline (`2px solid var(--atelier-focus)` — never transition `box-shadow` on focus and never strip `:focus-visible`).
- **Underline tabs**: Explicit `:focus-visible` ring separated from the bottom hairline; zero residual native black focus box on mouse click.
- **Modals**: Centered `<dialog>` (`PortalDialog`) with 2-column readable wide layout (~`720px`) for Create Key (`PortalKeyForm`), layered Escape closing nested menus before modals.
- **Typography**: Readable Chinese UI sans stack; monospace (`tabular-nums`) strictly for keys, Base URLs, model IDs, prices, tokens, latency, timestamps, and code/JSON.

## 3. Locked Workspace Decisions
1. **Sidebar-only balance card** (showing available balance + today's spend + top-up shortcut); no duplicate balance pill in the topbar.
2. **API Keys row actions**: Compact, equal-height 4-item inline rhythm (`接入` outlined secondary + `用量` / `Magpie` / `更多` ghost), filters collapsed behind counted disclosure on secondary options, 390px shows key #1 above the fold.
3. **Playground**: Unified split workbench (Request Editor + framed Prompt Editor + Response Inspector), explicit disabled reason beside Send, actionable 3-step empty readiness checklist, readable error diagnosis with next steps.
4. **Model Plaza**: Master-detail top-aligned inspector, actual sale price (input/output) prominent, cache secondary, official price collapsed by default.
5. **Client Connect (Magpie)**: Top install-status split (`已安装 / 未安装`) → single primary import action + inline manual config; HK Quota Plugin separated into its own optional group with inline copy.
