import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

/* 按序把指定脚本跑进一个 vm 沙箱并返回沙箱。顶层 function/var 声明自动
   成为沙箱属性；缺省 stub 只提供脚本运行时才引用的浏览器全局
   （API/showToast 由各测试注入）。 */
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

/* 挂载单个 Alpine.data 组件：自动加载依赖的 core 脚本、拦截 alpine:init 与
   Alpine.data 注册并返回实例化后的组件对象与沙箱。relPath 相对 static/js/。 */
export function mountAlpine(relPath, componentName, { core = [], stubs = {}, args = [] } = {}) {
  const listeners = {};
  const factories = {};
  const defaultDoc = {
    addEventListener: (evt, fn) => { listeners[evt] = fn; },
    querySelectorAll: () => [],
  };
  const doc = stubs.document
    ? { ...defaultDoc, ...stubs.document, addEventListener: (evt, fn) => { listeners[evt] = fn; } }
    : defaultDoc;
  const sandbox = loadCore(core, {
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    ...stubs,
    document: doc,
    Alpine: { data: (name, fn) => { factories[name] = fn; }, ...(stubs.Alpine || {}) },
  });
  vm.runInContext(readFileSync(path.join(STATIC_JS, relPath), 'utf8'), sandbox, { filename: relPath });
  if (listeners['alpine:init']) listeners['alpine:init']();
  const factory = factories[componentName];
  if (!factory) throw new Error(`Alpine component ${componentName} not registered by ${relPath}`);
  return { obj: factory.apply(Object.create(null), args), sandbox };
}
