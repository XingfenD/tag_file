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

/* 挂载一个或多个脚本并实例化指定 Alpine.data 组件（relPaths 支持单文件或数组）。
   支持 Alpine.data / Alpine.store / Alpine.effect，返回 { obj, sandbox, stores, factories }。 */
export function mountAlpine(relPaths, componentName, { core = [], stubs = {}, args = [] } = {}) {
  const paths = Array.isArray(relPaths) ? relPaths : [relPaths];
  const initListeners = [];
  const factories = {};
  const stores = {};
  const addListener = (evt, fn) => {
    if (evt === 'alpine:init') initListeners.push(fn);
  };
  const defaultDoc = {
    addEventListener: addListener,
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
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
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
  return { obj, sandbox, stores, factories };
}

/* ── 极简 HTML 解析 ──
   组件返回的是 HTML 字符串，测试要断言的是结构与属性，而不是原始文本里
   恰好出现的片段（措辞、缩进、元素先后都不该牵动断言）。下面这套小工具把
   字符串解析成带范围的标记序列，提供按标签/类名/属性取元素、取元素内文本、
   比先后位置的入口。 */

const VOID_TAGS = new Set(['img', 'input', 'br', 'hr', 'meta', 'link', 'use',
  'path', 'circle', 'rect', 'source', 'area', 'col', 'embed', 'track', 'wbr',
  'polygon', 'polyline', 'ellipse', 'line', 'stop']);

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'", nbsp: ' ' };

function decodeText(text) {
  return text.replace(/&(#?\w+);/g, (all, name) => (name in ENTITIES ? ENTITIES[name] : all));
}

function parseAttrs(body) {
  const attrs = {};
  const re = /([^\s=/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/g;
  let m;
  while ((m = re.exec(body)) !== null) {
    const value = m[2] !== undefined ? m[2] : m[3] !== undefined ? m[3] : m[4] !== undefined ? m[4] : '';
    attrs[m[1].toLowerCase()] = decodeText(value);
  }
  return attrs;
}

/* parseHTML 返回标记序列：open 标记带 tag/attrs/end（其闭合标记的下标），
   text 标记带解码后的文本。 */
export function parseHTML(html) {
  const tokens = [];
  const re = /<([^>]*)>|([^<]+)/g;
  let m;
  while ((m = re.exec(html)) !== null) {
    if (m[2] !== undefined) {
      const text = decodeText(m[2].trim());
      if (text) tokens.push({ kind: 'text', text });
      continue;
    }
    const raw = m[1].trim();
    if (!raw || raw.startsWith('!') || raw.startsWith('?')) continue;
    if (raw.startsWith('/')) {
      tokens.push({ kind: 'close', tag: raw.slice(1).trim().toLowerCase() });
      continue;
    }
    const selfClosed = raw.endsWith('/');
    const body = selfClosed ? raw.slice(0, -1) : raw;
    const space = body.search(/\s/);
    const tag = (space < 0 ? body : body.slice(0, space)).toLowerCase();
    tokens.push({
      kind: 'open',
      tag,
      attrs: parseAttrs(space < 0 ? '' : body.slice(space)),
      selfClosing: selfClosed || VOID_TAGS.has(tag),
      end: tokens.length + 1,
    });
  }
  const stack = [];
  tokens.forEach((token, index) => {
    if (token.kind === 'open' && !token.selfClosing) {
      token.end = tokens.length;
      stack.push(token);
      return;
    }
    if (token.kind === 'close') {
      for (let i = stack.length - 1; i >= 0; i--) {
        if (stack[i].tag === token.tag) {
          stack[i].end = index;
          stack.length = i;
          break;
        }
      }
    }
  });
  return tokens;
}

function matches(token, want) {
  if (token.kind !== 'open') return false;
  if (want.tag && token.tag !== want.tag) return false;
  if (want.cls && !(token.attrs.class || '').split(/\s+/).includes(want.cls)) return false;
  for (const [name, value] of Object.entries(want.attrs || {})) {
    if (value === true) {
      if (!(name in token.attrs)) return false;
    } else if (token.attrs[name] !== value) {
      return false;
    }
  }
  return true;
}

/* findAll 返回所有匹配元素（含其 attrs/end），want 支持 tag / cls / attrs。 */
export function findAll(tokens, want) {
  return tokens.filter((token) => matches(token, want));
}

export function findFirst(tokens, want) {
  return findAll(tokens, want)[0] || null;
}

/* textOf 取出元素内部的文本节点，按出现顺序拼接。 */
export function textOf(tokens, token) {
  const parts = [];
  for (let i = tokens.indexOf(token) + 1; i < token.end; i++) {
    if (tokens[i].kind === 'text') parts.push(tokens[i].text);
  }
  return parts.join(' ').trim();
}

/* before 报告 a 是否排在 b 前面（同一份片段里的先后关系）。 */
export function before(tokens, a, b) {
  return tokens.indexOf(a) < tokens.indexOf(b);
}

/* attrNames 列出元素的全部属性名，用于断言「有 onerror 兜底」这类存在性。 */
export function attrNames(token) {
  return Object.keys(token.attrs);
}
