/* ═══════════════════════════════════════════
   TagFile — Push Subscription (core)
   subscribeEvents(url, { onEvent, onFallback, interval, event? }) → unsubscribe()
   有 EventSource 的环境挂长连接监听 event（默认 change）；没有才退回
   interval 轮询兜底。载荷不进回调语义：onEvent 只把原始 event 透给宿主
   （宿主自己决定重读什么），事件之外的刷新节流由调用方负责。
   加载契约：由 base.html 统一加载；页面在 init 订阅、destroy 调
   unsubscribe()，重复调用幂等。
   ═══════════════════════════════════════════ */

function subscribeEvents(url, opts) {
  var es = null;
  var timer = null;
  if (window.EventSource) {
    es = new window.EventSource(url);
    es.addEventListener(opts.event || 'change', function(e) { opts.onEvent(e); });
  } else {
    timer = setInterval(function() { opts.onFallback(); }, opts.interval);
  }
  return function() {
    if (es) { es.close(); es = null; }
    if (timer) { clearInterval(timer); timer = null; }
  };
}
