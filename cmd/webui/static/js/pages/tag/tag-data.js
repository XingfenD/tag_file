/* TagFile 标签页数据加载：树/平铺分页、联想索引、侧栏计数与预设值的请求序列。 */
function createTagDataSource() {
  var listSeq = createSeq();
  var indexSeq = createSeq();
  var valuesSeq = createSeq();
  var indexRequest = null;

  function applyCategoryCounts(page, counts) {
    var sideCounts = {};
    var total = 0;
    Object.keys(counts || {}).forEach(function(key) {
      var n = Number(counts[key]) || 0;
      sideCounts[key] = n;
      total += n;
    });
    page.sideCounts = sideCounts;
    page.sideTotal = total;
  }

  /* 平铺视图的整份索引在多次刷新间复用：在途请求合并为一次，成功结果
     （含空表）直接复用；失败只释放本次请求、不缓存。all=1 契约在 loadAllTagsSafe 里。 */
  function loadIndex() {
    if (indexRequest) return indexRequest;
    var request = API.loadAllTagsSafe().then(function(tags) {
      if (tags === API.NET) {
        if (indexRequest === request) indexRequest = null;
        return [];
      }
      return tags || [];
    }, function() {
      if (indexRequest === request) indexRequest = null;
      return [];
    });
    indexRequest = request;
    return request;
  }

  async function loadTagIndex(page) {
    var seq = indexSeq.next();
    var tags = await loadIndex();
    if (!indexSeq.isCurrent(seq) || page.view !== 'flat') return;
    page.tagIndex = tags;
  }

  async function loadValues(page) {
    var seq = valuesSeq.next();
    var ids = page.view === 'tree'
      ? TagTreeModel.collectIDs(page.tree, [])
      : TagTreeModel.collectIDs([], page.flatItems);
    if (ids.length === 0) { page.valuesMap = {}; return; }
    var data = await API.get('/api/tags/values/batch?ids=' + encodeURIComponent(ids.join(',')));
    if (!valuesSeq.isCurrent(seq)) return;
    if (!data || !data.ok) { reportFailure(data, '标签预设值加载失败'); page.valuesMap = {}; return; }
    page.valuesMap = data.values || {};
  }

  function afterLoad(page, data) {
    if (data && data.category_counts) {
      applyCategoryCounts(page, data.category_counts);
    } else if (page.view === 'tree') {
      var summary = TagTreeModel.counts(page.tree || []);
      page.sideCounts = summary.counts;
      page.sideTotal = summary.total;
    }
    if (page.view === 'tree') {
      page.flatItems = [];
      if (!page._initialized) {
        page.collapseAll();
        page._initialized = true;
      }
    } else {
      page.tree = [];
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
        return API.get('/api/tags?' + params);
      },
      itemsKey: tree ? 'tree' : 'flatItems',
      dataKey: tree ? 'tree' : 'items',
      clamp: !tree,
      errKey: 'error',
      netErrMsg: '网络请求失败',
      after: function(p, data) {
        if (data && data.depth_limit) p.depthLimit = Number(data.depth_limit) || p.depthLimit;
        afterLoad(p, data);
      }
    };
  }

  /* 扁平视图的 q 一定回平铺、树视图无 q 回树，响应视图可在请求前定死。 */
  function refresh(page, silent) {
    page.view = page.query ? 'flat' : page.view;
    return pagedLoad(page, listSpec(page), silent, listSeq);
  }

  function invalidate() {
    listSeq.bump();
    indexSeq.bump();
    valuesSeq.bump();
    indexRequest = null;
  }

  return {
    refresh: refresh,
    invalidate: invalidate
  };
}
