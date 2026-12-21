# tagfile

A cross-platform file organization and retrieval CLI tool. Tag files in any directory with configurable categories and search them instantly.

## Installation

```bash
git clone https://github.com/XingfenD/tag_file.git
cd tag_file
make install
```

Or build directly:

```bash
go build -o tagfile.out ./cmd/cli
```

## Quick Start

Initialize a workspace with demo data:

```bash
make demo
```

Then enter the workspace:

```bash
cd temp/demo_workspace
```

## Usage

### 1. Create Categories

Categories group related tags, e.g. "Animal Type", "Scene Content".

```bash
tagfile category add "Animal Type"
tagfile category add "Scene Content"
tagfile category add "File Type"

tagfile category list
```

### 2. Create Tags

Tags belong to a category. Root tag names are globally unique; nested tag names are unique under their parent.

```bash
tagfile tag add "Animal Type" Cat
tagfile tag add "Animal Type" Dog
tagfile tag add "Animal Type" "Golden Retriever" --parent Dog   # create a child tag
tagfile tag add "Scene Content" Playing
tagfile tag add "Scene Content" Outdoor
tagfile tag add "File Type" Video
tagfile tag add "File Type" Image

tagfile tag list                    # list all tags (use --tree for hierarchical view)
tagfile tag list "Animal Type"      # filter by category
```

#### Selecting a tag or category

When a command needs one existing tag or category, a numeric argument or `--parent` matches both the literal name and the decimal ID. Each record counts once. Parent lookup is scoped to the target category. If several records match, the CLI shows a flag for each candidate and makes no changes. New names and values stay literal.

```bash
tagfile tag value list 123              # unique match by name or ID
tagfile tag value list --tag-name 123   # literal name
tagfile tag value list --tag-id 123     # decimal ID
```

All supplied constraints must match the same record. For scripts, use explicit flags such as `--parent-name` / `--parent-id` or `--category-name` / `--category-id`. For `category remove`, the ID flag is `--id`.

### 3. Scan Files

Register files from a directory into the database.

```bash
tagfile file scan .            # scan current directory
tagfile file scan /path/to/dir # scan a specific directory

tagfile file list              # view registered files
```

### 4. Tag Files

```bash
tagfile file tag video1.mp4 Cat
tagfile file tag video1.mp4 Playing
tagfile file tag video1.mp4 Video

tagfile file info video1.mp4        # view file details and tags
tagfile file untag video1.mp4 Playing  # remove a tag
```

### 5. Search Files

Search files by tags with AND/OR/NOT logic.

```bash
# OR search (default): files matching any tag
tagfile search tag Cat Dog

# AND search: files must have all tags
tagfile search tag --and Cat Playing

# NOT search: exclude files with certain tags
tagfile search tag --not Scenery

# Combined: include Dog but exclude Golden Retriever
tagfile search tag Dog --not "Golden Retriever"
```

### 6. Import External Files

Import files from other locations into the current directory.

```bash
tagfile file import /path/to/external/video.mp4
```

### 7. Configuration

```bash
tagfile config list
tagfile config set mykey myvalue
tagfile config get mykey
tagfile config unset mykey
```

## Command Overview

```
tagfile help

  category   Manage categories
    add      Add a category
    remove   Remove a category
    list     List all categories

  tag        Manage tags
    add      Add a tag (--parent to nest under another tag)
    remove   Remove a tag
    update   Update a tag's name, description or parent
    list     List tags
    value    Manage a tag's predefined values (add/remove/list)

  file       Manage files
    scan     Scan directory and register files
    import   Import external files
    list     List registered files
    tag      Tag a file
    untag    Remove a tag from a file
    done     Mark a file's tagging state
    info     View file details
    tags     List a file's tags
    diff     Compare a directory against the index
    group    Manage tag groups (add/remove/list/tag/untag)
    search   Search files by name

  search     Search files by tags
    tag      Tag-based search (--and / --or / --not)
    query    Structured JSON query search

  export     Export the database as SQL

  config     Manage configuration
    set      Set a config value
    get      Get a config value
    list     List all config entries
    unset    Remove a config entry
```

## How It Works

Each directory has its own `.tagfile/tagfile.db` (SQLite). Files are indexed in-place (no moving). External imports are copied into the current directory.

```bash
# In the directory you want to manage
cd ~/my_videos
tagfile category add "Animal Type"
tagfile tag add "Animal Type" Cat
tagfile file scan .
tagfile file tag video.mp4 Cat
tagfile search tag Cat
```

## Development

```bash
make build    # build
make test     # run tests
make demo     # create demo workspace
make clean    # clean up
make install  # install to GOPATH
```

Standard Go tests are also available:

```bash
go test ./internal/service/... -v
```

## Docker

Build and run the WebUI in a container:

```bash
make docker-build
# or
docker build -t tagfile-webui .

docker run -d -p 8088:8088 -v /path/to/files:/data tagfile-webui
```

`/data` is the working directory — the SQLite database is auto-created at `/data/.tagfile/tagfile.db`.

To try the WebUI without any files of your own, build the demo image. It ships the workspace that `make demo` generates, so a fresh container starts with files, tags, AI tasks and pending suggestions:

```bash
make docker-demo
docker run -d -p 8090:8088 tagfile-webui-demo
```
