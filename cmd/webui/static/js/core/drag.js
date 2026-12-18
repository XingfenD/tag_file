/* ═══════════════════════════════════════════
   TagFile — Target-Highlight Pointer Drag
   ═══════════════════════════════════════════ */

function createTargetDrag(root, opts) {
  opts = opts || {};
  if (!root || !opts.itemSelector) {
    return { destroy: function() {} };
  }

  var DEFAULT_THRESHOLD_PX = 5;
  var DEFAULT_TOUCH_DELAY_MS = 120;
  var DEFAULT_SCROLL_EDGE_PX = 32;
  var DEFAULT_SCROLL_SPEED_PX = 10;

  var itemSelector = opts.itemSelector;
  var handleSelector = opts.handleSelector || '';
  var filterSelector = opts.filterSelector || '';
  var zoneSelector = opts.zoneSelector || '';
  var previewSelector = opts.previewSelector || '';
  var threshold = typeof opts.threshold === 'number' ? opts.threshold : DEFAULT_THRESHOLD_PX;
  var touchDelay = typeof opts.touchDelay === 'number' ? opts.touchDelay : DEFAULT_TOUCH_DELAY_MS;
  var scrollEdge = typeof opts.scrollEdge === 'number' ? opts.scrollEdge : DEFAULT_SCROLL_EDGE_PX;
  var scrollSpeed = typeof opts.scrollSpeed === 'number' ? opts.scrollSpeed : DEFAULT_SCROLL_SPEED_PX;
  var scrollContainer = opts.scrollContainer || root;
  var canDropOnItem = opts.canDropOnItem || function(src, dst) {
    return dst !== src && (!src.contains || !src.contains(dst));
  };

  var pending = false;
  var active = false;
  var pointerId = null;
  var pointerType = '';
  var startX = 0;
  var startY = 0;
  var lastX = 0;
  var lastY = 0;
  var offsetX = 0;
  var offsetY = 0;
  var srcItem = null;
  var preview = null;
  var activeTarget = null;
  var touchTimer = null;
  var frameId = 0;
  var destroyed = false;

  function raf(fn) {
    if (typeof requestAnimationFrame === 'function') return requestAnimationFrame(fn);
    return 0;
  }

  function caf(id) {
    if (id && typeof cancelAnimationFrame === 'function') cancelAnimationFrame(id);
  }

  function targetClassOf(target) {
    return target.type === 'zone' ? 'drop-active' : 'drag-target';
  }

  function setTarget(next) {
    var prevEl = activeTarget ? activeTarget.el : null;
    var nextEl = next ? next.el : null;
    if (prevEl === nextEl) return;
    if (activeTarget && activeTarget.el && activeTarget.el.classList) {
      activeTarget.el.classList.remove(targetClassOf(activeTarget));
    }
    activeTarget = next || null;
    if (activeTarget && activeTarget.el && activeTarget.el.classList) {
      activeTarget.el.classList.add(targetClassOf(activeTarget));
    }
    if (opts.onHover) opts.onHover(activeTarget, srcItem);
  }

  function resolveTarget(x, y) {
    if (typeof document === 'undefined' || typeof document.elementFromPoint !== 'function') {
      return null;
    }
    var el = document.elementFromPoint(x, y);
    if (!el || !el.closest) return null;

    if (zoneSelector) {
      var zone = el.closest(zoneSelector);
      if (zone) return { type: 'zone', el: zone };
    }
    var item = el.closest(itemSelector);
    if (item && (!root.contains || root.contains(item)) && canDropOnItem(srcItem, item)) {
      return { type: 'item', el: item };
    }
    return null;
  }

  function buildPreview(item, rect) {
    var el;
    if (previewSelector && item.querySelector && item.cloneNode) {
      var row = item.querySelector(previewSelector);
      if (row) {
        el = item.cloneNode(false);
        el.appendChild(row.cloneNode(true));
      }
    }
    if (!el && item.cloneNode) el = item.cloneNode(true);
    if (!el) return null;

    if (el.removeAttribute) el.removeAttribute('id');
    if (el.classList) el.classList.add('drag-preview');
    if (el.style) {
      el.style.position = 'fixed';
      el.style.left = '0';
      el.style.top = '0';
      el.style.margin = '0';
      el.style.pointerEvents = 'none';
      el.style.zIndex = 'var(--z-toast)';
      el.style.willChange = 'transform';
      if (rect && rect.width > 0) el.style.width = rect.width + 'px';
    }
    return el;
  }

  function positionPreview(x, y) {
    if (!preview || !preview.style) return;
    preview.style.transform = 'translate3d(' + (x - offsetX) + 'px, ' + (y - offsetY) + 'px, 0)';
  }

  function autoScroll(x, y) {
    var box = scrollContainer;
    if (!box || typeof box.getBoundingClientRect !== 'function') return false;
    if (typeof box.scrollTop !== 'number' || typeof box.scrollHeight !== 'number' || typeof box.clientHeight !== 'number') {
      return false;
    }
    if (box.scrollHeight <= box.clientHeight) return false;
    var rect = box.getBoundingClientRect();
    if (x < rect.left || x > rect.right) return false;
    var delta = 0;
    if (y >= rect.top && y < rect.top + scrollEdge) {
      delta = -Math.ceil(scrollSpeed * (1 - (y - rect.top) / scrollEdge));
    } else if (y <= rect.bottom && y > rect.bottom - scrollEdge) {
      delta = Math.ceil(scrollSpeed * (1 - (rect.bottom - y) / scrollEdge));
    }
    if (!delta) return false;
    var prev = box.scrollTop;
    box.scrollTop = prev + delta;
    return box.scrollTop !== prev;
  }

  function step() {
    frameId = 0;
    if (!active) return;
    positionPreview(lastX, lastY);
    setTarget(resolveTarget(lastX, lastY));
    if (autoScroll(lastX, lastY)) {
      frameId = raf(step);
    }
  }

  function scheduleStep() {
    if (frameId) return;
    frameId = raf(step);
    if (!frameId) step();
  }

  function clearTouchTimer() {
    if (touchTimer) {
      clearTimeout(touchTimer);
      touchTimer = null;
    }
  }

  function suppressNextClick() {
    if (typeof document === 'undefined' || !document.addEventListener) return;
    var block = function(e) {
      if (e.preventDefault) e.preventDefault();
      if (e.stopPropagation) e.stopPropagation();
      document.removeEventListener('click', block, true);
    };
    document.addEventListener('click', block, true);
    setTimeout(function() {
      document.removeEventListener('click', block, true);
    }, 0);
  }

  function removeGlobalListeners() {
    if (typeof document !== 'undefined' && document.removeEventListener) {
      document.removeEventListener('pointermove', onPointerMove);
      document.removeEventListener('pointerup', onPointerUp);
      document.removeEventListener('pointercancel', onPointerCancel);
      document.removeEventListener('touchmove', onTouchMove);
      document.removeEventListener('keydown', onKeyDown);
    }
    if (typeof window !== 'undefined' && window.removeEventListener) {
      window.removeEventListener('blur', onWindowBlur);
    }
  }

  function activate() {
    if (active || !pending || !srcItem) return;
    clearTouchTimer();
    pending = false;
    active = true;

    var rect = typeof srcItem.getBoundingClientRect === 'function'
      ? srcItem.getBoundingClientRect()
      : { left: startX, top: startY, width: 0 };
    offsetX = startX - (rect.left || 0);
    offsetY = startY - (rect.top || 0);

    preview = buildPreview(srcItem, rect);
    if (preview && typeof document !== 'undefined' && document.body && document.body.appendChild) {
      document.body.appendChild(preview);
    }
    if (srcItem.classList) srcItem.classList.add('drag-source');
    if (typeof document !== 'undefined' && document.body && document.body.classList) {
      document.body.classList.add('drag-active');
    }
    if (typeof window !== 'undefined' && typeof window.getSelection === 'function') {
      var sel = window.getSelection();
      if (sel && typeof sel.removeAllRanges === 'function') sel.removeAllRanges();
    }
    if (typeof document !== 'undefined' && document.addEventListener) {
      document.addEventListener('keydown', onKeyDown);
    }

    if (opts.onStart) opts.onStart(srcItem);
    step();
  }

  function resetPending() {
    clearTouchTimer();
    pending = false;
    pointerId = null;
    pointerType = '';
    srcItem = null;
    removeGlobalListeners();
  }

  function finish(cancelled, finalEvent) {
    clearTouchTimer();
    if (frameId) {
      caf(frameId);
      frameId = 0;
    }
    if (!active) {
      resetPending();
      return;
    }

    if (!cancelled && finalEvent && typeof finalEvent.clientX === 'number' && typeof finalEvent.clientY === 'number') {
      lastX = finalEvent.clientX;
      lastY = finalEvent.clientY;
      setTarget(resolveTarget(lastX, lastY));
    }

    var droppedSrc = srcItem;
    var droppedTarget = cancelled ? null : activeTarget;

    if (activeTarget && activeTarget.el && activeTarget.el.classList) {
      activeTarget.el.classList.remove(targetClassOf(activeTarget));
    }
    if (srcItem && srcItem.classList) srcItem.classList.remove('drag-source');
    if (preview && preview.parentNode) preview.parentNode.removeChild(preview);
    if (typeof document !== 'undefined' && document.body && document.body.classList) {
      document.body.classList.remove('drag-active');
    }

    active = false;
    pending = false;
    pointerId = null;
    pointerType = '';
    srcItem = null;
    preview = null;
    activeTarget = null;
    removeGlobalListeners();
    if (!cancelled) suppressNextClick();

    if (opts.onEnd) opts.onEnd(droppedSrc, droppedTarget, { cancelled: !!cancelled, destroyed: destroyed });
  }

  function isFiltered(target, item) {
    if (!filterSelector || !target || !target.closest) return false;
    var match = target.closest(filterSelector);
    if (!match) return false;
    return !item.contains || item.contains(match);
  }

  function onTouchMove(e) {
    // 浏览器忽略 pointermove.preventDefault()，长按激活后需在 touchmove 上锁住原生滚动。
    if (active && e.cancelable !== false && e.preventDefault) e.preventDefault();
  }

  function onPointerDown(e) {
    if (destroyed || pending || active) return;
    if (typeof e.button === 'number' && e.button !== 0) return;
    if (!e.target || !e.target.closest) return;

    var item = e.target.closest(itemSelector);
    if (!item || (root.contains && !root.contains(item))) return;
    if (handleSelector && item.querySelector) {
      var handle = item.querySelector(handleSelector);
      if (!handle || (handle.contains && !handle.contains(e.target))) return;
    }
    if (isFiltered(e.target, item)) return;

    pending = true;
    pointerId = e.pointerId;
    pointerType = e.pointerType || 'mouse';
    startX = e.clientX;
    startY = e.clientY;
    lastX = e.clientX;
    lastY = e.clientY;
    srcItem = item;

    if (typeof document !== 'undefined' && document.addEventListener) {
      document.addEventListener('pointermove', onPointerMove);
      document.addEventListener('pointerup', onPointerUp);
      document.addEventListener('pointercancel', onPointerCancel);
      if (pointerType === 'touch') {
        document.addEventListener('touchmove', onTouchMove, { passive: false });
      }
    }
    if (typeof window !== 'undefined' && window.addEventListener) {
      window.addEventListener('blur', onWindowBlur);
    }

    if (pointerType === 'touch' && touchDelay > 0) {
      touchTimer = setTimeout(function() {
        touchTimer = null;
        if (pending && !destroyed) activate();
      }, touchDelay);
    }
  }

  function onPointerMove(e) {
    if (pointerId != null && e.pointerId != null && e.pointerId !== pointerId) return;
    if (pointerType === 'mouse' && typeof e.buttons === 'number' && e.buttons === 0) {
      if (active) finish(true);
      else if (pending) resetPending();
      return;
    }
    lastX = e.clientX;
    lastY = e.clientY;

    if (pending) {
      var dx = lastX - startX;
      var dy = lastY - startY;
      if (dx * dx + dy * dy < threshold * threshold) return;
      if (pointerType === 'touch' && touchDelay > 0) {
        // 触屏在长按生效前滑动让给原生滚动。
        resetPending();
        return;
      }
      activate();
      return;
    }

    if (!active) return;
    scheduleStep();
  }

  function onPointerUp(e) {
    if (pointerId != null && e.pointerId != null && e.pointerId !== pointerId) return;
    if (active) finish(false, e);
    else resetPending();
  }

  function onPointerCancel(e) {
    if (pointerId != null && e.pointerId != null && e.pointerId !== pointerId) return;
    finish(true);
  }

  function onKeyDown(e) {
    if (active && e.key === 'Escape') {
      if (e.preventDefault) e.preventDefault();
      finish(true);
    }
  }

  function onWindowBlur() {
    if (active) finish(true);
    else if (pending) resetPending();
  }

  root.addEventListener('pointerdown', onPointerDown);

  return {
    destroy: function() {
      if (destroyed) return;
      destroyed = true;
      if (active) finish(true);
      else if (pending) resetPending();
      root.removeEventListener('pointerdown', onPointerDown);
    }
  };
}
