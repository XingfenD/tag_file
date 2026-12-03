package main

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/XingfenD/tag_file/cmd/webui/api"
	webuiConst "github.com/XingfenD/tag_file/cmd/webui/constant"
	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/bootstrap"
	coreConst "github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/pkg/storage"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

//go:embed templates
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

var (
	source string
	addr   string
)

// partialTemplates 是页面渲染共用的 partial 清单：main.go 与测试都读这一份，
// 新增 partial 只改这里，两边不会各说各话。
var partialTemplates = []string{
	"templates/partials/icons.html",
	"templates/partials/icon.html",
	"templates/partials/empty.html",
	"templates/partials/config_group.html",
	"templates/partials/collapse_head.html",
	"templates/partials/config_field.html",
	"templates/partials/tag_search.html",
	"templates/partials/select_menu.html",
	"templates/partials/search_form.html",
	"templates/partials/pager.html",
	"templates/partials/sort_field.html",
	"templates/partials/inline_edit.html",
	"templates/partials/section_nav.html",
	"templates/partials/scan_import.html",
}

var rootCmd = &cobra.Command{
	Use:   "tagfile-webui",
	Short: "TagFile Web UI",
	Long:  "TagFile Web UI - A web interface for managing file tags",
	RunE: func(cmd *cobra.Command, args []string) error {
		root := source
		if root == "" {
			root = "."
		}
		root, err := filepath.Abs(root)
		if err != nil {
			return fmt.Errorf("无法解析工作目录: %w", err)
		}
		if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
			return fmt.Errorf("工作目录不可用: %s", root)
		}

		metaDir := filepath.Join(root, ".tagfile")
		dbPath := filepath.Join(metaDir, "tagfile.db")
		if err := bootstrap.InitDBAt(dbPath); err != nil {
			return err
		}

		base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
		if err != nil {
			return err
		}

		pages := make(map[string]*template.Template)
		for _, page := range handlers.Pages {
			files := append([]string{"templates/" + page.Name + ".html"}, partialTemplates...)
			tmpl, err := template.Must(base.Clone()).ParseFS(templateFS, files...)
			if err != nil {
				return fmt.Errorf("parse %s: %w", page.Name, err)
			}
			pages[page.Name] = tmpl
		}

		a := app.New(storage.GetDB(), app.WithWorkspace(root, metaDir))
		a.Boot(bootstrap.LedgerPathAt(dbPath))
		cs, ts, fSvc, ss, cfs, es, aiService := a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI

		s := handlers.NewServer(pages)
		s.CoreVersion = coreConst.CoreVersion
		s.WebuiVersion = webuiConst.WebuiVersion

		rt := api.NewRouter(cs, ts, fSvc, ss, cfs, es, aiService)

		gin.SetMode(gin.ReleaseMode)
		r := gin.New()
		r.Use(gin.Logger(), gin.Recovery())

		staticSub, _ := fs.Sub(staticFS, "static")
		r.StaticFS("/static", http.FS(staticSub))

		s.RegisterRoutes(r)

		apiGroup := r.Group("/api")
		rt.RegisterRoutes(apiGroup)

		// The worker starts after the database is open and before the listener
		// takes a single request: StartWorker's restart sweep is the one thing
		// that must not race with an enqueue claiming a task, and only the first
		// claim can happen over HTTP. Exactly one StartWorker per Service is the
		// contract (see internal/service/ai/worker.go).
		//
		// SIGINT/SIGTERM close the listener first and stop the worker second, so
		// no new task can be claimed while the worker winds down. A killed
		// process still leaves its running row for the next start's sweep to mark
		// 重启中断, which is the recovery the worker is built around.
		aiService.StartWorker()

		ln, err := net.Listen("tcp", addr)
		if err != nil {
			aiService.StopWorker()
			return err
		}
		if strings.HasPrefix(addr, ":") {
			if strings.HasPrefix(addr, ":") {
				fmt.Printf("TagFile Web UI 已启动: http://localhost%s\n", addr)
			} else {
				fmt.Printf("TagFile Web UI 已启动: http://%s\n", addr)
			}
		} else {
			fmt.Printf("TagFile Web UI 已启动: http://%s\n", addr)
		}

		ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stopSignals()
		return serve(ctx, ln, r, aiService.StopWorker)
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(&source, "source", "", "工作目录（默认当前目录）")
	rootCmd.PersistentFlags().StringVar(&addr, "addr", ":8088", "监听地址")
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
