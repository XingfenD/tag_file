---
version: alpha
name: TagFile WebUI
description: Glassmorphism design system for the TagFile local file tagging, search, and AI review web interface.
colors:
  bg: "#e6f0ed"
  surface: "rgba(255, 255, 255, 0.4)"
  glass-bg: "rgba(255, 255, 255, 0.55)"
  glass-bg-strong: "rgba(255, 255, 255, 0.72)"
  glass-border: "rgba(255, 255, 255, 0.55)"
  glass-border-hover: "rgba(255, 255, 255, 0.70)"
  menu-bg: "rgba(255, 255, 255, 0.98)"
  border: "rgba(0, 0, 0, 0.06)"
  border-light: "rgba(0, 0, 0, 0.04)"
  ink: "#182422"
  ink-light: "#475855"
  ink-muted: "#5b6f6b"
  accent: "#0d9488"
  accent-dim: "#0f766e"
  accent-bg: "rgba(13, 148, 136, 0.10)"
  accent-glow: "rgba(13, 148, 136, 0.25)"
  on-accent: "#ffffff"
  danger: "#e05252"
  danger-dim: "#c0392b"
  danger-bg: "rgba(224, 82, 82, 0.1)"
  on-danger: "#ffffff"
  info: "#3b82f6"
  info-dim: "#1d4ed8"
  info-bg: "rgba(59, 130, 246, 0.1)"
  success: "#22c55e"
  success-dim: "#166534"
  success-bg: "rgba(34, 197, 94, 0.1)"
  warning: "#f59e0b"
  warning-dim: "#92400e"
  warning-bg: "rgba(245, 158, 11, 0.1)"
  sidebar-bg: "rgba(12, 26, 24, 0.88)"
  sidebar-text: "#a9c6bf"
  sidebar-active: "#2dd4bf"
  sidebar-border: "rgba(255, 255, 255, 0.06)"
  sidebar-brand: "#ffffff"
  sidebar-muted: "rgba(255, 255, 255, 0.6)"
typography:
  serif:
    fontFamily: "'Noto Serif SC', 'Source Han Serif SC', Georgia, serif"
  sans:
    fontFamily: "'Noto Sans SC', 'Source Han Sans SC', -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.6
  mono:
    fontFamily: "'SF Mono', 'Cascadia Code', 'Fira Code', 'Consolas', monospace"
  text-2xs:
    fontFamily: "'Noto Sans SC', 'Source Han Sans SC', -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: 10px
  text-xs:
    fontFamily: "'Noto Sans SC', 'Source Han Sans SC', -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: 11px
  text-sm:
    fontFamily: "'Noto Sans SC', 'Source Han Sans SC', -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: 12px
  text-md:
    fontFamily: "'Noto Sans SC', 'Source Han Sans SC', -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: 14px
    lineHeight: 1.6
  text-lg:
    fontFamily: "'Noto Serif SC', 'Source Han Serif SC', Georgia, serif"
    fontSize: 16px
    fontWeight: 700
    letterSpacing: 0.3px
  text-xl:
    fontFamily: "'Noto Serif SC', 'Source Han Serif SC', Georgia, serif"
    fontSize: 20px
    fontWeight: 700
    lineHeight: 28px
    letterSpacing: 0.3px
  text-2xl:
    fontFamily: "'Noto Serif SC', 'Source Han Serif SC', Georgia, serif"
    fontSize: 28px
    fontWeight: 700
    lineHeight: 1.1
  text-3xl:
    fontFamily: "'Noto Serif SC', 'Source Han Serif SC', Georgia, serif"
    fontSize: 40px
    fontWeight: 700
    lineHeight: 1.1
rounded:
  xs: 4px
  sm: 6px
  base: 8px
  pill: 999px
spacing:
  hair: 1px
  0-5: 2px
  "1": 4px
  "2": 8px
  "3": 12px
  "4": 16px
  "5": 20px
  "6": 24px
  "7": 32px
  "8": 48px
