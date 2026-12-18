/* TagFile AI 审核共享件：状态徽章映射、批量跳过播报、审核提交与建议编辑
   弹窗，详情页与待审队列共用这一份。在 utils.js 之后加载。 */

var ensureAiSchema, statusMeta, aiBadgeClass, aiBadgeText;

(function() {

/* ── 状态徽章（合法枚举由 /api/ai/schema 下发，这里只有文案与样式映射）──
   配色唯一来源是 tags.css 的 badge-ai-*。 */
var STATUS_META = {
  queued:   { label: '排队中',   badgeClass: 'badge-ai-pending' },
  running:  { label: '识别中',   badgeClass: 'badge-ai-running' },
  done:     { label: '已完成',   badgeClass: 'badge-done' },
  failed:   { label: '识别失败', badgeClass: 'badge-ai-failed' },
  pending:  { label: '待审',     badgeClass: 'badge-ai-pending' },
  approved: { label: 'AI 通过',  badgeClass: 'badge-ai-approved' }
};

var aiSchema = null;
var aiSchemaPromise = null;

ensureAiSchema = function() {
  if (aiSchema) return Promise.resolve(aiSchema);
  if (!aiSchemaPromise) {
    aiSchemaPromise = API.get('/api/ai/schema').then(function(d) {
      if (d && d.ok && d.ai_statuses) { aiSchema = d; return aiSchema; }
      aiSchemaPromise = null;
      return null;
    }, function(e) {
      aiSchemaPromise = null;
      throw e;
    });
  }
  return aiSchemaPromise;
};

statusMeta = function(status) {
  if (!status) return null;
  // hasOwnProperty：'constructor'/'toString' 之类的键不能顺带命中原型上的东西。
  return Object.prototype.hasOwnProperty.call(STATUS_META, status) ? STATUS_META[status] : null;
};

function aiStatusMeta(status) {
  if (!aiSchema || !status) return null;
  if (aiSchema.ai_statuses.indexOf(status) < 0) return null;
  return statusMeta(status);
}

aiBadgeClass = function(status) {
  var m = aiStatusMeta(status);
  return m ? m.badgeClass : '';
};

aiBadgeText = function(status) {
  var m = aiStatusMeta(status);
  return m ? m.label : '';
};

})();

/* 批量识别跳过播报：文件树与待审队列共用同一 skipped 汇总文案，
   原因按首次出现顺序聚合。 */
function skipSummary(skipped) {
  var counts = {}, order = [];
  skipped.forEach(function(s) {
    var reason = s.reason || '未知原因';
    if (!(reason in counts)) { counts[reason] = 0; order.push(reason); }
    counts[reason]++;
  });
  return '跳过 ' + skipped.length + ' 个: ' +
    order.map(function(r) { return r + ' ×' + counts[r]; }).join(', ');
}

async function submitAiReview(ids, kind, opts) {
  opts = opts || {};
  var list = (ids || []).filter(function(id) { return id !== undefined && id !== null; });
  if (!list.length) return false;
  var approve = kind === 'approve';
  var params = new URLSearchParams();
  list.forEach(function(id) { params.append('ids', id); });
  var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
  var count = approve ? (d && d.approved) : (d && d.rejected);
  if (count == null) count = list.length;
  var okFallback = opts.okFallback || (approve ? '已通过 ' + count + ' 条建议' : '已拒绝 ' + count + ' 条建议');
  var failFallback = opts.failFallback || (opts.batch
    ? (approve ? '批量通过失败' : '批量拒绝失败')
    : (approve ? '通过失败' : '拒绝失败'));
  if (!reportResult(d, okFallback, failFallback)) return false;
  reportAiFailures(d.failures || []);
  return true;
}

/* AI 建议失败播报：approve/reject 信封里的 failures（[{id, msg}]）在待审队列
   与详情页共用；最多逐条播 3 条，其余汇总成一条，避免刷屏。 */
function reportAiFailures(failures) {
  var shown = Math.min(failures.length, 3);
  for (var i = 0; i < shown; i++) {
    showToast('建议 #' + failures[i].id + ' 未处理: ' + (failures[i].msg || '未知原因'), 'error');
  }
  if (failures.length > shown) showToast('另有 ' + (failures.length - shown) + ' 条未处理', 'error');
}

/* ── 建议编辑弹窗（待审队列与详情页共用）──
   选中已有标签会把它的 id 一起存下来，通过时按 id 入库；只输入名称则按名解析或新建。
   保存成功后回调 onSaved。 */
function openSuggestionEditModal(item, allTags, onSaved) {
  Modal.show({
    title: '编辑建议 #' + item.suggestion_id,
    size: 'lg',
    fields: [
      { label: '分类', name: 'category_name', value: item.final_category_name,
        placeholder: '已有分类名', help: '必须是已有分类：通过时不会自动新建分类。' },
      { label: '标签名', name: 'tag_name', value: item.final_tag_name, required: true,
        placeholder: '输入以搜索已有标签...',
        autocomplete: { tags: allTags || [], idField: 'final_tag_id' },
        pickedId: Number(item.final_tag_id) || 0,
        help: '输入新名称将在通过时新建；选择已有标签则直接复用。' },
      { label: '值', name: 'tag_value', value: item.final_value, placeholder: '可选' }
    ],
    onSave: async function(values) {
      var tagName = (values.tag_name || '').trim();
      var body = {
        category_name: (values.category_name || '').trim(),
        tag_name: tagName,
        tag_value: (values.tag_value || '').trim()
      };
      /* 手打名称会把选中 id 清空，此时不带该字段，服务端随之清掉旧 id。 */
      var pinnedID = Number(values.final_tag_id) || 0;
      if (pinnedID) body.final_tag_id = pinnedID;
      var d = await API.put('/api/ai/suggestions/' + item.suggestion_id, body);
      if (!reportResult(d, '建议已更新', '更新失败')) return false;
      if (onSaved) onSaved(d);
    }
  });
}
