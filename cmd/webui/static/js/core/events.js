/* TagFile — push 订阅：同 url/事件名共享一条 EventSource 或轮询定时器，
   最后一个退订时关闭；onEvent 只透传原始事件，加载契约由 base.html 统一加载。 */
/* ═══════════════════════════════════════════ */

var subscribeEvents = (function() {
  var hubs = {};
  var DEFAULT_FALLBACK_INTERVAL_MS = 15000;

  /* 降级轮询的频率取所有活跃订阅者的最小 interval：新订阅更急时必须加速，
     退订后回到剩余订阅者的最小间隔，不能停留在已离开的订阅者上。 */
  function fallbackDelay(hub) {
    var min = Infinity;
    hub.listeners.forEach(function(l) {
      var n = Number(l.opts.interval);
      if (n > 0 && n < min) min = n;
    });
    return isFinite(min) ? min : DEFAULT_FALLBACK_INTERVAL_MS;
  }

  function reconcileFallbackTimer(hub) {
    if (hub.es || hub.listeners.length === 0) return;
    var delay = fallbackDelay(hub);
    if (hub.timer && hub.timerDelay === delay) return;
    if (hub.timer) clearInterval(hub.timer);
    hub.timerDelay = delay;
    hub.timer = setInterval(function() {
      hub.listeners.slice().forEach(function(l) { l.opts.onFallback(); });
    }, delay);
  }

  return function subscribeEvents(url, opts) {
    var eventName = opts.event || 'change';
    var key = url + '|' + eventName;
    var hub = hubs[key];
    if (!hub) {
      hub = { listeners: [] };
      hubs[key] = hub;
      if (window.EventSource) {
        var es = new window.EventSource(url);
        hub.es = es;
        es.addEventListener(eventName, function(e) {
          hub.listeners.slice().forEach(function(l) { l.opts.onEvent(e); });
        });
        es.onerror = function() {
          if (hub.es !== es) return;
          es.close();
          hub.es = null;
          reconcileFallbackTimer(hub);
        };
      }
    }

    var listener = { opts: opts };
    hub.listeners.push(listener);
    reconcileFallbackTimer(hub);
    var active = true;
    return function() {
      if (!active) return;
      active = false;
      var i = hub.listeners.indexOf(listener);
      if (i !== -1) hub.listeners.splice(i, 1);
      if (hub.listeners.length > 0) { reconcileFallbackTimer(hub); return; }
      if (hub.es) { hub.es.close(); hub.es = null; }
      if (hub.timer) { clearInterval(hub.timer); hub.timer = null; }
      delete hubs[key];
    };
  };
})();
