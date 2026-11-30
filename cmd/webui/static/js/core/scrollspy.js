/* ═══════════════════════════════════════════
   TagFile — Scrollspy
   把一组区块的 IntersectionObserver 收敛到一处：观察、回报当前 id、
   返回 disconnect。目录高亮与配置页目录共用这一份实现。
   ═══════════════════════════════════════════ */

function observeSections(targets, rootMargin, onActive) {
  if (typeof IntersectionObserver === 'undefined' || !targets || !targets.length) return function () {};

  var observer = new IntersectionObserver(function (entries) {
    entries.forEach(function (en) {
      if (en.isIntersecting && en.target && en.target.id) onActive(en.target.id);
    });
  }, { rootMargin: rootMargin });

  Array.prototype.forEach.call(targets, function (el) {
    if (el) observer.observe(el);
  });

  return function () { observer.disconnect(); };
}
