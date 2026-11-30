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
    } else {
      /* 共享定时器用首个订阅者的 interval；同一页面内各宿主取同一档。 */
      hub.timer = setInterval(function() {
        hub.listeners.slice().forEach(function(l) { l.opts.onFallback(); });
      }, opts.interval);
    }
  }

  var listener = { opts: opts };
  hub.listeners.push(listener);
  var active = true;
  return function() {
    if (!active) return;
    active = false;
    var i = hub.listeners.indexOf(listener);
    if (i !== -1) hub.listeners.splice(i, 1);
    if (hub.listeners.length > 0) return;
    if (hub.es) { hub.es.close(); hub.es = null; }
    if (hub.timer) { clearInterval(hub.timer); hub.timer = null; }
    delete EVENT_HUBS[key];
  };
}
