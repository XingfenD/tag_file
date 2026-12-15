#!/usr/bin/env bash
# 前端静态检查：JS 语法 + JS/CSS↔模板双向引用一致性 + partial 定义引用检查 + 运行时 vendor 资产 + 导航路由↔页面注册表一致性。
# 语法：node --check 逐文件（vendor 除外）。
# 引用：模板引用的 /static/js/*.js 与 /static/css/*.css 必须存在；static/js、static/css 下（vendor 除外）每个文件必须至少被一个模板加载。
#       partials 下每个 {{define}} 必须被其他模板调用。
# 资源：vendor 下的运行时静态文件必须存在且非空。
set -u
root="$(cd "$(dirname "$0")/.." && pwd)"
webui="$root/cmd/webui"
fail=0

echo '── 1/6 JS syntax (node --check) ──'
while IFS= read -r -d '' f; do
  if ! node --check "$f" 2>&1; then
    echo "SYNTAX FAIL: ${f#"$root"/}"
    fail=1
  fi
done < <(find "$webui/static/js" -name '*.js' ! -path '*/vendor/*' -print0)

echo '── 2/6 template refs resolve to a real file ──'
while IFS= read -r ref; do
  p="$webui/${ref#/}"
  if [ ! -f "$p" ]; then
    echo "MISSING: $ref (referenced by templates, no such file)"
    fail=1
  fi
done < <(grep -rhoE '/static/(js/[^"]*\.js|css/[^"]*\.css)' "$webui/templates" | sort -u)

echo '── 3/6 every JS/CSS file is loaded by at least one template ──'
while IFS= read -r -d '' f; do
  rel="${f#"$webui"/}"
  n=$(grep -rl "/$rel" "$webui/templates" | wc -l)
  if [ "$n" -lt 1 ]; then
    echo "REF COUNT $n (want >= 1): $rel"
    fail=1
  fi
done < <(find "$webui/static/js" "$webui/static/css" \( -name '*.js' -o -name '*.css' \) ! -path '*/vendor/*' -print0)

echo '── 4/6 every partial define is called by another template ──'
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

echo '── 5/6 nav routes exist in the page registry ──'
# routes.js 的每个导航 route 必须是 pages.go 注册过的路由，否则侧边栏链接 404。
pages_routes=$(grep -o 'Route: "[^"]*"' "$webui/handlers/pages.go" | sed 's/Route: "//;s/"$//')
while IFS= read -r route; do
  [ -n "$route" ] || continue
  if ! printf '%s\n' "$pages_routes" | grep -qxF "$route"; then
    echo "UNREGISTERED NAV ROUTE: $route (in routes.js, not in handlers.Pages)"
    fail=1
  fi
done < <(grep -o "route: '[^']*'" "$webui/static/js/core/routes.js" | sed "s/route: '//;s/'$//")

echo '── 6/6 runtime vendor assets ──'
# PhotoSwipe 走运行时动态 import，1/2/3 步都看不见这三个文件；删了或清空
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
