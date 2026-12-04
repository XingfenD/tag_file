/* ═══════════════════════════════════════════
   TagFile — directoryTree 共享组件 (Alpine.js)
   完整折叠目录树的机制单源：全树加载（GET /api/files）、逐级排序、
   <details>/<summary> 渲染、折叠记忆（tagfile_tree_open:*，两页互通）、
   未索引子项懒加载（GET /api/files/expand?dir=）、文件行构造。
   差异全部走 config 闭包注入（列表页 = 原生导航 + 勾选列；工作台 =
   就地换文件 + 当前路径高亮 + 加载完成回调），页面不复制任何树逻辑。

   响应式边界：树节点保存在闭包裸数组中，x-html 仅依赖 renderToken 与 cfg.sort()，
   refreshFileRow 就地更新单行 outerHTML，不重绘整棵树也不丢失懒加载行。 */

document.addEventListener('alpine:init', function() {

  /* 状态 → 颜色单一映射：文件圆点、目录环心、悬停气泡共用。 */
  var STATUS_COLOR = {
    done: 'var(--success)',
    pending: 'var(--warning)',
    running: 'var(--accent)',
    failed: 'var(--danger)',
    unindexed: 'var(--ink-muted)'
  };

  Alpine.data('directoryTree', function(cfg) {
    cfg = cfg || {};
    var nodes = [];        // 裸数组 = 唯一数据源（不进响应式图）
    var lazyHtml = {};     // dirPath -> 未索引行的追加 HTML（重建后回放）

    return {
      renderToken: 0,      // 整树重渲染的唯一显式扳机（load/refresh 后 bump）
      loading: true,
      error: '',
      isEmpty: true,
      expandedDirs: new Set(),

      init: function() {
        this.load();
      },

      load: async function() {
        this.loading = true;
        try {
          var data = await API.get('/api/files');
          /* 成败只看 ok：空工作区可能回 null 树，msg 是成功提示不是错误文案，
             空态由 isEmpty 呈现。 */
          if (data.ok) {
            nodes = data.tree || [];
            this.error = '';
          } else {
            nodes = [];
            this.error = data.msg || '加载失败';
          }
        } catch (e) {
          nodes = [];
          this.error = '加载失败';
        }
        this.expandedDirs = new Set();
        lazyHtml = {};
        this.isEmpty = !nodes.length;
        this.loading = false;
        this._pendingLoaded = true;
        this.renderToken++;
      },

      /* 排序状态归页面（各自的存储键与控件），组件每次渲染现读闭包：
         闭包在元素作用域编译，读到的是合并代理上的响应式属性。 */
      sortedNodes: function(list) {
        if (!list) return list;
        var st = cfg.sort ? cfg.sort() : { field: 'name', order: 'asc' };
        var desc = st.order === 'desc';
        var self = this;
        list = list.slice().sort(function(a, b) {
          if (a.is_dir !== b.is_dir) return desc ? (a.is_dir ? -1 : 1) : (a.is_dir ? 1 : -1);
          var va, vb;
          switch (st.field) {
            case 'size': va = a.file_size || 0; vb = b.file_size || 0; break;
            case 'tagcnt': va = a.tag_cnt || 0; vb = b.tag_cnt || 0; break;
            case 'type': va = a.name.split('.').pop() || ''; vb = b.name.split('.').pop() || ''; break;
            default: va = a.name; vb = b.name;
          }
          var cmp;
          if (typeof va === 'string') cmp = desc ? vb.localeCompare(va) : va.localeCompare(vb);
          else cmp = desc ? vb - va : va - vb;
          if (cmp === 0) cmp = desc ? b.name.localeCompare(a.name) : a.name.localeCompare(b.name);
          return cmp;
        });
        return list.map(function(n) {
          var copy = Object.assign({}, n);
          if (n.children) copy.children = self.sortedNodes(n.children);
          return copy;
        });
      },

      /* Recursive render — Alpine has no recursive templates。
         x-html 求值即渲染：读 renderToken 与 cfg.sort() 建立依赖，其余
         （节点数据）刻意不走代理；每次求值后在 nextTick 重挂监听、回放
         懒追加行、同步勾选。afterRender 只动 DOM 不回写状态，无循环。
         depth 写进 details 的 --td：目录行吸顶时按深度错开，黏出层级栈。 */
      currentFilter: function() {
        return cfg.filter ? cfg.filter() : 'all';
      },

      treeHtml: function() {
        var self = this;
        this.renderToken;
        var filter = this.currentFilter();
        function nodeRender(n, depth) {
          if (!n.is_dir) {
            var ai = { pending: 0, running: 0, failed: 0 };
            if (n.indexed) {
              if (n.ai_status === 'pending') ai.pending = 1;
              else if (n.ai_status === 'running') ai.running = 1;
              else if (n.ai_status === 'failed') ai.failed = 1;
            }
            return { html: treeNodeMatches(n, filter) ? self.fileRowHtml(n) : '', ai: ai };
          }
          var totalAi = { pending: 0, running: 0, failed: 0 };
          var childHtml = [];
          (n.children || []).forEach(function(c) {
            var res = nodeRender(c, depth + 1);
            totalAi.pending += res.ai.pending;
            totalAi.running += res.ai.running;
            totalAi.failed += res.ai.failed;
            if (res.html) childHtml.push(res.html);
          });
          if (filter !== 'all' && childHtml.length === 0) return { html: '', ai: totalAi };
          var children = childHtml.length ? '<div class="tree-children">' + childHtml.join('') + '</div>' : '';
          var html = '<details class="tree-dir" data-tree-path="' + escHtml(n.path || '') + '" style="--td:' + depth + '">' +
            '<summary class="tree-summary"><span class="tree-caret">' + iconHtml('chevron-right') + '</span>' +
            '<span class="tree-dir-name">' + escHtml(n.name) + '/</span>' +
            self.dirStatusHtml(n, totalAi) + '</summary>' +
            children + '</details>';
          return { html: html, ai: totalAi };
        }
        /* 落位 DOM（afterRender）后再报 onLoaded，保证首文件 reveal 看到的是就绪 DOM。 */
        this.$nextTick(function() {
          self.afterRender();
          if (self._pendingLoaded) {
            self._pendingLoaded = false;
            if (cfg.onLoaded) cfg.onLoaded();
          }
        });
        var sorted = this.sortedNodes(nodes);
        if (!sorted || sorted.length === 0) return '';
        return sorted.map(function(n) { return nodeRender(n, 0).html; }).join('');
      },

      /* 文件行的唯一构造器：整棵树（treeHtml）和懒加载追加的行（expandDir）共用
         同一个，两边的格子数与顺序才可能一致。n 只要求 name/path/indexed，其余字段
         （tag_cnt/tag_done/ai_status/file_size）缺省即不渲染对应格子。
         data-file-path 是行身份契约：reveal 高亮、refreshFileRow 就地换行、
         onFileClick 取路径都按它定位（值经 escHtml，含引号/emoji 的路径也安全）。 */
      fileRowHtml: function(n) {
        var cls = 'tree-file' + (n.indexed ? '' : ' tree-unindexed');
        var nameHtml = n.indexed
          ? '<a href="' + fileDetailHref(n.path) + '">' + escHtml(n.name) + '</a>'
          : '<span>' + escHtml(n.name) + '</span>';
        var icon = n.indexed ? fileThumbHtml(n.id, n.name, 'file-thumb-sm file-thumb-preview') : '';
        /* 勾选列只给已索引的 AI 媒体文件渲染复选框，其余文件不可入队。 */
        var pick = cfg.picks ? '<span class="tree-pick">' +
          ((n.indexed && this.isAiMedia(n.name))
            ? '<input type="checkbox" data-ai-pick="1" data-path="' + escHtml(n.path || '') + '" title="选中后可批量识别">'
            : '') + '</span>' : '';
        var ind = this.fileStatusHtml(n);
        return '<div class="' + cls + '" data-file-path="' + escHtml(n.path || '') + '">' +
          pick +
          '<span class="tree-icon">' + icon + '</span>' +
          '<span class="tree-name">' + nameHtml + '</span>' +
          '<span class="tree-size">' + formatSize(n.file_size || 0) + '</span>' +
          ind +
          '</div>';
      },

      /* ── 文件状态指示器（拼色圆点内嵌标签数）──
         未索引：灰空心环；已完成：绿；待审：黄；识别中：青脉冲；识别失败：红。
         两项状态共存时 135° 双拼色；tag_cnt > 0 时放大圆点并将等宽数字嵌入其中。 */
      fileStatusHtml: function(n) {
        var states = [];
        if (!n.indexed) {
          states.push({ kind: 'unindexed', color: STATUS_COLOR.unindexed, label: '未索引', hollow: true });
        } else {
          if (n.tag_done) states.push({ kind: 'done', color: STATUS_COLOR.done, label: '已完成打标' });
          if (n.ai_status === 'pending') states.push({ kind: 'pending', color: STATUS_COLOR.pending, label: '有待审 AI 建议' });
          else if (n.ai_status === 'running') states.push({ kind: 'running', color: STATUS_COLOR.running, label: 'AI 识别中', pulse: true });
          else if (n.ai_status === 'failed') states.push({ kind: 'failed', color: STATUS_COLOR.failed, label: 'AI 识别失败' });
        }
        var tagCnt = n.indexed ? (Number(n.tag_cnt) || 0) : 0;
        if (states.length === 0 && tagCnt === 0) return '';

        var dCls = 'tree-dot';
        var dStyle = '';
        if (states.length === 0) {
          dCls += ' tree-dot-plain';
        } else if (states.length === 1) {
          var s = states[0];
          if (s.hollow) dCls += ' tree-dot-hollow';
          else dStyle = ' style="--dot-c1:' + s.color + '"';
          if (s.pulse) dCls += ' tree-dot-pulse';
        } else {
          dCls += ' tree-dot-split';
          if (states[0].pulse || states[1].pulse) dCls += ' tree-dot-pulse';
          dStyle = ' style="--dot-c1:' + states[0].color + ';--dot-c2:' + states[1].color + '"';
        }

        var inner = tagCnt > 0 ? '<span class="tree-tag-num">' + tagCnt + '</span>' : '';
        var dotHtml = '<span class="' + dCls + '"' + dStyle + '>' + inner + '</span>';

        var tipParts = states.map(function(it) { return it.kind + ':' + it.label; });
        var labels = states.map(function(it) { return it.label; });
        if (tagCnt > 0) {
          tipParts.push('tags:已贴 ' + tagCnt + ' 个标签');
          labels.push('已贴 ' + tagCnt + ' 个标签');
        }
        var labelText = labels.join(' · ');
        return '<span class="tree-ind" tabindex="0" role="img" aria-label="' + escHtml(labelText) +
          '" data-tree-tip="' + escHtml(tipParts.join('|')) + '">' + dotHtml + '</span>';
      },

      /* ── 目录聚合状态（15px 环形进度点 + 轻等宽比例）──
         环弧度反映子树已完成比例；环心 5px 色点聚合子树 AI 活跃态（失败 > 识别中 > 待审）；
         累计标签数与明细收进悬停玻璃气泡，行内只保留进度环与 done/total。 */
      dirStatusHtml: function(n, precomputedAi) {
        var hasFiles = typeof n.file_count === 'number';
        var total = hasFiles ? Math.max(0, Number(n.file_count) || 0) : 0;
        var done = Math.max(0, Number(n.done_count) || 0);
        var tagCnt = Math.max(0, Number(n.tag_cnt) || 0);
        var ai = precomputedAi;
        if (!ai) {
          ai = { pending: 0, running: 0, failed: 0 };
          (function walk(list) {
            (list || []).forEach(function(c) {
              if (c.is_dir) { walk(c.children); return; }
              if (!c.indexed) return;
              if (c.ai_status === 'pending') ai.pending++;
              else if (c.ai_status === 'running') ai.running++;
              else if (c.ai_status === 'failed') ai.failed++;
            });
          })(n.children);
        }
        var pct = total > 0 ? Math.min(100, Math.round(done * 100 / total)) : 0;
        var allDone = total > 0 && done >= total;
        var coreStates = [];
        if (ai.failed > 0) coreStates.push({ color: STATUS_COLOR.failed });
        if (ai.running > 0) coreStates.push({ color: STATUS_COLOR.running, pulse: true });
        if (ai.pending > 0) coreStates.push({ color: STATUS_COLOR.pending });

        var coreHtml = '';
        if (coreStates.length === 1) {
          coreHtml = '<span class="tree-dir-core' + (coreStates[0].pulse ? ' tree-dot-pulse' : '') +
            '" style="--core-c1:' + coreStates[0].color + '"></span>';
        } else if (coreStates.length === 2) {
          var p2 = coreStates[0].pulse || coreStates[1].pulse;
          coreHtml = '<span class="tree-dir-core tree-dir-core-split' + (p2 ? ' tree-dot-pulse' : '') +
            '" style="--core-c1:' + coreStates[0].color + ';--core-c2:' + coreStates[1].color + '"></span>';
        } else if (coreStates.length >= 3) {
          var p3 = coreStates[0].pulse || coreStates[1].pulse || coreStates[2].pulse;
          coreHtml = '<span class="tree-dir-core tree-dir-core-tri' + (p3 ? ' tree-dot-pulse' : '') +
            '" style="--core-c1:' + coreStates[0].color + ';--core-c2:' + coreStates[1].color +
            ';--core-c3:' + coreStates[2].color + '"></span>';
        }

        var ringHtml = '<span class="tree-dir-ring' + (allDone ? ' is-done' : '') +
          '" style="--pct:' + pct + '%">' + coreHtml + '</span>';
        var ratioHtml = hasFiles
          ? '<span class="tree-dir-ratio' + (allDone ? ' is-done' : '') + '">' + done + '/' + total + '</span>'
          : '';

        var tipParts = [];
        var labels = [];
        if (hasFiles) {
          var doneText = '已完成 ' + done + ' / ' + total + ' 个文件';
          tipParts.push('done:' + doneText);
          labels.push(doneText);
        }
        if (ai.pending > 0) {
          tipParts.push('pending:' + ai.pending + ' 个文件有待审 AI 建议');
          labels.push(ai.pending + ' 个待审');
        }
        if (ai.running > 0) {
          tipParts.push('running:' + ai.running + ' 个文件正在 AI 识别');
          labels.push(ai.running + ' 个识别中');
        }
        if (ai.failed > 0) {
          tipParts.push('failed:' + ai.failed + ' 个文件识别失败');
          labels.push(ai.failed + ' 个失败');
        }
        if (tagCnt > 0) {
          tipParts.push('tags:累计 ' + tagCnt + ' 个标签');
          labels.push('累计 ' + tagCnt + ' 个标签');
        }
        return ratioHtml + '<span class="tree-ind tree-dir-ind" role="img" aria-label="' + escHtml(labels.join(' · ')) +
          '" data-tree-tip="' + escHtml(tipParts.join('|')) + '">' + ringHtml + '</span>';
      },

      isAiMedia: function(name) {
        if (!name) return false;
        var dot = name.lastIndexOf('.');
        if (dot < 0) return false;
        var ext = name.slice(dot + 1).toLowerCase();
        return AI_IMAGE_EXTS.indexOf(ext) >= 0 || AI_VIDEO_EXTS.indexOf(ext) >= 0;
      },

      afterRender: function() {
        var container = this.$el.querySelector('.tree-root');
        if (!container) return;
        if (cfg.picks) {
          this.bindPickEvents(container);
          this.syncPicks(container);
        }
        this.bindNavEvents(container);
        this.bindTipEvents(container);
        var self = this;
        container.querySelectorAll('.tree-dir[data-tree-path]').forEach(function(el) {
          var dirPath = el.getAttribute('data-tree-path');
          var key = 'tagfile_tree_open:' + dirPath;
          if (sessionStorage.getItem(key) === '1') el.open = true;
          if (el.open && lazyHtml[dirPath] && !hasLazy(el)) self.insertLazy(el, lazyHtml[dirPath]);
          if (el.dataset.toggleWired === '1') return;
          el.dataset.toggleWired = '1';
          el.addEventListener('toggle', function() {
            sessionStorage.setItem(key, el.open ? '1' : '0');
            self.syncBand(container);
            if (el.open && !self.expandedDirs.has(dirPath) && !lazyHtml[dirPath]) {
              self.expandDir(el, dirPath);
            }
          });
        });
        if (cfg.getCurrent) this.markCurrent(cfg.getCurrent(), container);
      },

      /* x-html 只换 innerHTML，容器本身不重渲染：事件委托绑一次。 */
      bindPickEvents: function(container) {
        if (container.dataset.aiPickBound === '1') return;
        container.dataset.aiPickBound = '1';
        container.addEventListener('click', function(e) {
          if (e.target.closest('input[data-ai-pick]')) e.stopPropagation();
        });
        container.addEventListener('change', function(e) {
          var el = e.target.closest('input[data-ai-pick]');
          if (!el) return;
          if (cfg.onTogglePick) cfg.onTogglePick(el.getAttribute('data-path'), el.checked);
        });
      },

      /* 勾选状态由页面单向同步到 DOM：复选框自身就是视图状态，不为它重渲染整棵树。 */
      syncPicks: function(container) {
        var picked = cfg.getPicks ? cfg.getPicks() : [];
        container.querySelectorAll('input[data-ai-pick]').forEach(function(el) {
          el.checked = picked.indexOf(el.getAttribute('data-path')) !== -1;
        });
      },

      /* 文件点击：cfg.onFileClick 存在则拦下 <a> 就地换文件（href 保留，
         中键/新标签页仍走原生导航）；不传则维持整页跳转。 */
      bindNavEvents: function(container) {
        if (!cfg.onFileClick) return;
        if (container.dataset.navBound === '1') return;
        container.dataset.navBound = '1';
        container.addEventListener('click', function(e) {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
          var a = e.target.closest('.tree-file a');
          if (!a) return;
          e.preventDefault();
          var row = a.closest('.tree-file');
          cfg.onFileClick({ path: row ? row.getAttribute('data-file-path') : '', name: a.textContent });
        });
      },

      /* 单实例 fixed 玻璃气泡：挂在 body 上，不被侧栏/文件树 overflow 裁切。 */
      bindTipEvents: function(container) {
        if (container.dataset.tipBound === '1') return;
        container.dataset.tipBound = '1';
        var activeTarget = null;
        container.addEventListener('mouseover', function(e) {
          var ind = e.target.closest('.tree-ind[data-tree-tip]');
          if (!ind || ind === activeTarget) return;
          activeTarget = ind;
          showTreeTip(ind);
        });
        container.addEventListener('mouseout', function(e) {
          if (!activeTarget) return;
          var next = e.relatedTarget && e.relatedTarget.closest ? e.relatedTarget.closest('.tree-ind[data-tree-tip]') : null;
          if (next === activeTarget) return;
          activeTarget = null;
          hideTreeTip();
        });
        container.addEventListener('focusin', function(e) {
          var ind = e.target.closest('.tree-ind[data-tree-tip]');
          if (!ind) return;
          activeTarget = ind;
          showTreeTip(ind);
        });
        container.addEventListener('focusout', function() {
          activeTarget = null;
          hideTreeTip();
        });
        var scrollHost = container.closest('.dir-section, #file-tree');
        if (scrollHost && scrollHost.dataset.tipScrollBound !== '1') {
          scrollHost.dataset.tipScrollBound = '1';
          scrollHost.addEventListener('scroll', function() {
            if (activeTarget) { activeTarget = null; hideTreeTip(); }
          }, { passive: true });
        }
      },

      /* ── 工作台侧：定位当前文件 ──
         展开祖先目录逐个置 open=true——toggle 监听顺势写记忆并按需懒加载
         未索引子项；已展开的没有事件，天然幂等。定位一律遍历比对属性，
         不用 CSS 选择器拼路径（文件名里的引号/反斜杠会咬人）。 */
      reveal: function(path) {
        if (!path) return;
        var container = this.$el.querySelector('.tree-root');
        if (!container) return;
        var segs = path.split('/');
        var acc = '';
        for (var i = 0; i < segs.length - 1; i++) {
          acc = i === 0 ? segs[i] : acc + '/' + segs[i];
          var dirs = container.querySelectorAll('.tree-dir');
          for (var d = 0; d < dirs.length; d++) {
            if (dirs[d].getAttribute('data-tree-path') === acc) dirs[d].open = true;
          }
        }
        this.markCurrent(path, container);
      },

      markCurrent: function(path, container) {
        container.querySelectorAll('.tree-file.tree-current').forEach(function(el) {
          el.classList.remove('tree-current');
        });
        if (!path) { this.positionBand(null); return; }
        var rows = container.querySelectorAll('.tree-file');
        for (var i = 0; i < rows.length; i++) {
          if (rows[i].getAttribute('data-file-path') === path) {
            rows[i].classList.add('tree-current');
            rows[i].scrollIntoView({ block: 'nearest' });
            this.positionBand(rows[i]);
            this.settleBand();
            return;
          }
        }
        this.positionBand(null);
        this.settleBand();
      },

      /* 布局变了就重新落位色带：折叠/展开目录、懒加载追加行都会移动当前行的
         位置。按 getCurrent 的路径找行，不按 .tree-current 类——整树重渲染后
         类随旧 DOM 一起换掉，色带不该因此消失。 */
      syncBand: function(container) {
        var path = cfg.getCurrent ? cfg.getCurrent() : '';
        if (path) {
          var rows = container.querySelectorAll('.tree-file');
          for (var i = 0; i < rows.length; i++) {
            if (rows[i].getAttribute('data-file-path') === path) {
              this.positionBand(rows[i]);
              return;
            }
          }
        }
        this.positionBand(null);
      },

      /* 当前行色带：住在 #wb-dir-tree 里的单个绝对定位元素，切换文件时平移到
         新行（transform 过渡），首次落位不带滑动。行在收起的目录里或找不到行时
         隐去。x-html 只换 .tree-root 的 innerHTML，色带是它的兄弟，重渲染不会丢。
         纵向位置双轨测量：行或祖先动画在途时走 offsetTop 布局链（rect 会被
         transform 带偏），静止时直接量视觉矩形（布局值偶发滞后可纠回）。 */
      positionBand: function(row) {
        var host = this.$el;
        var band = host.querySelector('.tree-current-band');
        if (!band) {
          band = document.createElement('div');
          band.className = 'tree-current-band no-move';
          host.appendChild(band);
        }
        /* 收起的 details 走 content-visibility: hidden——行仍保留最后一次的
           布局尺寸，量高判不出不可见，按祖先的折叠状态判定。 */
        if (!row || row.offsetHeight === 0 || row.closest('details:not([open])')) {
          /* 隐藏时归零高度与偏移，避免残留的 translateY 撑大 .dir-section 的可滚高度。 */
          band.classList.add('hidden', 'no-move');
          band.style.height = '0px';
          band.style.transform = 'translateY(0)';
          return;
        }
        var y, a;
        if (row.getAnimations && row.getAnimations({ subtree: true }).length) {
          /* 入场动画在途：rect 含动画 transform 的视觉位移，走布局链。 */
          y = 0;
          for (a = row; a && a !== host; a = a.offsetParent) y += a.offsetTop;
        } else {
          /* 无动画：视觉矩形即真值，直接量，布局链偶发滞后也纠得回。 */
          y = row.getBoundingClientRect().top - host.getBoundingClientRect().top;
        }
        band.style.height = row.offsetHeight + 'px';
        band.style.transform = 'translateY(' + y + 'px)';
        band.classList.remove('hidden');
        if (band.classList.contains('no-move')) {
          band.getBoundingClientRect();
          band.classList.remove('no-move');
        }
      },

      /* 渲染后落点待稳：details 惰性渲染、行入场动画、懒追加回放都发生在
         落位之后的拍，同一拍量到的 offsetTop 可能是旧布局值。整树渲染与
         reveal 之后延时复查一次落位；稳态不产出任何重写。 */
      settleBand: function() {
        var self = this, host = this.$el;
        if (this._settleTimer) clearTimeout(this._settleTimer);
        this._settleTimer = setTimeout(function() {
          var container = host.querySelector('.tree-root');
          if (container) self.syncBand(container);
        }, 600);
      },

      destroy: function() {
        if (this._settleTimer) clearTimeout(this._settleTimer);
      },

      /* 乐观更新单行：裸数组里的节点直接改（不经响应式代理 → 不触发重渲染），
         再按 data-file-path 换掉那一行的 outerHTML。整树不动、滚动位置不丢、
         懒追加行完好。节点或行找不到（未扫入/已删/目录收起）静默跳过。 */
      refreshFileRow: function(fields) {
        if (!fields || !fields.path) return;
        function find(list) {
          for (var i = 0; i < list.length; i++) {
            var n = list[i];
            if (!n.is_dir && n.path === fields.path) return n;
            if (n.children) { var hit = find(n.children); if (hit) return hit; }
          }
          return null;
        }
        var node = find(nodes);
        if (!node) return;
        Object.keys(fields).forEach(function(k) { node[k] = fields[k]; });
        var container = this.$el.querySelector('.tree-root');
        if (!container) return;
        var rows = container.querySelectorAll('.tree-file');
        for (var i = 0; i < rows.length; i++) {
          if (rows[i].getAttribute('data-file-path') === fields.path) {
            /* 就地重画不重放行级淡入动画：新行插进来不该再演一遍入场。 */
            var wasCurrent = rows[i].classList.contains('tree-current');
            var tmp = document.createElement('div');
            tmp.innerHTML = this.fileRowHtml(node);
            var fresh = tmp.firstElementChild;
            fresh.style.animation = 'none';
            if (wasCurrent) fresh.classList.add('tree-current');
            rows[i].replaceWith(fresh);
            if (wasCurrent) this.positionBand(fresh);
            if (cfg.picks) this.syncPicks(container);
            return;
          }
        }
      },

      findDirEl: function(dirPath) {
        var container = this.$el.querySelector('.tree-root');
        if (!container) return null;
        var dirs = container.querySelectorAll('.tree-dir');
        for (var i = 0; i < dirs.length; i++) {
          if (dirs[i].getAttribute('data-tree-path') === dirPath) return dirs[i];
        }
        return null;
      },

      insertLazy: function(detailsEl, html) {
        var childrenEl = detailsEl.querySelector('.tree-children');
        if (!childrenEl) {
          childrenEl = document.createElement('div');
          childrenEl.className = 'tree-children';
          detailsEl.appendChild(childrenEl);
        }
        childrenEl.insertAdjacentHTML('beforeend', html);
        childrenEl.dataset.lazyHtml = '1';
      },

      expandDir: async function(detailsEl, dirPath) {
        this.expandedDirs.add(dirPath);
        try {
          var data = await API.get('/api/files/expand?dir=' + encodeURIComponent(dirPath));
          if (!data.ok || !data.unindexed) return;

          var html = '';
          for (var i = 0; i < data.unindexed.length; i++) {
            var u = data.unindexed[i];
            // 与整棵树同一个行构造器：格子数、顺序逐一对齐，追加进来的行不会
            // 比上面的行左移（未索引 => 没有勾选框，也没有徽章可渲染）。
            html += this.fileRowHtml({ name: u.name, path: u.path, indexed: false, file_size: u.size });
          }
          if (!html) return;
          lazyHtml[dirPath] = (lazyHtml[dirPath] || '') + html;
          // 请求在途时树可能已重渲染（load/排序）：detailsEl 可能已脱离文档，
          // 插之前重新按路径取活节点，取不到就只缓存（afterRender 会回放）。
          var live = this.findDirEl(dirPath);
          if (live && !hasLazy(live)) {
            this.insertLazy(live, html);
            var cont = this.$el.querySelector('.tree-root');
            if (cont) this.syncBand(cont);
          }
        } catch (e) {
          console.error('expand dir failed:', e);
        }
      }
    };
  });

  function hasLazy(detailsEl) {
    var c = detailsEl.querySelector('.tree-children');
    return !!(c && c.dataset.lazyHtml === '1');
  }

  var tipEl = null;
  function ensureTreeTip() {
    if (tipEl) return tipEl;
    tipEl = document.createElement('div');
    tipEl.className = 'tree-tip';
    tipEl.setAttribute('role', 'tooltip');
    tipEl.setAttribute('aria-hidden', 'true');
    document.body.appendChild(tipEl);
    return tipEl;
  }

  function showTreeTip(target) {
    var raw = target.getAttribute('data-tree-tip');
    if (!raw) return;
    var el = ensureTreeTip();
    var rows = raw.split('|').map(function(part) {
      var idx = part.indexOf(':');
      var kind = idx >= 0 ? part.slice(0, idx) : '';
      var text = idx >= 0 ? part.slice(idx + 1) : part;
      var dot = '';
      if (kind === 'unindexed') {
        dot = '<span class="tree-tip-dot tree-tip-dot-hollow"></span>';
      } else if (STATUS_COLOR[kind]) {
        dot = '<span class="tree-tip-dot" style="background:' + STATUS_COLOR[kind] + '"></span>';
      } else if (kind === 'tags') {
        dot = '<span class="tree-tip-hash">#</span>';
      }
      return '<div class="tree-tip-row">' + dot + '<span>' + escHtml(text) + '</span></div>';
    }).join('');
    el.innerHTML = rows;
    el.classList.add('is-open');
    el.setAttribute('aria-hidden', 'false');

    var rect = target.getBoundingClientRect();
    var tipRect = el.getBoundingClientRect();
    var top = rect.top - tipRect.height - 8;
    if (top < 8) top = rect.bottom + 8;
    var left = rect.left + rect.width / 2 - tipRect.width / 2;
    var maxLeft = (window.innerWidth || 0) - tipRect.width - 8;
    if (maxLeft > 8) left = Math.min(Math.max(8, left), maxLeft);
    else left = 8;
    el.style.top = Math.round(top) + 'px';
    el.style.left = Math.round(left) + 'px';
  }

  function hideTreeTip() {
    if (!tipEl) return;
    tipEl.classList.remove('is-open');
    tipEl.setAttribute('aria-hidden', 'true');
  }
});
