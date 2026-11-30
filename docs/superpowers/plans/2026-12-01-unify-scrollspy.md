# Scrollspy Unification Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the duplicated IntersectionObserver logic in `sectionNav` and the config page with one shared scrollspy primitive, without changing the root margins, the active highlight, or the config dirty/badge states.

**Architecture:** A new `core/scrollspy.js` exposes `observeSections(targets, rootMargin, onActive)`, which observes a list of elements, reports the id of each intersecting target, and returns a disconnect function. `sectionNav` (Alpine component) and `configPage.observeCards` both delegate to it. Config's dirty dots and invalid-count badges stay in the Alpine component and template; the shared helper only owns "which section is active".

**Tech Stack:** Go html/template, Alpine.js, vanilla JS, Node's built-in test runner.

**Spec:** `docs/superpowers/specs/2026-11-30-page-rail-and-header-design.md` (shell and rail geometry). This plan is behavior-preserving; it does not change that design.

## Global Constraints

- Preserve the current root margins exactly: section rails `-80px 0px -65% 0px`; config `-96px 0px -60% 0px`.
- Preserve `active` / `activeNav` names and the `jump` / `jumpTo` behavior.
- Config dirty dots (`groupDirty`) and invalid badges (`groupInvalidCount`) are not part of the scrollspy and must not move.
- No visual, markup, or CSS changes. Per `AGENTS.md`, any final merge/release touching `cmd/webui/` should update `docs/CHANGELOG_webui.md` and `WebuiVersion`.
- Every new JS file must be loaded by exactly one template (`scripts/check_frontend.sh`).

## Review Focus

- IntersectionObserver absent: both navs must keep working for clicks; only automatic highlighting is skipped.
- Config cards render after the async schema load: the observer must attach after `$nextTick`, and re-attach when `observeCards` runs again.
- Re-observation must disconnect the previous observer, or two callbacks fight over `activeNav`.
- Missing target ids must not set a false active state.
- Script order: `scrollspy.js` must exist before Alpine initializes the components; all core scripts are synchronous and run before Alpine's deferred script.

---

### Task 1: Shared scrollspy primitive

**Files:**
- Create: `cmd/webui/static/js/core/scrollspy.js`
- Modify: `cmd/webui/templates/base.html` (add the script before `core/components.js`)
- Test: `tests/js/scrollspy.test.mjs`

**Interfaces:**
- Produces: `observeSections(targets, rootMargin, onActive) -> function disconnect()`
  - `targets`: array-like of DOM elements with an `id`.
  - `rootMargin`: string passed to `IntersectionObserver`.
  - `onActive`: called as `onActive(id)` for every intersecting entry.
  - Returns a function that disconnects the observer; a no-op when `IntersectionObserver` is unavailable.

- [ ] **Step 1: Write the failing test**

`tests/js/scrollspy.test.mjs`:

```js
import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

function fakeObserver(instances) {
  return function Observer(cb) {
    this.cb = cb;
    this.targets = [];
    this.disconnected = false;
    this.observe = (el) => this.targets.push(el);
    this.disconnect = () => { this.disconnected = true; };
    instances.push(this);
  };
}

test('observeSections observes every target and reports only intersecting ids', () => {
  const instances = [];
  const s = loadCore(['scrollspy.js'], { IntersectionObserver: fakeObserver(instances) });
  const targets = [{ id: 'a' }, { id: 'b' }];
  const active = [];

  const disconnect = s.observeSections(targets, '-80px 0px -65% 0px', (id) => active.push(id));

  assert.equal(instances.length, 1);
  assert.deepEqual(instances[0].targets, targets);
  instances[0].cb([
    { isIntersecting: true, target: { id: 'a' } },
    { isIntersecting: false, target: { id: 'b' } },
  ]);
  assert.deepEqual(active, ['a']);

  disconnect();
  assert.equal(instances[0].disconnected, true);
});

test('observeSections returns a no-op disconnect when IntersectionObserver is missing', () => {
  const s = loadCore(['scrollspy.js'], {});
  const disconnect = s.observeSections([{ id: 'a' }], '-80px 0px -65% 0px', () => {});
  assert.equal(typeof disconnect, 'function');
  assert.doesNotThrow(disconnect);
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `node --test tests/js/scrollspy.test.mjs`
Expected: FAIL because `scrollspy.js` does not exist.

- [ ] **Step 3: Implement `observeSections`**

Create `cmd/webui/static/js/core/scrollspy.js`:

```js
/* ═══════════════════════════════════════════
   TagFile — Scrollspy
   把一组区块的 IntersectionObserver 收敛到一处：观察、回报当前 id、
   返回 disconnect。目录高亮与配置页目录共用这一份实现。
   ═══════════════════════════════════════════ */

