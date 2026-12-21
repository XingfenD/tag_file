# tagfile

跨平台文件整理与检索命令行工具。对指定目录内的文件进行可配置的分类打标，支持快速标签检索。

## 安装

```bash
git clone https://github.com/XingfenD/tag_file.git
cd tag_file
make install
```

或直接编译：

```bash
go build -o tagfile.out ./cmd/cli
```

## 快速开始

```bash
make demo && cd temp/demo_workspace
```

## 使用流程

### 1. 创建分类项

分类项是标签的分组，如"动物类型"、"场景内容"等。名称全局唯一。

```bash
tagfile category add 动物类型
tagfile category add 场景内容
tagfile category list
```

### 2. 创建标签

标签必须归属某个分类项。根标签名全局唯一，嵌套标签名在父标签下唯一。

```bash
tagfile tag add 动物类型 猫
tagfile tag add 动物类型 狗
tagfile tag add 动物类型 金毛 --parent 狗    # 创建子标签
tagfile tag add 场景内容 玩耍
tagfile tag list                    # 列出所有标签（使用 --tree 查看树状结构）
tagfile tag list 动物类型           # 按分类项过滤
```

#### 指定标签或分类项

命令需要定位一个已有标签或分类时，数字位置参数和数字形式的 `--parent` 同时匹配名称与十进制 ID。同一条记录只计一次。父标签只在目标分类内匹配。匹配到多条记录时，CLI 列出候选及对应的定位参数，不写入数据。新建名称和标签值始终按字面处理。

```bash
tagfile tag value list 123              # 按名称或 ID 唯一匹配
tagfile tag value list --tag-name 123   # 只查名为 123 的标签
tagfile tag value list --tag-id 123     # 只查 ID 为 123 的标签
```

传入多个条件时，目标必须同时满足所有条件。脚本中建议显式指定 `--parent-name` / `--parent-id` 或 `--category-name` / `--category-id`。删除分类项时使用 `category remove --id` 指定 ID。

### 3. 扫描文件

```bash
tagfile file scan .            # 扫描当前目录
tagfile file list              # 查看已注册文件
tagfile file info video.mp4    # 查看文件详情
```

### 4. 给文件打标签

```bash
tagfile file tag video.mp4 猫
tagfile file tag video.mp4 玩耍
tagfile file untag video.mp4 猫   # 移除标签
```

### 5. 搜索文件

```bash
# OR 搜索（默认）
tagfile search tag 猫 狗

# AND 搜索
tagfile search tag --and 猫 玩耍

# NOT 搜索（排除）
tagfile search tag --not 风景

# 组合
tagfile search tag 狗 --not 金毛
```

### 6. 导入外部文件

外部文件自动复制到当前目录并注册。

```bash
tagfile file import /path/to/video.mp4
```

### 7. 配置管理

```bash
tagfile config set mykey myvalue
tagfile config get mykey
tagfile config list
tagfile config unset mykey
```

## 命令参考

| 命令 | 说明 |
|---|---|
| `category {add,remove,list}` | 管理分类项 |
| `tag {add,remove,update,list}` | 管理标签（`add --parent` 创建子标签） |
| `tag value {add,remove,list}` | 管理标签的预定义值 |
| `file {scan,import,list,tag,untag,done,info,tags,diff,search}` | 文件管理 |
| `file group {add,remove,list,tag,untag}` | 管理标签组 |
| `search tag <标签> --and/--or/--not` | 标签搜索 |
| `search query [文件]` | 结构化 JSON 查询搜索 |
| `export [文件路径]` | 导出数据库为 SQL |
| `config {set,get,list,unset}` | 配置管理 |
| `completion {bash,zsh,fish,powershell}` | 生成 shell 补全脚本 |

## 工作原理

- 每个目录独立一个 `.tagfile/tagfile.db`（SQLite）
- 文件只索引不移动（外部导入时复制到当前目录）
- 分类项名称全局唯一；根标签名全局唯一，嵌套标签名在父标签下唯一

## 开发

```bash
make build    # 编译
make test     # 运行全部测试
make demo     # 创建演示工作区
make clean    # 清理
```

## Docker

构建并运行 WebUI 容器：

```bash
make docker-build
# 或
docker build -t tagfile-webui .

docker run -d -p 8088:8088 -v /path/to/files:/data tagfile-webui
```

`/data` 为工作目录，SQLite 数据库自动创建于 `/data/.tagfile/tagfile.db`。

想直接看界面而不准备自己的文件，用演示镜像。它内置了 `make demo` 生成的工作区，容器一起来就带着文件、标签、识别任务和待审建议：

```bash
make docker-demo
docker run -d -p 8090:8088 tagfile-webui-demo
```
