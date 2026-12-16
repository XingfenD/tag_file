#!/bin/bash
# 生成一个可直接浏览的演示工作区：目录树、分类/标签/标签值、已扫描文件、
# 识别任务，以及「复用 + 新词」两类待审建议。只写入 temp/demo_workspace，
# 不碰任何既有工作区；每次都从空目录重建。
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
BIN="$PROJECT_ROOT/tagfile.out"
WORKSPACE="$PROJECT_ROOT/temp/demo_workspace"
DB="$WORKSPACE/.tagfile/tagfile.db"

# 64×64 纯色 PNG，让缩略图在列表里能看出内容差异；内容不重要，占位即可。
PNG_TEAL="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAeklEQVR4nO3PUQkAIBTAwBfIqIYwqiH8OITBAtxmnf11wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWPHYBlfiBPENG/R8AAAAASUVORK5CYII="
PNG_AMBER="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAeklEQVR4nO3PUQkAIBTAwJfIyMYyjyH8OITBAtzm7PV1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWPHYBoP0hh7u+vXYAAAAASUVORK5CYII="
PNG_SLATE="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAeklEQVR4nO3PUQkAIBTAwJfTENawtiH8OITBAtxm7fN1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWPHYB+ojxLa9ALx4AAAAASUVORK5CYII="
PNG_ROSE="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAeUlEQVR4nO3PwQkAIBDAsJvYt9M5m0P4CEKhA6Rz1v664YIGtKABLWhACxrQgga0oAEtaEALGtCCBrSgAS1oQAsa0IIGtKABLWhACxrQgga0oAEtaEALGtCCBrSgAS1oQAsa0IIGtKABLWhACxrQgga0oAEtaEALHrut30GHtL4FoAAAAABJRU5ErkJggg=="
PNG_NIGHT="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAe0lEQVR4nO3PQQ0AIBDAsFPCGyX4l4QIHg3JkgnoZu3zdcMFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjx2AQ8+wHnus0OAAAAAAElFTkSuQmCC"
PNG_MOSS="iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAeklEQVR4nO3PUQkAIBTAwJfTEMYxryH8OITBAtxmn/V1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWPHYBXiThPDxVSc0AAAAASUVORK5CYII="

cd "$PROJECT_ROOT"
if [ ! -x "$BIN" ]; then
	echo "=== 构建 tagfile ==="
	go build -o "$BIN" ./cmd/cli
fi

echo "=== 重建演示工作区：$WORKSPACE ==="
rm -rf "$WORKSPACE"
mkdir -p "$WORKSPACE/photos" "$WORKSPACE/videos" "$WORKSPACE/inbox"

write_png() {
	printf '%s' "$2" | base64 -d > "$1"
}

write_png "$WORKSPACE/photos/cat-british.png" "$PNG_TEAL"
write_png "$WORKSPACE/photos/cat-ragdoll.png" "$PNG_ROSE"
write_png "$WORKSPACE/photos/dog-husky.png" "$PNG_SLATE"
write_png "$WORKSPACE/photos/sunset-beach.png" "$PNG_AMBER"
write_png "$WORKSPACE/photos/street-night.png" "$PNG_NIGHT"
write_png "$WORKSPACE/inbox/portrait-window.png" "$PNG_MOSS"

# 视频只占位：抽帧本来就需要真实文件，这里给的是可扫描的条目。
echo "dummy video content" > "$WORKSPACE/videos/cat-playing.mp4"
echo "dummy video content" > "$WORKSPACE/videos/dog-running.mp4"
echo "dummy video content" > "$WORKSPACE/videos/timelapse-city.mp4"

cd "$WORKSPACE"
run() { "$BIN" "$@"; }

echo "=== 分类与标签 ==="
run category add "内容主体"
run category add "画面属性"
run category add "文件类型"

run tag add "内容主体" "猫"
run tag value add "猫" "英短"
run tag value add "猫" "布偶"
run tag value add "猫" "橘猫"
run tag add "内容主体" "狗"
run tag value add "狗" "哈士奇"
run tag value add "狗" "金毛"
run tag add "内容主体" "风景"
run tag add "内容主体" "人物"

run tag add "画面属性" "户外"
run tag value add "户外" "海边"
run tag value add "户外" "公园"
run tag value add "户外" "街道"
run tag add "画面属性" "室内"
run tag add "画面属性" "夜景"
run tag add "画面属性" "白天"

run tag add "文件类型" "图片"
run tag add "文件类型" "视频"

echo "=== 扫描 ==="
run file scan .

echo "=== 给一部分文件打标 ==="
run file tag photos/cat-british.png 猫
run file tag photos/cat-british.png 室内
run file tag photos/cat-british.png 图片

run file tag photos/dog-husky.png 狗
run file tag photos/dog-husky.png 户外
run file tag photos/dog-husky.png 图片

run file tag photos/sunset-beach.png 风景
run file tag photos/sunset-beach.png 户外
run file tag photos/sunset-beach.png 图片

run file tag videos/cat-playing.mp4 猫
run file tag videos/cat-playing.mp4 视频

# 一部分文件标记完成，完成度进度条才有中间值可看。
run file done photos/cat-british.png
run file done photos/dog-husky.png
run file done photos/sunset-beach.png
run file done videos/cat-playing.mp4

echo "=== 写入识别任务与建议 ==="
if [ -n "${SEED_BIN:-}" ]; then
	"$SEED_BIN" "$WORKSPACE"
else
	(cd "$PROJECT_ROOT" && go run ./scripts/seed_demo_workspace.go "$WORKSPACE")
fi

sql() { sqlite3 "$DB" "$1"; }

echo ""
echo "========================================="
echo "              演示工作区已就绪"
echo "========================================="
echo "文件：$(sql "select count(*) from files;")"
echo "分类：$(sql "select count(*) from tag_categories;")    标签：$(sql "select count(*) from tags;")"
echo "识别任务：$(sql "select count(*) from ai_tasks;")（失败 $(sql "select count(*) from ai_tasks where status='failed';")）"
echo "待审建议：$(sql "select count(*) from ai_suggestions where review_status='pending';")    已通过：$(sql "select count(*) from ai_suggestions where review_status='approved';")"
echo ""
echo "启动 WebUI："
echo "  ./tagfile-webui.out --source $WORKSPACE --addr :8090"
echo "或 Docker："
echo "  docker run -d --name tagfile-demo -p 8090:8088 -v \"$WORKSPACE:/data\" tagfile-webui"
echo ""
