/* ═══════════════════════════════════════════
   TagFile — Push Subscription (core)
   subscribeEvents(url, { onEvent, onFallback, interval, event? }) → unsubscribe()
   同 url（同事件名）的订阅者共享一条 EventSource 或一个轮询定时器；最后一个
   退订时才关闭连接。载荷不进回调语义：onEvent 只把原始 event 透给宿主
   （宿主自己决定重读什么），事件之外的刷新节流由调用方负责。
   加载契约：由 base.html 统一加载；页面在 init 订阅、destroy 调
   unsubscribe()，重复调用幂等。 */
/* ═══════════════════════════════════════════ */

var EVENT_HUBS = {};

/* 降级轮询的频率取所有活跃订阅者的最小 interval：新订阅更急时必须加速，
   退订后必须回到剩余订阅者里最慢的那档，不能停留在已离开的订阅者上。 */
function fallbackDelay(hub) {
  var min = Infinity;
  hub.listeners.forEach(function(l) {
    var n = Number(l.opts.interval);
    if (n > 0 && n < min) min = n;
  });
  return isFinite(min) ? min : 15000;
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

function subscribeEvents(url, opts) {
  var eventName = opts.event || 'change';
  var key = url + '|' + eventName;
  var hub = EVENT_HUBS[key];
  if (!hub) {
    hub = { listeners: [] };
    EVENT_HUBS[key] = hub;
    if (window.EventSource) {
      hub.es = new window.EventSource(url);
      hub.es.addEventListener(eventName, function(e) {
        hub.listeners.slice().forEach(function(l) { l.opts.onEvent(e); });
      });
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
    delete EVENT_HUBS[key];
  };
}
