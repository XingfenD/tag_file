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
