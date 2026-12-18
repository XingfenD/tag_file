/* TagFile 标签页数据加载：树/平铺分页、联想索引、侧栏计数与预设值的请求序列。 */
function createTagDataSource() {
  var listSeq = createSeq();
  var countsSeq = createSeq();
  var indexSeq = createSeq();
  var valuesSeq = createSeq();

  function updateSideCounts(page, tree) {
    countsSeq.bump();
    var summary = TagTreeModel.counts(tree);
    page.sideCounts = summary.counts;
    page.sideTotal = summary.total;
  }

  /* 过滤视图下的变更也要回写侧栏：单独取一次未过滤的树。 */
  async function reloadSideCounts(page) {
    var seq = countsSeq.next();
    var data = await API.get('/api/tags?view=tree');
    if (!countsSeq.isCurrent(seq)) return;
    if (!data || !data.ok) { reportFailure(data, '侧栏计数刷新失败'); return; }
    if (data.view === 'tree') updateSideCounts(page, data.tree || []);
  }

  /* 平铺视图下树是空的，父标签联想改从整份索引接口取。
     all=1 契约在 loadAllTagsSafe 里（view=flat），这里不手拼查询串。 */
  async function loadTagIndex(page) {
    var seq = indexSeq.next();
    var tags = await API.loadAllTagsSafe();
    if (!indexSeq.isCurrent(seq) || page.view !== 'flat') return;
    page.tagIndex = tags || [];
  }

  async function loadValues(page) {
    var seq = valuesSeq.next();
    var ids = TagTreeModel.collectIDs(page.tree, page.flatItems);
    if (ids.length === 0) { page.valuesMap = {}; return; }
    var data = await API.get('/api/tags/values/batch?ids=' + encodeURIComponent(ids.join(',')));
    if (!valuesSeq.isCurrent(seq)) return;
    if (!data || !data.ok) { reportFailure(data, '标签预设值加载失败'); page.valuesMap = {}; return; }
    page.valuesMap = data.values || {};
  }

  function afterLoad(page) {
    if (page.view === 'tree') {
      if (!page.category && !page.query) updateSideCounts(page, page.tree || []);
      else reloadSideCounts(page);
      page.flatItems = [];
      if (!page._initialized) {
        page.collapseAll();
        page._initialized = true;
      }
    } else {
      loadTagIndex(page);
    }
    loadValues(page);
  }

  function listSpec(page) {
    var tree = page.view === 'tree';
    return {
      fetch: function() {
        var params = 'view=' + page.view;
        if (page.category) params += '&category_id=' + page.category;
        if (page.query) params += '&q=' + encodeURIComponent(page.query);
        if (page.view === 'flat') params += '&page=' + page.page;
        return API.get('/api/tags?' + params).then(function(data) {
          if (data && data.depth_limit) page.depthLimit = Number(data.depth_limit) || page.depthLimit;
          return data;
        });
      },
      itemsKey: tree ? 'tree' : 'flatItems',
      dataKey: tree ? 'tree' : 'items',
      clamp: !tree,
      errKey: 'error',
      netErrMsg: '网络请求失败',
      after: function(p) { afterLoad(p); }
    };
  }

  /* 扁平视图的 q 一定回平铺、树视图无 q 回树，响应视图可在请求前定死。 */
  function refresh(page, silent) {
    page.view = page.query ? 'flat' : page.view;
    return pagedLoad(page, listSpec(page), silent, listSeq);
  }

  function invalidate() {
    listSeq.bump();
    countsSeq.bump();
    indexSeq.bump();
    valuesSeq.bump();
  }

  return {
    refresh: refresh,
    reloadSideCounts: reloadSideCounts,
    loadTagIndex: loadTagIndex,
    loadValues: loadValues,
    updateSideCounts: updateSideCounts,
    invalidate: invalidate
  };
}
