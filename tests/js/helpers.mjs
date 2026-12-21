import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';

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

const VENDOR_ALPINE = path.resolve(STATIC_JS, '../vendor/alpinejs.min.js');
const FIXTURES = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../fixtures');

export function fire(el, type, init = {}) {
  const view = el.ownerDocument.defaultView;
  el.dispatchEvent(new view.Event(type, { bubbles: true, cancelable: true, ...init }));
}

export function keydown(el, key, init = {}) {
  const view = el.ownerDocument.defaultView;
  const ev = new view.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });
  el.dispatchEvent(ev);
  return ev;
}

export async function mountPage(relPaths, { core = [], xData, build, fixture, stubs = {}, globals = {}, url = 'http://localhost/', beforeScripts, beforeAlpine } = {}) {
  const paths = Array.isArray(relPaths) ? relPaths : [relPaths];
  const warnings = [];
  const dom = new JSDOM('<!doctype html><html><body></body></html>', {
    runScripts: 'outside-only',
    pretendToBeVisual: true,
    url,
  });
  const sandbox = dom.window;
  const doc = sandbox.document;

  Object.assign(sandbox, {
    showToast: () => {},
    showConfirm: (msg, onOk) => { if (onOk) onOk(); },
    ...stubs,
    ...globals,
  });

  sandbox.console.warn = (...args) => { warnings.push(args.join(' ')); };
  if (beforeScripts) beforeScripts(sandbox, doc);

  for (const f of core) {
    sandbox.eval(readFileSync(path.join(STATIC_JS, 'core', f), 'utf8'));
  }
  for (const relPath of paths) {
    sandbox.eval(readFileSync(path.join(STATIC_JS, relPath), 'utf8'));
  }

  let root;
  if (fixture) {
    doc.body.innerHTML = '<div class="main">' + readFileSync(path.join(FIXTURES, `${fixture}.html`), 'utf8') + '</div>';
    root = Array.from(doc.body.querySelectorAll('[x-data]')).find((el) => el.getAttribute('x-data') === xData);
    if (!root) throw new Error(`fixture ${fixture} has no x-data="${xData}"`);
  } else {
    root = build(doc, sandbox);
    root.setAttribute('x-data', xData);
    doc.body.appendChild(root);
  }
  if (beforeAlpine) beforeAlpine(sandbox, doc, root);

  sandbox.eval(readFileSync(VENDOR_ALPINE, 'utf8'));
  const Alpine = sandbox.Alpine;
  const settle = async (rounds = 3) => {
    for (let i = 0; i < rounds; i++) {
      await new Promise((resolve) => setTimeout(resolve, 0));
      await Alpine.nextTick();
    }
  };
  await settle();

  const warning = warnings.find((w) => w.includes('Alpine Warning'));
  if (warning) throw new Error(warning);
  const data = root._x_dataStack && root._x_dataStack[0];
  if (!data) throw new Error(`x-data="${xData}" did not mount`);
  return { root, data, doc, sandbox, settle };
}
