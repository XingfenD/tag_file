/* ═══════════════════════════════════════════
   TagFile — Scrollspy
   收敛区块的 IntersectionObserver 观察与目录跳转滚动。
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

/* 点击目录项滚动到区块：首块在标题栏展开时贴着内容顶端，按 scroll-margin
   对齐会多滚几十像素，直接回顶；其余交给区块的 scroll-margin-top。 */
function scrollToSection(el, isFirst) {
  if (!el) return;
  if (isFirst) {
    var main = document.querySelector('.main');
    if (main) {
      main.scrollTo({ top: 0, behavior: 'smooth' });
      return;
    }
  }
  el.scrollIntoView({ behavior: 'smooth', block: 'start' });
}
