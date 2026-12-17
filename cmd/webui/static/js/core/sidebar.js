(function () {
  var KEY = 'tagfile_dir_width';
  var MIN = 180, MAX = 480, STEP = 16;

  function clamp(w) { return Math.min(MAX, Math.max(MIN, w)); }

  function apply(w) {
    if (w == null) document.documentElement.style.removeProperty('--dir-sidebar-w');
    else document.documentElement.style.setProperty('--dir-sidebar-w', w + 'px');
  }

  function currentW(aside) {
    if (aside) return Math.round(aside.getBoundingClientRect().width);
    var v = parseInt(document.documentElement.style.getPropertyValue('--dir-sidebar-w'), 10);
    return isNaN(v) ? MIN : v;
  }

  var stored = parseInt(readStored(localStorage, KEY, ''), 10);
  if (!isNaN(stored)) apply(clamp(stored));

  var collapseBtn = document.getElementById('nav-collapse');
  if (collapseBtn) collapseBtn.addEventListener('click', function () {
    var collapsed = document.documentElement.classList.toggle('nav-collapsed');
    writeStored(localStorage, 'tagfile_sidebar_collapsed', collapsed ? '1' : '0');
  });

  document.querySelectorAll('.dir-resize').forEach(function (el) {
    var targetId = el.getAttribute('aria-controls');
    var aside = targetId ? document.getElementById(targetId) : null;
    if (!aside) {
      console.warn('dir-resize: aria-controls target not found', targetId || '');
      return;
    }

    function save() { writeStored(localStorage, KEY, String(currentW(aside))); }

    el.addEventListener('pointerdown', function (e) {
      e.preventDefault();
      var startX = e.clientX, startW = currentW(aside);
      el.classList.add('dragging');
      el.setPointerCapture(e.pointerId);
      /* 宽度变量写根元素会重排整页，pointermove 频率可能高于帧率：
         只记最新坐标，按帧落一次。 */
      var frame = 0, pendingX = startX, appliedW = startW;
      function flush() {
        frame = 0;
        var w = clamp(startW + (pendingX - startX));
        if (w === appliedW) return;
        appliedW = w;
        apply(w);
      }
      function move(ev) {
        pendingX = ev.clientX;
        if (frame) return;
        frame = window.requestAnimationFrame ? window.requestAnimationFrame(flush) : 0;
        if (!frame) flush();
      }
      function up() {
        if (frame) {
          (window.cancelAnimationFrame || function () {})(frame);
          frame = 0;
          flush();
        }
        el.classList.remove('dragging');
        el.removeEventListener('pointermove', move);
        el.removeEventListener('pointerup', up);
        el.removeEventListener('pointercancel', up);
        save();
      }
      el.addEventListener('pointermove', move);
      el.addEventListener('pointerup', up);
      el.addEventListener('pointercancel', up);
    });

    el.addEventListener('dblclick', function () {
      removeStored(localStorage, KEY);
      apply(null);
    });

    el.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
        e.preventDefault();
        apply(clamp(currentW(aside) + (e.key === 'ArrowRight' ? STEP : -STEP)));
        save();
      } else if (e.key === 'Enter') {
        removeStored(localStorage, KEY);
        apply(null);
      }
    });
  });

  /* ── 顶栏滚动进度 ──
     把滚动位置映射成 0..1 的 --header-progress，标题栏据此插值宽度、内边距与字号。 */
  var HEADER_SCROLL_RANGE = 80;

  function headerProgress(scrollTop, range) {
    var r = Number(range);
    if (!isFinite(r) || r <= 0) r = HEADER_SCROLL_RANGE;
    var y = Number(scrollTop) || 0;
    if (y <= 0) return 0;
    if (y >= r) return 1;
    return y / r;
  }

  /* 可滚动距离不足一个标题行程的页面滚到底也收不满：进度范围取两者较小值，
     保证每页滚到底标题都落到目录栏宽度。 */
  function headerScrollRange(scrollHeight, clientHeight, range) {
    var r = Number(range);
    if (!isFinite(r) || r <= 0) r = HEADER_SCROLL_RANGE;
    var max = Math.max(0, (Number(scrollHeight) || 0) - (Number(clientHeight) || 0));
    return max > 0 ? Math.min(r, max) : r;
  }

  /* 标题块从原位到内容顶部的距离：滚动这么远时，内容顶端正好到达原标题栏顶，
     动画也在此刻收满。内边距与下边距互补，所以任意 --hp 下这个和都相同。 */
  function headerTravelRange(offsetHeight, marginBottom, fallback) {
    var span = (Number(offsetHeight) || 0) + (Number(marginBottom) || 0);
    return span > 0 ? span : (Number(fallback) || HEADER_SCROLL_RANGE);
  }

  function bindHeaderScroll() {
    var main = document.querySelector('.main');
    var header = main ? main.querySelector('.page-header') : null;
    if (!main || !header) return;
    if (header.classList.contains('page-header--rail') || !main.querySelector('.dir-sidebar')) return;

    var ticking = false;

    function update() {
      ticking = false;
      var y = main.scrollTop || 0;
      var max = (main.scrollHeight || 0) - (main.clientHeight || 0);
      var style = window.getComputedStyle ? window.getComputedStyle(header) : null;
      var travel = headerTravelRange(header.offsetHeight, style ? parseFloat(style.marginBottom) : 0);
      var range = headerScrollRange(main.scrollHeight, main.clientHeight, travel);
      var p = headerProgress(y, range);
      // 小数高度会让 scrollTop 停在 max - 0.5 之类的位置：滚到底直接钉到 1，
      // 保证标题块与目录栏同宽。
      if (max > 0 && y >= max - 1) p = 1;
      main.style.setProperty('--header-progress', p.toFixed(4));
    }

    function schedule() {
      if (ticking) return;
      ticking = true;
      (window.requestAnimationFrame || function (fn) { fn(); })(update);
    }

    update();
    main.addEventListener('scroll', schedule, { passive: true });
    // 异步数据把页面撑高、或窗口尺寸变化时，在下一次滚动前也重算一次。
    if (window.addEventListener) window.addEventListener('resize', schedule);
    if (window.ResizeObserver) {
      new window.ResizeObserver(schedule).observe(main.querySelector('.page-layout') || main);
    }
  }

  bindHeaderScroll();

  // 窄屏抽屉：开=body.sidebar-open；遮罩 / Esc / 点导航链接三路收起。
  // 导航链接由 Alpine 渲染，收起走 document 级事件委托。
  function bindSidebarDrawer() {
    function close() { document.body.classList.remove('sidebar-open'); }
    var toggle = document.getElementById('sidebar-toggle');
    if (toggle) toggle.addEventListener('click', function () {
      document.body.classList.toggle('sidebar-open');
    });
    var overlay = document.querySelector('.sidebar-overlay');
    if (overlay) overlay.addEventListener('click', close);
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') close(); });
    document.addEventListener('click', function (e) {
      if (e.target.closest && e.target.closest('.sidebar nav a')) close();
    });
  }

  function bindThemeToggle() {
    var btn = document.getElementById('theme-toggle');
    if (btn && typeof window.toggleTheme === 'function') {
      btn.addEventListener('click', window.toggleTheme);
    }
  }

  bindSidebarDrawer();
  bindThemeToggle();

})();