motion:
  transition:
    duration: 220ms
    timingFunction: ease
  transition-fast:
    duration: 150ms
    timingFunction: ease
  reveal:
    duration: 360ms
    timingFunction: cubic-bezier(0.22, 1, 0.36, 1)
  spring:
    duration: 150ms
    timingFunction: cubic-bezier(0.2, 0.9, 0.3, 1.3)
  loop:
    duration: 1450ms
    timingFunction: cubic-bezier(0.4, 0, 0.2, 1)
components:
  glass-panel:
    backgroundColor: "{colors.glass-bg}"
    rounded: "{rounded.base}"
    padding: "{spacing.5}"
  surface-card:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.base}"
  button-primary:
    backgroundColor: "{colors.accent-dim}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.base}"
    height: 34px
  button-danger:
    backgroundColor: "{colors.danger-dim}"
    textColor: "{colors.on-danger}"
    rounded: "{rounded.base}"
    height: 34px
  button-default:
    backgroundColor: "{colors.glass-bg}"
    textColor: "{colors.ink-light}"
    rounded: "{rounded.base}"
    height: 34px
  button-sm:
    rounded: "{rounded.base}"
    height: 28px
  input:
    backgroundColor: "{colors.glass-bg}"
    textColor: "{colors.ink}"
    rounded: "{rounded.base}"
    height: 34px
  badge:
    backgroundColor: "{colors.accent-bg}"
    textColor: "{colors.accent-dim}"
    rounded: "{rounded.pill}"
    height: 18px
  tag:
    backgroundColor: "{colors.accent-bg}"
    textColor: "{colors.accent-dim}"
    rounded: "{rounded.sm}"
---

## Overview

TagFile WebUI is a local-first web interface for organizing files with hierarchical tags, reviewing AI tag suggestions, searching indexed collections, and managing workspace configuration. Its visual language uses translucent glassmorphism surfaces over a cool teal-tinted ambient canvas, paired with a persistently dark navigation sidebar, serif section headings, sans-serif operational controls, and monospace technical metadata.

## Colors

- Reserve bright semantic roles (`accent`, `danger`, `info`, `success`, `warning`) for icons, borders, focus indicators, and translucent background tints. Use their `-dim` counterparts for text and solid action fills so foreground contrast meets WCAG AA across both themes.
- Pair solid accent and danger backgrounds with `on-accent` and `on-danger` foregrounds rather than fixed white, because dark-mode teal and coral fills require dark text.
- Keep `ink-muted` at full opacity on page and glass backgrounds without stacking extra opacity reductions on secondary copy.
- Keep overlay menus, dropdowns, and sticky tree directory rows on near-opaque `menu-bg` so underlying content does not bleed through blurred panels.
- Keep the navigation sidebar on a dark surface in both light and dark modes; its white brand and control accents stay invariant across themes.
- Under reduced-transparency preferences, replace translucent glass, ambient gradients, and grain with solid surfaces; when backdrop blur is unsupported, fall back to high-opacity glass panels.

## Themes

Light mode is the default; dark mode activates on the root theme attribute initialized from saved preference or system color scheme before body paint. Tokens omitted from the table stay identical across both themes.

