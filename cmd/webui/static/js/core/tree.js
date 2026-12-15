/* 树节点不进 Alpine 响应式代理；x-html 只随 renderToken 与 cfg.sort() 重绘。 */

function countSubtreeAi(node) {
  var total = { pending: 0, running: 0, failed: 0 };
  if (!node || !node.children) return total;
  function walk(arr) {
    for (var i = 0; i < arr.length; i++) {
      var c = arr[i];
      if (c.is_dir) {
        if (c.children) walk(c.children);
      } else if (c.indexed) {
        if (c.ai_status === 'pending') total.pending++;
        else if (c.ai_status === 'running') total.running++;
        else if (c.ai_status === 'failed') total.failed++;
      }
    }
  }
  walk(node.children);
  return total;
}

function treeNodeMatches(n, filter) {
  if (!n) return false;
  if (filter === 'indexed') return !!n.indexed;
  if (filter === 'ai') return !!n.indexed && !!n.ai_status;
  return true;
}

document.addEventListener('alpine:init', function() {

  var STATUS_COLOR = {
    done: 'var(--success)',
    pending: 'var(--warning)',
    running: 'var(--accent)',
    failed: 'var(--danger)',
    unindexed: 'var(--ink-muted)'
  };

  Alpine.data('directoryTree', function(cfg) {
    cfg = cfg || {};
    // 宿主元素：x-html 求值时 this.$el 会指向子元素 .tree-root，不能依赖动态 $el。
    var rootEl = null;
    var nodes = [];
    var lazyHtml = {};
    var scrollRestored = false;
    var loadSeq = createSeq();

    function hostEl(ctx) {
      return rootEl || (ctx && ctx.$el) || null;
    }

    function treeRoot(ctx) {
      var el = hostEl(ctx);
      if (!el) return null;
      if (el.classList && el.classList.contains('tree-root')) return el;
      return el.querySelector ? el.querySelector('.tree-root') : null;
    }

    return {
      renderToken: 0,
      loading: true,
      error: '',
      isEmpty: true,
      expandedDirs: new Set(),

      init: function() {
        rootEl = this.$el || null;
        this.load();
      },

      load: async function(opts) {
        var silent = !!(opts && opts.silent);
        var seq = loadSeq.next();
        if (!silent) this.loading = true;
        var data = await API.get('/api/files');
        if (API.mediaExtsReady) await API.mediaExtsReady;
        if (!loadSeq.isCurrent(seq)) return;
        if (data.net || !data.ok) {
          if (silent && nodes.length > 0) { this.loading = false; return; }
          nodes = [];
          this.error = data.net ? '加载失败' : (data.msg || '加载失败');
        } else {
          nodes = data.tree || [];
          this.error = '';
        }
        this.expandedDirs = new Set();
        lazyHtml = {};
        this.isEmpty = !nodes.length;
        this.loading = false;
        this._pendingLoaded = true;
        this.renderToken++;
      },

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

      currentFilter: function() {
        return cfg.filter ? cfg.filter() : 'all';
      },

      filterEmpty: function() {
        this.renderToken;
        var filter = this.currentFilter();
        if (filter === 'all' || nodes.length === 0) return false;
        function hasMatch(list) {
          return (list || []).some(function(n) {
            if (n.is_dir) return hasMatch(n.children);
            return treeNodeMatches(n, filter);
          });
        }
        return !hasMatch(nodes);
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
          var dirPath = n.path || '';
          var openAttr = '';
          try {
            if (typeof sessionStorage !== 'undefined' && sessionStorage.getItem('tagfile_tree_open:' + dirPath) === '1') {
              openAttr = ' open';
            }
          } catch (e) {}
          var html = '<details class="tree-dir"' + openAttr + ' data-tree-path="' + escHtml(dirPath) + '" style="--td:' + depth + '">' +
            '<summary class="row tree-summary"><span class="tree-caret">' + iconHtml('chevron-right') + '</span>' +
            '<span class="tree-dir-name">' + escHtml(n.name) + '/</span>' +
            self.dirStatusHtml(n, totalAi) + '</summary>' +
            children + '</details>';
          return { html: html, ai: totalAi };
        }
        this.$nextTick(function() {
          self.afterRender();
          if (self._pendingLoaded) {
            self._pendingLoaded = false;
            if (cfg.onLoaded) cfg.onLoaded({
              isEmpty: self.isEmpty,
              error: self.error
            });
          }
        });
        var sorted = this.sortedNodes(nodes);
        if (!sorted || sorted.length === 0) return '';
        return sorted.map(function(n) { return nodeRender(n, 0).html; }).join('');
      },

      fileRowHtml: function(n) {
        var cls = 'row tree-file' + (n.indexed ? '' : ' tree-unindexed');
        var nameHtml = n.indexed
          ? '<a href="' + fileDetailHref(n.path) + '">' + escHtml(n.name) + '</a>'
          : '<span>' + escHtml(n.name) + '</span>';
        var icon = n.indexed ? fileThumbHtml(n.id, n.name, 'file-thumb-sm file-thumb-preview') : '';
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

        var tipRows = states.map(function(it) { return { kind: it.kind, text: it.label }; });
        var labels = states.map(function(it) { return it.label; });
        if (tagCnt > 0) {
          tipRows.push({ kind: 'tags', text: '已贴 ' + tagCnt + ' 个标签' });
          labels.push('已贴 ' + tagCnt + ' 个标签');
        }
        var labelText = labels.join(' · ');
        return '<span class="tree-ind" tabindex="0" role="img" aria-label="' + escHtml(labelText) +
          '" data-tree-tip="' + escHtml(JSON.stringify(tipRows)) + '">' + dotHtml + '</span>';
      },

      dirStatusHtml: function(n, precomputedAi) {
        var hasFiles = typeof n.file_count === 'number';
        var total = hasFiles ? Math.max(0, Number(n.file_count) || 0) : 0;
        var done = Math.max(0, Number(n.done_count) || 0);
        var tagCnt = Math.max(0, Number(n.tag_cnt) || 0);
        var ai = precomputedAi;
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

        var ringHtml = '<span class="tree-dir-ring" style="--pct:' + pct + '%">' + coreHtml + '</span>';
        var ratioHtml = hasFiles
          ? '<span class="tree-dir-ratio' + (allDone ? ' is-done' : '') + '">' + done + '/' + total + '</span>'
          : '';

        var tipRows = [];
        var labels = [];
        if (hasFiles) {
          var doneText = '已完成 ' + done + ' / ' + total + ' 个文件';
          tipRows.push({ kind: 'done', text: doneText });
          labels.push(doneText);
        }
        if (ai.pending > 0) {
          tipRows.push({ kind: 'pending', text: ai.pending + ' 个文件有待审 AI 建议' });
          labels.push(ai.pending + ' 个待审');
        }
        if (ai.running > 0) {
          tipRows.push({ kind: 'running', text: ai.running + ' 个文件正在 AI 识别' });
          labels.push(ai.running + ' 个识别中');
        }
        if (ai.failed > 0) {
          tipRows.push({ kind: 'failed', text: ai.failed + ' 个文件识别失败' });
          labels.push(ai.failed + ' 个失败');
        }
        if (tagCnt > 0) {
          tipRows.push({ kind: 'tags', text: '累计 ' + tagCnt + ' 个标签' });
          labels.push('累计 ' + tagCnt + ' 个标签');
        }
        return ratioHtml + '<span class="tree-ind tree-dir-ind" role="img" aria-label="' + escHtml(labels.join(' · ')) +
          '" data-tree-tip="' + escHtml(JSON.stringify(tipRows)) + '">' + ringHtml + '</span>';
      },

      isAiMedia: function(name) {
        if (!name) return false;
        var dot = name.lastIndexOf('.');
        if (dot < 0) return false;
        var ext = name.slice(dot + 1).toLowerCase();
        return AI_IMAGE_EXTS.indexOf(ext) >= 0 || AI_VIDEO_EXTS.indexOf(ext) >= 0;
      },

      afterRender: function() {
        var container = treeRoot(this);
        if (!container) return;
        if (cfg.picks) {
          this.bindPickEvents(container);
          this.syncPicks(container);
        }
        this.bindNavEvents(container);
        this.bindTipEvents(container);
        this.bindScrollMemory(container);
        var self = this;
        var allowLazy = cfg.lazyUnindexed !== false;
        container.querySelectorAll('.tree-dir[data-tree-path]').forEach(function(el) {
          var dirPath = el.getAttribute('data-tree-path');
          var key = 'tagfile_tree_open:' + dirPath;
          if (el.open && lazyHtml[dirPath] && !hasLazy(el)) self.insertLazy(el, lazyHtml[dirPath]);
          if (allowLazy && el.open && !self.expandedDirs.has(dirPath) && !lazyHtml[dirPath]) {
            self.expandDir(el, dirPath);
          }
          if (el.dataset.toggleWired === '1') return;
          el.dataset.toggleWired = '1';
          el.addEventListener('toggle', function() {
            writeStored(sessionStorage, key, el.open ? '1' : '0');
            self.syncBand(container);
            if (allowLazy && el.open && !self.expandedDirs.has(dirPath) && !lazyHtml[dirPath]) {
              self.expandDir(el, dirPath);
            }
          });
        });
        if (cfg.scrollKey && !scrollRestored) {
          scrollRestored = true;
          this.restoreScroll(container);
        }
        if (cfg.getCurrent) this.markCurrent(cfg.getCurrent(), container);
      },

      bindScrollMemory: function(container) {
        if (!cfg.scrollKey) return;
        var host = container.closest('.dir-section, #file-tree');
        if (!host || host.dataset.scrollMemBound === '1') return;
        host.dataset.scrollMemBound = '1';
        var key = cfg.scrollKey;
        host.addEventListener('scroll', function() {
          writeStored(sessionStorage, key, String(Math.round(host.scrollTop || 0)));
        }, { passive: true });
      },

      restoreScroll: function(container) {
        var host = container.closest('.dir-section, #file-tree');
        if (!host) return;
        try {
          var saved = parseInt(sessionStorage.getItem(cfg.scrollKey), 10);
          if (isFinite(saved) && saved > 0) host.scrollTop = saved;
        } catch (e) {}
      },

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

      syncPicks: function(container) {
        var picked = cfg.getPicks ? cfg.getPicks() : [];
        container.querySelectorAll('input[data-ai-pick]').forEach(function(el) {
          el.checked = picked.indexOf(el.getAttribute('data-path')) !== -1;
        });
      },

      bindNavEvents: function(container) {
        if (!cfg.onFileClick) return;
        if (container.dataset.navBound === '1') return;
        container.dataset.navBound = '1';
        container.addEventListener('click', function(e) {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
          if (e.target.closest('input[data-ai-pick]')) return;
          var row = e.target.closest('.tree-file:not(.tree-unindexed)');
          if (!row) return;
          var a = e.target.closest('.tree-file a');
          if (a) e.preventDefault();
          var link = a || row.querySelector('.tree-name a');
          cfg.onFileClick({
            path: row.getAttribute('data-file-path') || '',
            name: link ? link.textContent : ''
          });
        });
      },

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

      // 按属性遍历定位，避免文件名中的引号/反斜杠破坏 CSS 选择器。
      reveal: function(path) {
        if (!path) return;
        var container = treeRoot(this);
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

      positionBand: function(row) {
        var host = hostEl(this);
        if (!host) return;
        var band = host.querySelector('.tree-current-band');
        if (!band) {
          band = document.createElement('div');
          band.className = 'tree-current-band no-move';
          host.appendChild(band);
        }
        // 收起的 details 走 content-visibility: hidden，行仍保留旧高度，需检查祖先折叠态。
        if (!row || row.offsetHeight === 0 || row.closest('details:not([open])')) {
          band.classList.add('hidden', 'no-move');
          band.style.height = '0px';
          band.style.transform = 'translateY(0)';
          return;
        }
        var y, a;
        if (row.getAnimations && row.getAnimations({ subtree: true }).length) {
          // 入场动画在途时 rect 含 transform 偏移，改走 offsetTop 布局链。
          y = 0;
          for (a = row; a && a !== host; a = a.offsetParent) y += a.offsetTop;
        } else {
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

      // 延迟复查落位，修正 details 惰性渲染与懒追加行带来的布局偏移。
      settleBand: function() {
        var self = this;
        if (this._settleTimer) clearTimeout(this._settleTimer);
        this._settleTimer = setTimeout(function() {
          var container = treeRoot(self);
          if (container) self.syncBand(container);
        }, 600);
      },

      destroy: function() {
        if (this._settleTimer) clearTimeout(this._settleTimer);
      },

      // 仅替换 .tree-ind，避免重建整行导致缩略图闪烁。
      refreshFileRow: function(fields) {
        if (!fields || !fields.path) return;
        function find(list, trail) {
          for (var i = 0; i < list.length; i++) {
            var n = list[i];
            if (!n.is_dir && n.path === fields.path) return { node: n, ancestors: trail };
            if (n.children) {
              var hit = find(n.children, trail.concat([n]));
              if (hit) return hit;
            }
          }
          return null;
        }
        var found = find(nodes, []);
        if (!found) return;
        var node = found.node;
        var oldTagCnt = Number(node.tag_cnt) || 0;
        var oldDone = !!node.tag_done;
        var oldAi = node.ai_status || '';

        var changed = false;
        Object.keys(fields).forEach(function(k) {
          if (k === 'path') return;
          var prev = node[k];
          var next = fields[k];
          if (k === 'tag_cnt') {
            if ((Number(prev) || 0) !== (Number(next) || 0)) changed = true;
          } else if (k === 'tag_done') {
            if (!!prev !== !!next) changed = true;
          } else if (k === 'ai_status') {
            if ((prev || '') !== (next || '')) changed = true;
          } else if (prev !== next) {
            changed = true;
          }
        });
        if (!changed) return;

        Object.keys(fields).forEach(function(k) { node[k] = fields[k]; });
        var dTag = (Number(node.tag_cnt) || 0) - oldTagCnt;
        var dDone = (node.tag_done ? 1 : 0) - (oldDone ? 1 : 0);
        var aiChanged = (node.ai_status || '') !== oldAi;

        found.ancestors.forEach(function(anc) {
          if (dTag) anc.tag_cnt = Math.max(0, (Number(anc.tag_cnt) || 0) + dTag);
          if (dDone) anc.done_count = Math.max(0, (Number(anc.done_count) || 0) + dDone);
        });

        var container = treeRoot(this);
        if (!container) return;
        var rows = container.querySelectorAll('.tree-file');
        for (var i = 0; i < rows.length; i++) {
          if (rows[i].getAttribute('data-file-path') === fields.path) {
            var oldInd = rows[i].querySelector('.tree-ind');
            var indHtml = this.fileStatusHtml(node);
            if (indHtml) {
              var tmp = document.createElement('div');
              tmp.innerHTML = indHtml;
              var freshInd = tmp.firstElementChild;
              if (oldInd) oldInd.replaceWith(freshInd);
              else rows[i].appendChild(freshInd);
            } else if (oldInd) {
              oldInd.remove();
            }
            break;
          }
        }
        if ((dTag || dDone || aiChanged) && found.ancestors.length) {
          var self = this;
          found.ancestors.forEach(function(anc) {
            var dirEl = self.findDirEl(anc.path || '');
            var summary = dirEl && dirEl.querySelector(':scope > .tree-summary');
            if (!summary) return;
            summary.querySelectorAll('.tree-dir-ratio, .tree-dir-ind').forEach(function(el) { el.remove(); });
            summary.insertAdjacentHTML('beforeend', self.dirStatusHtml(anc, countSubtreeAi(anc)));
          });
        }
      },

      findDirEl: function(dirPath) {
        var container = treeRoot(this);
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
        var data = await API.get('/api/files/expand?dir=' + encodeURIComponent(dirPath));
        if (!data.ok || !data.unindexed) return;

        var html = '';
        for (var i = 0; i < data.unindexed.length; i++) {
          var u = data.unindexed[i];
          html += this.fileRowHtml({ name: u.name, path: u.path, indexed: false, file_size: u.size });
        }
        if (!html) return;
        lazyHtml[dirPath] = (lazyHtml[dirPath] || '') + html;
        // 请求在途树可能已重绘，重新按路径取活节点。
        var live = this.findDirEl(dirPath);
        if (live && !hasLazy(live)) {
          this.insertLazy(live, html);
          var cont = treeRoot(this);
          if (cont) this.syncBand(cont);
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
    tipEl.className = 'tree-tip glass glass--pop glass--sm';
    tipEl.setAttribute('role', 'tooltip');
    tipEl.setAttribute('aria-hidden', 'true');
    document.body.appendChild(tipEl);
    return tipEl;
  }

  function showTreeTip(target) {
    var raw = target.getAttribute('data-tree-tip');
    if (!raw) return;
    var el = ensureTreeTip();
    var parsed;
    try { parsed = JSON.parse(raw); } catch (e) { return; }
    var rows = parsed.map(function(item) {
      var kind = item.kind;
      var text = item.text;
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
