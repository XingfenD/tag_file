/* ═══════════════════════════════════════════
   TagFile — Full-screen Media Viewer (core)
   MediaViewer.open({ type: 'image'|'video', src, alt })
   PhotoSwipe 5（vendor ESM 动态 import，首次打开才拉库）：库在 .pswp 上吃掉
   wheel 事件，触控板双指捏合（ctrl+wheel）直接缩放当前图片，浏览器不会拿去
   缩放整页。本地视频不是 PhotoSwipe 的内建类型，按官方 dynamic-content 模式
   在 contentLoad 里挂 <video>。实例整页复用一个，每次打开换 dataSource。
   加载契约：由 base.html 统一加载；调用方目前只有详情工作台的 openViewer。
   ═══════════════════════════════════════════ */

var MediaViewer = (function() {
  var psLightbox = null;

  function ensureLightbox() {
    if (psLightbox) return Promise.resolve(psLightbox);
    return import('/static/vendor/photoswipe-lightbox.esm.min.js').then(function(mod) {
      var lb = new mod.default({
        dataSource: [],
        pswpModule: function() { return import('/static/vendor/photoswipe.esm.min.js'); },
        bgOpacity: 0.92,
        showHideAnimationType: 'zoom'
      });
      lb.on('contentLoad', function(e) {
        /* 5.4.4 的载荷是 {content, isLazy}：条目数据在 content.data 上，没有
           e.item / e.success。preventDefault 后由这里提供 content.element，默认
           的 <div> 就不会再创建。 */
        var content = e.content;
        var item = content && content.data;
        if (!item || item.type !== 'video') return;
        e.preventDefault();
        var video = document.createElement('video');
        video.className = 'pswp__video';
        video.controls = true;
        video.autoplay = true;
        video.playsInline = true;
        video.src = item.src;
        content.element = video;
      });
      psLightbox = lb;
      return lb;
    });
  }

  /* PhotoSwipe 需要媒体像素尺寸来定缩放边界：先量再开，量不到给保守兜底。 */
  function measureMedia(kind, src, cb) {
    var el = document.createElement(kind === 'img' ? 'img' : 'video');
    function done(w, h) { cb(w || 1280, h || 720); }
    el.onerror = function() { done(0, 0); };
    if (kind === 'img') {
      el.onload = function() { done(el.naturalWidth, el.naturalHeight); };
      el.src = src;
    } else {
      el.preload = 'metadata';
      el.onloadedmetadata = function() { done(el.videoWidth, el.videoHeight); };
      el.src = src;
    }
  }

  return {
    open: function(item) {
      var isImg = item.type === 'image';
      measureMedia(isImg ? 'img' : 'video', item.src, function(w, h) {
        var entry = isImg
          ? { src: item.src, width: w, height: h, type: 'image', alt: item.alt }
          : { src: item.src, width: w, height: h, type: 'video' };
        ensureLightbox().then(function(lb) {
          lb.loadAndOpen(0, [entry]);
        }).catch(function(e) {
          console.warn('[lightbox] 查看器加载失败:', e);
          showToast('查看器加载失败，请稍后重试', 'error');
        });
      });
    }
  };
})();
