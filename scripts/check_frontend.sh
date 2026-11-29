#!/usr/bin/env bash
# 前端安全网：JS 语法门 + JS↔模板双向引用一致性 + partial 定义引用检查 + 承重不变量哨兵。
# 语法：node --check 逐文件（vendor 除外——压缩产物不归我们维护）。
# 引用：模板里写的每个 /static/js/*.js 必须存在；static/js 下（vendor 除外）
#       每个文件必须恰好被一个模板加载——0 个是死代码，>1 个说明加载契约漂了。
#       partials 下每个 {{define}} 必须被别的模板调用——tagBadge 就是没人调用才发现的死模板。
# 哨兵：几条只靠注释约束、回归代价高的模板/运行时事实（详见 5/5 内联说明）。
set -u
root="$(cd "$(dirname "$0")/.." && pwd)"
webui="$root/cmd/webui"
fail=0

echo '── 1/5 JS syntax (node --check) ──'
while IFS= read -r -d '' f; do
  if ! node --check "$f" 2>&1; then
    echo "SYNTAX FAIL: ${f#"$root"/}"
    fail=1
  fi
done < <(find "$webui/static/js" -name '*.js' ! -path '*/vendor/*' -print0)

echo '── 2/5 template refs resolve to a real file ──'
while IFS= read -r ref; do
  p="$webui/${ref#/}"
  if [ ! -f "$p" ]; then
    echo "MISSING: $ref (referenced by templates, no such file)"
    fail=1
  fi
done < <(grep -rho '/static/js/[^"]*\.js' "$webui/templates" | sort -u)

echo '── 3/5 every JS file is loaded by exactly one template ──'
while IFS= read -r -d '' f; do
  rel="${f#"$webui"/}"
  n=$(grep -rl "/$rel" "$webui/templates" | wc -l)
  if [ "$n" -ne 1 ]; then
    echo "REF COUNT $n (want 1): $rel"
    fail=1
  fi
done < <(find "$webui/static/js" -name '*.js' ! -path '*/vendor/*' -print0)

echo '── 4/5 every partial define is called by another template ──'
while IFS= read -r -d '' f; do
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    n=$(grep -rl "{{template \"$name\"" "$webui/templates" | grep -vFx "$f" | wc -l)
    if [ "$n" -eq 0 ]; then
      echo "DEAD DEFINE: \"$name\" (${f#"$root"/}) is never invoked"
      fail=1
    fi
  done < <(grep -o '{{define "[^"]*"' "$f" | sed 's/{{define "//;s/"$//')
done < <(find "$webui/templates/partials" -name '*.html' -print0)

echo '── 5/5 load-bearing invariants (regression sentinels) ──'
det="$webui/templates/file_detail.html"
# 推荐流水线必须 x-if 挂载：x-show 只是隐藏，内部绑定仍在每轮求值，整段
# 随机打标 UI 会常驻运行。段落 wrapper 与按钮同款分流，形状漂移即失败。
if grep -q 'x-show="recommend' "$det"; then
  echo 'REGRESSION: recommend blocks use x-show in file_detail.html (must be x-if: x-show keeps inner bindings evaluating)'
  fail=1
fi
if ! grep -B1 'class="card-section wb-pipeline"' "$det" | grep -q '<template x-if="recommend">'; then
  echo 'REGRESSION: .wb-pipeline is no longer wrapped in <template x-if="recommend">'
  fail=1
fi
# 目录树是闭包里的裸 store，刻意不进 Alpine 响应式图（tree.js 头注）；
# 一旦有人把整棵树赋给 this.tree，每次 tick 都会深度代理整棵树。
if grep -qE 'this\.tree[[:space:]]*=[^=]' "$webui/static/js/core/tree.js"; then
  echo 'REGRESSION: core/tree.js assigns this.tree — the tree store must stay out of the reactive graph'
  fail=1
fi
# 视频节点不绑 @click：放大入口只在图片上，视频要保留原生控件点击。
if grep 'class="stage-media"' "$det" | grep '<video' | grep -q '@click'; then
  echo 'REGRESSION: <video class="stage-media"> binds @click — click-to-zoom is image-only by design'
  fail=1
fi
# PhotoSwipe 走运行时动态 import，1/2/3 步都看不见这两个文件；删了或清空
# 只有用户点开大图才会发现。
for v in photoswipe.esm.min.js photoswipe-lightbox.esm.min.js photoswipe.css; do
  if [ ! -s "$webui/static/vendor/$v" ]; then
    echo "MISSING/EMPTY vendor: static/vendor/$v (imported at runtime by core/lightbox.js)"
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  echo 'fe-check FAILED'
  exit 1
fi
echo 'fe-check OK'
