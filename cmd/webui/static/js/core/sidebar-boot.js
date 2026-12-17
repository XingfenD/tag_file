/* head 中同步执行：首屏绘制前恢复折叠状态，避免侧栏闪动。 */
(function () {
  try {
    if (localStorage.getItem('tagfile_sidebar_collapsed') === '1') {
      document.documentElement.classList.add('nav-collapsed');
    }
  } catch (e) {}
})();
