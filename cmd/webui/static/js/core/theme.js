/* ═══════════════════════════════════════════
   TagFile — Theme Toggle (Glassmorphism)
   ═══════════════════════════════════════════ */

(function () {
  var STORAGE_KEY = 'tagfile-theme';

  function getSystemTheme() {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function readStoredTheme() {
    try { return localStorage.getItem(STORAGE_KEY); } catch (e) { return null; }
  }

  function getTheme() {
    return readStoredTheme() || getSystemTheme();
  }

  function applyTheme(theme) {
    // 图标与文案都由 CSS 按 data-theme 切换，head 中执行时 body 尚未存在
    document.documentElement.setAttribute('data-theme', theme);
  }

  // Apply immediately to prevent flash
  applyTheme(getTheme());

  window.toggleTheme = function () {
    var current = getTheme();
    var next = current === 'dark' ? 'light' : 'dark';
    try { localStorage.setItem(STORAGE_KEY, next); } catch (e) {}
    var reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (!document.startViewTransition || reduce) { applyTheme(next); return; }
    var btn = document.querySelector('.theme-toggle-btn');
    if (btn) {
      var r = btn.getBoundingClientRect();
      var x = r.left + r.width / 2;
      var y = r.top + r.height / 2;
      var s = document.documentElement.style;
      s.setProperty('--vt-x', x + 'px');
      s.setProperty('--vt-y', y + 'px');
      s.setProperty('--vt-r', Math.hypot(Math.max(x, window.innerWidth - x),
        Math.max(y, window.innerHeight - y)) + 'px');
    }
    document.startViewTransition(function () { applyTheme(next); });
  };

  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', function (e) {
    if (!readStoredTheme()) {
      applyTheme(e.matches ? 'dark' : 'light');
    }
  });
})();
