# Home Scan & Import Design

## Intent

Move the «扫描与导入» card from the file page to the home console, and make its
collapse interaction match the config page's group cards. The file page keeps
only the file list and becomes a full-width page.

## Decisions

- The home card reuses the config group's collapse component: clickable header,
  chevron, `0fr/1fr` height transition, `inert` while collapsed, and a stored
  collapsed map in `localStorage`.
- The card starts collapsed on the home page; a stored choice wins after the
  first toggle. `configGroup` gains `cfg.startCollapsed`, default `false`, so
  config groups keep their current default-expanded behavior.
- The home section rail gains a «扫描与导入» item between «打标完成度» and
  «常用工作流», matching the card order.
- A successful scan or import refreshes `/api/stats` instead of reloading a
  file tree; the existing success/error toast is unchanged.
- The file page loses the card, its Alpine state/methods, and the now
  single-item rail. The file list takes the full content width and the page
  header keeps its full width (no rail, no width collapse).
- The «常用工作流» shortcut «扫描目录» anchors to `#home-scan` instead of
  navigating to `/files`.

## Non-goals

- No change to the scan or import API contracts.
- No change to the config page's collapse default or stored key.
- No change to the review page's «发起识别» toggle.

## Behaviour

- First visit to `/`: the scan card is collapsed; expanding it writes
  `{ "home-scan": false }` under `tagfile_home_scan_collapsed`.
- Reloading remembers the choice.
- The scan/import forms and buttons keep their current labels, endpoints and
  toast messages.
- `/files` shows only the file list; its empty state points to the home card.
- The file page header no longer narrows on scroll because the page has no
  rail.

## Testing

- JS: `configGroup` uses `startCollapsed` when nothing is stored and lets the
  stored value win.
- Go: rendered home contains the card with `#scan-form` and `#import-form`, and
  a rail link targeting `home-scan`.
- Go: rendered file page has no scan/import forms and no section rail.
- Gates: `go test ./...`, `node --test`, `make fe-check`.