| Token | Light | Dark |
| --- | --- | --- |
| `bg` | `#e6f0ed` | `#0c1a1e` |
| `surface` | `rgba(255, 255, 255, 0.4)` | `rgba(20, 38, 35, 0.35)` |
| `glass-bg` | `rgba(255, 255, 255, 0.55)` | `rgba(18, 32, 30, 0.5)` |
| `glass-bg-strong` | `rgba(255, 255, 255, 0.72)` | `rgba(24, 40, 37, 0.65)` |
| `glass-border` | `rgba(255, 255, 255, 0.55)` | `rgba(255, 255, 255, 0.08)` |
| `glass-border-hover` | `rgba(255, 255, 255, 0.70)` | `rgba(255, 255, 255, 0.15)` |
| `menu-bg` | `rgba(255, 255, 255, 0.98)` | `rgba(24, 40, 37, 0.98)` |
| `border` | `rgba(0, 0, 0, 0.06)` | `rgba(255, 255, 255, 0.06)` |
| `border-light` | `rgba(0, 0, 0, 0.04)` | `rgba(255, 255, 255, 0.03)` |
| `ink` | `#182422` | `#e6f0ee` |
| `ink-light` | `#475855` | `#aac2bc` |
| `ink-muted` | `#5b6f6b` | `#7a968f` |
| `accent` | `#0d9488` | `#2dd4bf` |
| `accent-dim` | `#0f766e` | `#14b8a6` |
| `accent-bg` | `rgba(13, 148, 136, 0.10)` | `rgba(45, 212, 191, 0.12)` |
| `accent-glow` | `rgba(13, 148, 136, 0.25)` | `rgba(45, 212, 191, 0.18)` |
| `on-accent` | `#ffffff` | `#0c1a1e` |
| `danger` | `#e05252` | `#f87171` |
| `danger-dim` | `#c0392b` | `#f66a6a` |
| `danger-bg` | `rgba(224, 82, 82, 0.1)` | `rgba(248, 113, 113, 0.12)` |
| `on-danger` | `#ffffff` | `#0c1a1e` |
| `info` | `#3b82f6` | `#60a5fa` |
| `info-dim` | `#1d4ed8` | `#93c5fd` |
| `info-bg` | `rgba(59, 130, 246, 0.1)` | `rgba(96, 165, 250, 0.12)` |
| `success` | `#22c55e` | `#4ade80` |
| `success-dim` | `#166534` | `#22c55e` |
| `success-bg` | `rgba(34, 197, 94, 0.1)` | `rgba(74, 222, 128, 0.12)` |
| `warning` | `#f59e0b` | `#fbbf24` |
| `warning-dim` | `#92400e` | `#f59e0b` |
| `warning-bg` | `rgba(245, 158, 11, 0.1)` | `rgba(251, 191, 36, 0.12)` |
| `sidebar-bg` | `rgba(12, 26, 24, 0.88)` | `rgba(8, 20, 18, 0.92)` |
| `sidebar-text` | `#a9c6bf` | `#92ada6` |
| `sidebar-active` | `#2dd4bf` | `#5eead4` |
| `sidebar-border` | `rgba(255, 255, 255, 0.06)` | `rgba(255, 255, 255, 0.04)` |

## Typography

- Pair the serif family for structural titles, brand wordmark, modal titles, and hero metric numbers with the sans-serif family for controls, tables, and body text; reserve monospace for file paths, IDs, file sizes, code snippets, and numeric counts.
- Apply tabular numerals to badges, pagination numbers, directory completion ratios, and counters so dynamic updates never shift layout horizontally.
- Use uppercase with expanded tracking for compact metadata labels such as table headers, section rail headings, and form labels.
- Keep all text sizes on the shared scale rooted at `text-md` so unstyled elements stay within the hierarchy.

## Layout

- Structure the shell as a fixed dark left sidebar beside a scrollable main canvas. On desktop, collapse the sidebar into an icon rail using only interpolatable properties; on mobile, switch to a slide-in drawer with a backdrop overlay.
- Use a two-column split layout across primary pages: a sticky section or directory rail on the left paired with a flexible main content area on the right. Lock outer viewport scrolling on workbench views (tag management, file list, and file detail) so internal trees and content panels scroll independently.
- On scroll-driven pages with a left rail, interpolate the sticky page header toward the rail width while keeping total header height constant via complementary padding and margin so scroll height never shifts.
- Follow four responsive breakpoints in descending order: tablet tightening, two-column overview statistics, mobile drawer with stacked panels, and compact mobile single-column metrics. On mobile, hide secondary section rails and convert data tables into stacked glass cards labeled by column headers.

## Elevation & Depth