function observeSections(targets, rootMargin, onActive) {
  if (typeof IntersectionObserver === 'undefined' || !targets || !targets.length) return function () {};

  var observer = new IntersectionObserver(function (entries) {
    entries.forEach(function (en) {
      if (en.isIntersecting && en.target && en.target.id) onActive(en.target.id);
    });
  }, { rootMargin: rootMargin });

  Array.prototype.forEach.call(targets, function (el) {
    if (el) observer.observe(el);
  });

  return function () { observer.disconnect(); };
}
```

Add to `cmd/webui/templates/base.html`, immediately before `core/components.js`:

```html
<script src="/static/js/core/scrollspy.js"></script>
```

- [ ] **Step 4: Run the test and the front-end gate**

Run: `node --test tests/js/scrollspy.test.mjs`
Expected: PASS (2 tests).

Run: `bash scripts/check_frontend.sh`
Expected: `fe-check OK`.

- [ ] **Step 5: Commit**

```bash
git add cmd/webui/static/js/core/scrollspy.js cmd/webui/templates/base.html tests/js/scrollspy.test.mjs
git commit -m "feat(webui): add a shared section scrollspy"
```

---

### Task 2: Drive the section rail with the shared scrollspy

**Files:**
- Modify: `cmd/webui/static/js/core/components.js` (`sectionNav` component)
- Modify: `tests/js/section_nav.test.mjs`

**Interfaces:**
- Consumes: `observeSections(targets, rootMargin, onActive)` from Task 1.
- Produces: `sectionNav` keeps `active`, `jump(id)`, and gains `disconnect()` teardown.

- [ ] **Step 1: Update the test**

In `tests/js/section_nav.test.mjs`, update `loadComponents` to load both scripts:

```js
loadCore(['scrollspy.js', 'components.js'], { ... });
```

Stub `IntersectionObserver` with an instance collector:

```js
const instances = [];
function Observer(cb) {
  this.cb = cb;
  this.targets = [];
  this.observe = (el) => this.targets.push(el);
  this.disconnect = () => { this.disconnected = true; };
  instances.push(this);
}
```

Replace the old `nav.observer` assertions with:

```js
nav.init();
assert.deepEqual(instances[0].targets.map((el) => el.id), ['home-overview', 'home-progress']);
instances[0].cb([{ isIntersecting: true, target: { id: 'home-progress' } }]);
assert.equal(nav.active, 'home-progress');
nav.destroy();
assert.equal(instances[0].disconnected, true);
```

Add a missing-target case to the same test: one link resolving to `null` must not be observed.

```js
const links = [
  { getAttribute: () => 'home-overview' },
  { getAttribute: () => 'missing' },
  { getAttribute: () => 'home-progress' },
];
// getElementById returns null for 'missing'
assert.deepEqual(instances[0].targets.map((el) => el.id), ['home-overview', 'home-progress']);
```

Keep the existing `jump` test unchanged.

- [ ] **Step 2: Run it to verify it fails**

Run: `node --test tests/js/section_nav.test.mjs`
Expected: FAIL because `sectionNav` still builds its own observer.

- [ ] **Step 3: Rewrite `sectionNav`**

In `cmd/webui/static/js/core/components.js`, replace the `init` body and add `destroy`:

```js
Alpine.data('sectionNav', function() {
  return {
    active: '',
    disconnect: null,

    init: function() {
      var self = this;
      var targets = [];
      Array.prototype.forEach.call(this.$el.querySelectorAll('[data-target]'), function(a) {
        var el = document.getElementById(a.getAttribute('data-target'));
        if (el) targets.push(el);
      });
      this.disconnect = observeSections(targets, '-80px 0px -65% 0px', function(id) {
        self.active = id;
      });
    },

    destroy: function() {
      if (this.disconnect) this.disconnect();
    },

    jump: function(id) {
      var el = document.getElementById(id);
      if (!el) return;
      this.active = id;
      el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  };
});
```

- [ ] **Step 4: Run the tests and the front-end gate**

Run: `node --test tests/js/section_nav.test.mjs`
Expected: PASS.

Run: `bash scripts/check_frontend.sh`
Expected: `fe-check OK`.

- [ ] **Step 5: Commit**

```bash
git add cmd/webui/static/js/core/components.js tests/js/section_nav.test.mjs
git commit -m "refactor(webui): drive the section rail with the shared scrollspy"
```

---

### Task 3: Drive the config nav with the shared scrollspy

**Files:**
- Modify: `cmd/webui/static/js/pages/config/main.js`
- Modify: `tests/js/helpers.mjs` (add a page-script loader)
- Create: `tests/js/config_nav.test.mjs`

**Interfaces:**
- Consumes: `observeSections(targets, rootMargin, onActive)` from Task 1.
- Produces: `configPage` keeps `activeNav`, `jumpTo(id)`, and `observeCards()`; `observeCards` replaces `navObserver` with `disconnectNav`.

- [ ] **Step 1: Add the page-script loader**

In `tests/js/helpers.mjs`, replace the current `CORE` constant and `loadCore` body with a shared runner:

```js
const STATIC_JS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../cmd/webui/static/js');

function runScripts(files, base, stubs) {
  const sandbox = {
    showToast: () => {},
    showConfirm: (msg, onOk) => { if (onOk) onOk(); },
    console,
    URLSearchParams,
    setTimeout,
    ...stubs,
  };
  vm.createContext(sandbox);
  for (const f of files) {
    vm.runInContext(readFileSync(path.join(base, f), 'utf8'), sandbox, { filename: f });
  }
  return sandbox;
}

export function loadCore(files, stubs = {}) {
  return runScripts(files, path.join(STATIC_JS, 'core'), stubs);
}

export function loadPage(files, stubs = {}) {
  return runScripts(files, path.join(STATIC_JS, 'pages'), stubs);
}
```

`loadCore` behavior must stay identical for every existing test.

- [ ] **Step 2: Write the failing config test**

`tests/js/config_nav.test.mjs`:

```js
import test from 'node:test';
import assert from 'node:assert';
import { loadPage } from './helpers.mjs';

function loadConfig() {
  let initCb;
  const components = {};
  const sandbox = loadPage(['config/main.js'], {
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    Alpine: { data: (name, factory) => { components[name] = factory; } },
  });
  initCb();
  return { sandbox, components };
}

test('observeCards re-observes the rendered cards and tracks the active id', () => {
  const calls = [];
  const disconnected = [];
  const targets = [{ id: 'config-card-a' }];
  const { sandbox, components } = loadConfig();
  sandbox.document.querySelectorAll = () => targets;
  sandbox.observeSections = (els, margin, cb) => {
    calls.push({ els, margin, cb });
    return () => disconnected.push(margin);
  };

  const page = components.configPage();
  page.observeCards();

  assert.equal(calls.length, 1);
  assert.equal(calls[0].els, targets);
  assert.equal(calls[0].margin, '-96px 0px -60% 0px');
  calls[0].cb('config-card-a');
  assert.equal(page.activeNav, 'config-card-a');

  page.observeCards();
  assert.deepEqual(disconnected, ['-96px 0px -60% 0px']);
  assert.equal(calls.length, 2);
});
```

- [ ] **Step 3: Run it to verify it fails**

Run: `node --test tests/js/config_nav.test.mjs`
Expected: FAIL because `observeCards` still constructs its own observer.

- [ ] **Step 4: Delegate config's observer**

In `cmd/webui/static/js/pages/config/main.js`:

- Replace `navObserver: null,` with `disconnectNav: null,`.
- Add `destroy: function() { if (this.disconnectNav) this.disconnectNav(); },` for symmetric teardown.
- Replace the body of `observeCards`:

```js
observeCards: function() {
  var self = this;
  if (this.disconnectNav) this.disconnectNav();
  this.disconnectNav = observeSections(
    document.querySelectorAll('.config-group, #config-card-export'),
    '-96px 0px -60% 0px',
    function(id) { self.activeNav = id; }
  );
}
```

Leave `jumpTo`, `groupDirty`, `groupInvalidCount`, and the template untouched.

- [ ] **Step 5: Run the tests and the front-end gate**

Run: `node --test tests/js/config_nav.test.mjs tests/js/section_nav.test.mjs tests/js/scrollspy.test.mjs`
Expected: PASS.

Run: `bash scripts/check_frontend.sh`
Expected: `fe-check OK`.

- [ ] **Step 6: Commit**

```bash
git add cmd/webui/static/js/pages/config/main.js tests/js/helpers.mjs tests/js/config_nav.test.mjs
git commit -m "refactor(webui): drive the config nav with the shared scrollspy"
```

---

### Task 4: Browser verification

**Files:** none.

- [ ] **Step 1: Run the dev server**

`go run ./cmd/webui --source "/Users/xingfend/Movies/暂时" --addr :8089`

- [ ] **Step 2: Verify both observers**

- `/config`: scroll through the config cards; the left nav highlights the visible group. Click a nav item; the card scrolls under the sticky header. Edit a field; the dirty dot still appears. Trigger an invalid value; the red badge still appears.
- `/files` or `/review`: scroll; the section rail highlights the section. Click a rail link; the target lands below the header.
- No console errors.

- [ ] **Step 3: Run the full gates**

```bash
go test ./... -count=1
node --test tests/js/*.test.mjs
bash scripts/check_frontend.sh
```

Expected: all green; JS count 132 (129 baseline + 3 new scrollspy/config tests).

- [ ] **Step 4: No commit unless verification required a fix**

This task is a gate, not a deliverable.
