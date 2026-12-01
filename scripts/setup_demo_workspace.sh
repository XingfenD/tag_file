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
if [ ! -f "$BIN" ]; then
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
sql() { sqlite3 "$DB" "$1"; }

file_id() { sql "select file_id from files where file_path='$1' limit 1;"; }
tag_id() { sql "select tag_id from tags where tag_name='$1' order by tag_id limit 1;"; }

# 一个任务挂到某个文件上，状态与帧数可控；返回新任务 id。
add_task() {
	sql "insert into ai_tasks (file_id, status, error, frame_count, source_task_id, refine_status)
	     values ($1, '$2', '$3', $4, 0, '');
	     select last_insert_rowid();"
}

# 待审建议：matched 为 0 表示新词，否则复用该标签；第七个参数可给出与模型
# 原始建议不同的最终标签，用来展示列表里的「（原 …）」提示。
add_pending() {
	local final_tag="${7:-$4}"
	sql "insert into ai_suggestions
	       (task_id, file_id, category_name, tag_name, tag_value,
	        final_category_name, final_tag_name, final_value, matched_tag_id, review_status)
	     values ($1, $2, '$3', '$4', '$5', '$3', '$final_tag', '$5',
	             $( [ "$6" = 0 ] && echo NULL || echo "$6" ), 'pending');"
}

# 已通过的建议：保留审批链路的样子，便于查看「已审」状态。
add_approved() {
	sql "insert into ai_suggestions
	       (task_id, file_id, category_name, tag_name, tag_value,
	        final_category_name, final_tag_name, final_value,
	        matched_tag_id, approved_tag_id, review_status, reviewed_at)
	     values ($1, $2, '$3', '$4', '$5', '$3', '$4', '$5', $6, $6, 'approved', CURRENT_TIMESTAMP);"
}

seed_for() {
	# $1 文件路径 $2 帧数；按文件写死几条建议，读起来像一次真实识别的结果。
	local fid tid
	fid=$(file_id "$1")
	tid=$(add_task "$fid" done "" "$2")

	case "$1" in
	photos/cat-british.png)
		add_pending "$tid" "$fid" "内容主体" "猫" "英短" "$(tag_id 猫)"
		add_pending "$tid" "$fid" "画面属性" "室内" "" "$(tag_id 室内)"
		add_pending "$tid" "$fid" "画面属性" "逆光" "" 0
		;;
	photos/cat-ragdoll.png)
		add_pending "$tid" "$fid" "内容主体" "猫" "布偶" "$(tag_id 猫)"
		add_pending "$tid" "$fid" "画面属性" "俯拍" "" 0
		add_pending "$tid" "$fid" "内容主体" "毛绒" "" 0
		;;
	photos/dog-husky.png)
		add_pending "$tid" "$fid" "内容主体" "狗" "哈士奇" "$(tag_id 狗)"
		add_pending "$tid" "$fid" "画面属性" "户外" "" "$(tag_id 户外)"
		add_pending "$tid" "$fid" "画面属性" "雪地" "" 0
		;;
	photos/sunset-beach.png)
		add_pending "$tid" "$fid" "内容主体" "风景" "" "$(tag_id 风景)"
		add_pending "$tid" "$fid" "画面属性" "户外" "海边" "$(tag_id 户外)"
		add_pending "$tid" "$fid" "画面属性" "黄昏" "" 0
		;;
	photos/street-night.png)
		add_pending "$tid" "$fid" "画面属性" "夜景" "" "$(tag_id 夜景)"
		add_pending "$tid" "$fid" "画面属性" "霓虹" "" 0 "霓虹灯"
		add_pending "$tid" "$fid" "画面属性" "车流" "" 0
		;;
	videos/cat-playing.mp4)
		add_pending "$tid" "$fid" "内容主体" "猫" "" "$(tag_id 猫)"
		add_pending "$tid" "$fid" "画面属性" "跳跃" "" 0
		;;
	inbox/portrait-window.png)
		add_approved "$tid" "$fid" "内容主体" "人物" "" "$(tag_id 人物)"
		add_pending "$tid" "$fid" "画面属性" "室内" "" "$(tag_id 室内)"
		;;
	esac
}

seed_for photos/cat-british.png 4
seed_for photos/cat-ragdoll.png 5
seed_for photos/dog-husky.png 3
seed_for photos/sunset-beach.png 4
seed_for photos/street-night.png 6
seed_for videos/cat-playing.mp4 8
seed_for inbox/portrait-window.png 3

# 一个失败任务：任务表里的错误态也要有数据可看。
failed_fid=$(file_id "videos/timelapse-city.mp4")
add_task "$failed_fid" failed "抽帧失败: 视频时长过短" 0 > /dev/null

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