- Express depth through four progressive glass shadow tiers paired with subtle inner top highlights and bottom edge shading: light lift for hover states, standard depth for panels and cards, raised depth for floating menus and hovered surfaces, and highest depth for modals and toasts.
- Layer a low-saturation multi-point ambient gradient behind translucent glass panels and a non-interactive fine grain overlay across the viewport so frosted surfaces catch tonal variation.
- Enforce single-layer containment: one content region maps to one glass panel. Subdivide inside a panel with flat surface cards, dashed grouping frames, or hairline dividers rather than nesting glass panels.
- Keep cross-component stacking on the shared z-index ladder (sticky headers, dropdowns, mobile drawer, modals, toasts, grain overlay) and elevate a card while a child dropdown is open so sibling frosted surfaces do not clip floating menus.

## Shapes

- Use `base` radius for primary panels, cards, standard buttons, inputs, segmented controls, and modals.
- Use `sm` radius for nested rows, compact controls, tags, dropdowns, and sidebar navigation items, and `xs` radius for checkboxes, thumbnails, scrollbars, and skeleton bars.
- Reserve `pill` radius for status badges, counters, progress tracks, pagination controls, and theme toggles.

## Motion & Micro-interaction

- Confine transitions to the shared duration and easing tokens: fast transitions for micro-interactions and hover reveals, standard transitions for panels, tabs, and disclosures, slower eased reveals for surface entry and circular theme switches, and a loop duration for skeleton shimmer and pulsing status indicators.
- Animate progress bars, skeleton shimmer, and reveal entries via composited transforms and opacity rather than width or layout properties.
- Stagger initial card and stat-grid reveals with a capped delay so list rebuilds never feel queued.
- Honor reduced-motion preferences by collapsing durations and delays, disabling decorative loops and shimmer overlays, and switching themes immediately without circular View Transitions.

## Components

- **Buttons**: Compose variants over a surface-neutral button base so primary, danger, default glass, ghost, and soft actions share sizing and focus geometry. Match standard buttons and form inputs to the same control height, use the compact height for secondary toolbar actions and small fixed-width decision buttons, and exempt micro inline actions from the height contract. Highlight solid primary and danger hovers by darkening the fill and lifting slightly instead of fading foreground opacity.
- **Forms & Select Menus**: Use custom glass listbox menus instead of native selects so expanded menus stay consistent with frosted surfaces, and render checkboxes with a spring-animated checkmark and indeterminate bar. Use borderless inline-editable inputs that reveal their frame on hover and edit in place without shifting line height.
- **Tables & Trees**: Reveal row actions on pointer hover and keyboard focus within the row, keeping them visible on touch devices. In file trees, stick ancestor directory rows by nesting depth on near-opaque backgrounds and reserve a fixed leading slot for batch checkboxes and status indicators so sibling names align.
- **Tags, Badges & Entity Chips**: Keep manual completion badges separate from AI workflow status badges (`running`, `pending`, `approved`, `failed`). Render entity names inside confirmation dialogs and toasts as static accent chips without hover lift.
- **Modals, Command Palette & Toasts**: Share one glass modal overlay with discrete show/hide transitions and managed focus trapping across confirmation dialogs, form modals, and the keyboard command palette. Tint toasts from a single semantic status color with a linear lifetime bar that pauses on hover or focus.
- **Icons & Skeletons**: Source all UI icons from one inline stroke SVG sprite inheriting current text color. Mirror row, card-stack, stat-number, and workbench layouts with glass shimmer skeletons during async loads to prevent layout shift.

## Do's and Don'ts

- Do draw keyboard focus rings with a single outline token rather than shadows that button or surface variants overwrite, switching to inset focus rings inside clipped controls such as segmented buttons.
- Do render markup through static templates, declarative Alpine bindings, or DOM APIs, keeping runtime data and active navigation state on the frontend.
- Don't nest glass panels inside glass panels; use flat surface cards or hairline section dividers for internal grouping.
- Don't use bright base semantic colors (`accent`, `danger`, `info`, `success`, `warning`) as text or solid button backgrounds; use their `-dim` variants.
- Don't inject runtime data, navigation labels, active states, or browser globals from server templates into HTML, and don't build HTML by concatenating strings.
- Don't rely on pointer hover alone to reveal interactive controls; pair hover reveals with keyboard focus visibility and keep touch actions visible.
