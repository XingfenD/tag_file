/* TagFile — 全屏媒体查看器：MediaViewer.open({ type, src, alt })，PhotoSwipe 5
   动态加载，视频按 dynamic-content 挂入；整页复用一个实例，仅详情工作台调用。 */

var MediaViewer = (function() {
  var DEFAULT_MEDIA_WIDTH = 1280;
  var DEFAULT_MEDIA_HEIGHT = 720;
  var psLightbox = null;
  var lightboxPromise = null;
  var videos = [];

  function cleanupVideos() {
    videos.forEach(function(video) {
      video.pause();
      video.removeAttribute('src');
      if (typeof video.load === 'function') video.load();
    });
    videos = [];
  }

  function ensureLightbox() {
    if (psLightbox) return Promise.resolve(psLightbox);
    if (!lightboxPromise) {
      lightboxPromise = import('/static/vendor/photoswipe-lightbox.esm.min.js').then(function(mod) {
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
          videos.push(video);
          content.element = video;
        });
        lb.on('close', cleanupVideos);
        lb.on('destroy', cleanupVideos);
        psLightbox = lb;
        return lb;
      }).catch(function(e) {
        lightboxPromise = null;
        throw e;
      });
    }
    return lightboxPromise;
  }

  /* PhotoSwipe 需要媒体像素尺寸来定缩放边界：先量再开，量不到给保守兜底。 */
  function measureMedia(kind, src, cb) {
    var el = document.createElement(kind === 'img' ? 'img' : 'video');
    function done(w, h) { cb(w || DEFAULT_MEDIA_WIDTH, h || DEFAULT_MEDIA_HEIGHT); }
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
