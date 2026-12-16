import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

/* 按序把指定脚本跑进一个 vm 沙箱并返回沙箱。顶层 function/var 声明自动
   成为沙箱属性；缺省 stub 只提供脚本运行时才引用的浏览器全局。 */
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

export function mapStore(init = {}) {
  const store = { ...init };
  return {
    store,
    getItem: (k) => (k in store ? store[k] : null),
    setItem: (k, v) => { store[k] = String(v); },
    removeItem: (k) => { delete store[k]; },
  };
}

/* 挂载一个或多个脚本并实例化指定 Alpine.data 组件（relPaths 支持单文件或数组）。
   支持 Alpine.data / Alpine.store / Alpine.effect，返回 { obj, sandbox, stores, factories }。
   opts.props 在 init 之前合并进实例（$el、$dispatch 等）；opts.initialize
   调用 obj.init()。 */
export function mountAlpine(relPaths, componentName, { core = [], stubs = {}, args = [], props = null, initialize = false } = {}) {
  const paths = Array.isArray(relPaths) ? relPaths : [relPaths];
  const initListeners = [];
  const factories = {};
  const stores = {};
  const addListener = (evt, fn) => {
    if (evt === 'alpine:init') initListeners.push(fn);
  };
  const defaultDoc = {
    addEventListener: addListener,
    removeEventListener: () => {},
    getElementById: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  const doc = { ...defaultDoc, ...(stubs.document || {}) };
  const extraListener = stubs.document && stubs.document.addEventListener;
  doc.addEventListener = (evt, fn) => {
    addListener(evt, fn);
    if (extraListener && evt !== 'alpine:init') extraListener(evt, fn);
  };
  const alpine = {
    data: (name, fn) => { factories[name] = fn; },
    store: (name, val) => {
      if (val !== undefined) stores[name] = val;
      return stores[name];
    },
    effect: (fn) => { fn(); },
    ...(stubs.Alpine || {}),
  };
  const sandbox = loadCore(core, {
    localStorage: mapStore(),
    sessionStorage: mapStore(),
    ...stubs,
    document: doc,
    Alpine: alpine,
  });
  for (const relPath of paths) {
    vm.runInContext(readFileSync(path.join(STATIC_JS, relPath), 'utf8'), sandbox, { filename: relPath });
  }
  for (const fn of initListeners) fn();
  const factory = componentName ? factories[componentName] : null;
  if (componentName && !factory) {
    throw new Error(`Alpine component ${componentName} not registered by ${paths.join(', ')}`);
  }
  const obj = factory ? factory.apply(Object.create(null), args) : null;
  if (obj && props) Object.assign(obj, props);
  if (obj && initialize && typeof obj.init === 'function') obj.init();
  return { obj, sandbox, stores, factories };
}

function camelToDataAttr(k) {
  return 'data-' + String(k).replace(/[A-Z]/g, (m) => '-' + m.toLowerCase());
}

function matchSimpleSelector(el, sel) {
  if (!el || el.nodeType !== 1) return false;
  let rest = sel.trim();
  const nots = [];
  rest = rest.replace(/:not\(([^)]+)\)/g, (_, inner) => { nots.push(inner.trim()); return ''; });
  const attrs = [];
  rest = rest.replace(/\[([^\]=]+)(?:="([^"]*)")?\]/g, (_, k, v) => { attrs.push([k.trim(), v]); return ''; });
  const parts = rest.match(/([#.]?[a-zA-Z0-9_-]+)/g) || [];
  for (const p of parts) {
    if (p.startsWith('#')) {
      if (el.id !== p.slice(1)) return false;
    } else if (p.startsWith('.')) {
      if (!el.classList.contains(p.slice(1))) return false;
    } else if (el.tagName !== p.toUpperCase()) {
      return false;
    }
  }
  for (const [k, v] of attrs) {
    if (!el.hasAttribute(k)) return false;
    if (v !== undefined && el.getAttribute(k) !== v) return false;
  }
  for (const inner of nots) {
    if (matchSimpleSelector(el, inner)) return false;
  }
  return true;
}

function queryMatches(root, selector, firstOnly) {
  const results = [];
  const groups = selector.split(',').map((s) => s.trim()).filter(Boolean);
  const seen = new Set();
  for (const raw of groups) {
    const scoped = raw.startsWith(':scope');
    const expr = scoped ? raw.slice(':scope'.length).trim() : raw;
    const tokens = expr.match(/>|[^\s>]+/g) || [];
    if (!tokens.length) continue;
    let pool = [root];
    let directOnly = false;
    for (let i = 0; i < tokens.length; i++) {
      const tok = tokens[i];
      if (tok === '>') { directOnly = true; continue; }
      const next = [];
      const addIfMatch = (n) => { if (matchSimpleSelector(n, tok)) next.push(n); };
      for (const base of pool) {
        if (directOnly) {
          for (const ch of base.children) addIfMatch(ch);
        } else {
          (function walk(p) {
            for (const ch of p.children) {
              addIfMatch(ch);
              walk(ch);
            }
          })(base);
        }
      }
      pool = next;
      directOnly = false;
    }
    for (const hit of pool) {
      if (!seen.has(hit)) {
        seen.add(hit);
        results.push(hit);
        if (firstOnly) return results[0];
      }
    }
  }
  return firstOnly ? null : results;
}

class FakeText {
  constructor(text) {
    this.nodeType = 3;
    this.textContent = String(text);
    this.parentNode = null;
  }
}

class FakeFragment {
  constructor() {
    this.nodeType = 11;
    this.childNodes = [];
  }
  get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
  appendChild(child) {
    if (!child) return child;
    if (child.nodeType === 11) {
      while (child.childNodes.length) this.appendChild(child.childNodes[0]);
      return child;
    }
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    this.childNodes.push(child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) {
      this.childNodes.splice(idx, 1);
      child.parentNode = null;
    }
    return child;
  }
}

export class FakeElement {
  constructor(tag, namespaceURI = null) {
    this.nodeType = 1;
    this.tagName = String(tag).toUpperCase();
    this.namespaceURI = namespaceURI;
    this.parentNode = null;
    this.childNodes = [];
    this._attrs = {};
    this._classes = new Set();
    this._styles = {};
    const self = this;
    this.classList = {
      add: (...cs) => { cs.forEach((c) => c && self._classes.add(c)); self._syncClassAttr(); },
      remove: (...cs) => { cs.forEach((c) => self._classes.delete(c)); self._syncClassAttr(); },
      contains: (c) => self._classes.has(c),
      toggle: (c, force) => {
        const on = force === undefined ? !self._classes.has(c) : !!force;
        if (on) self._classes.add(c); else self._classes.delete(c);
        self._syncClassAttr();
        return on;
      },
    };
    this.style = new Proxy(this._styles, {
      get: (target, prop) => {
        if (prop === 'setProperty') return (k, v) => { target[k] = String(v); };
        if (prop === 'getPropertyValue') return (k) => target[k] || '';
        return target[prop] || '';
      },
      set: (target, prop, val) => { target[prop] = String(val); return true; },
    });
    this.dataset = new Proxy({}, {
      get: (_, prop) => self.getAttribute(camelToDataAttr(prop)) ?? undefined,
      set: (_, prop, val) => { self.setAttribute(camelToDataAttr(prop), String(val)); return true; },
      deleteProperty: (_, prop) => { self.removeAttribute(camelToDataAttr(prop)); return true; },
    });
  }
  _syncClassAttr() {
    const val = Array.from(this._classes).join(' ');
    if (val) this._attrs.class = val;
    else delete this._attrs.class;
  }
  get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
  get firstElementChild() { return this.children[0] || null; }
  get className() { return Array.from(this._classes).join(' '); }
  set className(v) {
    this._classes = new Set(String(v || '').split(/\s+/).filter(Boolean));
    this._syncClassAttr();
  }
  get id() { return this._attrs.id || ''; }
  set id(v) { this.setAttribute('id', v); }
  get open() { return this.hasAttribute('open'); }
  set open(v) { if (v) this.setAttribute('open', ''); else this.removeAttribute('open'); }
  get textContent() {
    return this.childNodes.map((n) => n.textContent || '').join('');
  }
  set textContent(v) {
    this.childNodes.forEach((n) => { n.parentNode = null; });
    this.childNodes = [];
    if (v !== '' && v !== null && v !== undefined) {
      const t = new FakeText(v);
      t.parentNode = this;
      this.childNodes.push(t);
    }
  }
  setAttribute(k, v) {
    if (k === 'class') { this.className = v; return; }
    this._attrs[k] = String(v);
  }
  getAttribute(k) { return k in this._attrs ? this._attrs[k] : null; }
  hasAttribute(k) { return k in this._attrs; }
  removeAttribute(k) {
    if (k === 'class') this._classes.clear();
    delete this._attrs[k];
  }
  appendChild(child) {
    if (!child) return child;
    if (child.nodeType === 11) {
      while (child.childNodes.length) this.appendChild(child.childNodes[0]);
      return child;
    }
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    this.childNodes.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!child) return child;
    if (child.nodeType === 11) {
      while (child.childNodes.length) this.insertBefore(child.childNodes[0], ref);
      return child;
    }
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    if (!ref) { this.childNodes.push(child); return child; }
    const idx = this.childNodes.indexOf(ref);
    if (idx < 0) this.childNodes.push(child);
    else this.childNodes.splice(idx, 0, child);
    return child;
  }
  removeChild(child) {
    const idx = this.childNodes.indexOf(child);
    if (idx >= 0) {
      this.childNodes.splice(idx, 1);
      child.parentNode = null;
    }
    return child;
  }
  replaceChild(next, old) {
    const idx = this.childNodes.indexOf(old);
    if (idx < 0) return old;
    if (next.parentNode) next.parentNode.removeChild(next);
    next.parentNode = this;
    old.parentNode = null;
    this.childNodes[idx] = next;
    return old;
  }
  replaceChildren(...nodes) {
    this.childNodes.forEach((n) => { n.parentNode = null; });
    this.childNodes = [];
    for (const n of nodes) this.appendChild(typeof n === 'string' ? new FakeText(n) : n);
  }
  replaceWith(next) {
    if (this.parentNode) this.parentNode.replaceChild(next, this);
  }
  remove() {
    if (this.parentNode) this.parentNode.removeChild(this);
  }
  addEventListener() {}
  removeEventListener() {}
  matches(sel) {
    return sel.split(',').some((s) => matchSimpleSelector(this, s));
  }
  closest(sel) {
    let cur = this;
    while (cur && cur.nodeType === 1) {
      if (cur.matches(sel)) return cur;
      cur = cur.parentNode;
    }
    return null;
  }
  querySelector(sel) { return queryMatches(this, sel, true); }
  querySelectorAll(sel) { return queryMatches(this, sel, false); }
}

export function createFakeDocument() {
  const body = new FakeElement('body');
  const doc = {
    body,
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (ns, tag) => new FakeElement(tag, ns),
    createTextNode: (text) => new FakeText(text),
    createDocumentFragment: () => new FakeFragment(),
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    getElementById: (id) => body.querySelector('#' + id),
  };
  return doc;
}
