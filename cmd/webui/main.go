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

// partialTemplates is every file under templates/partials; main.go and the
// template tests both read it, so a new partial needs no second registration.
var partialTemplates = globPartials()

func globPartials() []string {
	files, err := fs.Glob(templateFS, "templates/partials/*.html")
	if err != nil || len(files) == 0 {
		panic(fmt.Sprintf("no partial templates: %v", err))
	}
	return files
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
		db, err := bootstrap.InitDBAt(dbPath)
		if err != nil {
			return err
		}

		base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
		if err != nil {
			return err
		}

		pages := make(map[string]*template.Template)
		for _, page := range handlers.Pages {
			if _, done := pages[page.Name]; done {
				continue
			}
			files := append([]string{"templates/" + page.Name + ".html"}, partialTemplates...)
			clone, cloneErr := base.Clone()
			if cloneErr != nil {
				return fmt.Errorf("clone base for %s: %w", page.Name, cloneErr)
			}
			tmpl, err := clone.ParseFS(templateFS, files...)
			if err != nil {
				return fmt.Errorf("parse %s: %w", page.Name, err)
			}
			pages[page.Name] = tmpl
		}

		a := app.New(db, app.WithWorkspace(root, metaDir))
		a.Boot(bootstrap.LedgerPathAt(dbPath))
		cs, ts, fSvc, ss, cfs, es, aiService := a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI

		s := handlers.NewServer(pages)
		s.CoreVersion = coreConst.CoreVersion
		s.WebuiVersion = webuiConst.WebuiVersion

		rt := api.NewRouter(cs, ts, fSvc, ss, cfs, es, aiService)

		gin.SetMode(gin.ReleaseMode)
		r := gin.New()
		r.Use(gin.Logger(), gin.Recovery())

		staticSub, err := fs.Sub(staticFS, "static")
		if err != nil {
			return fmt.Errorf("静态资源缺失: %w", err)
		}
		r.StaticFS("/static", http.FS(staticSub))

		s.RegisterRoutes(r)

		apiGroup := r.Group("/api")
		rt.RegisterRoutes(apiGroup)

		// The worker starts before the listener takes a request and stops after
		// it closes: the restart sweep must not race the first HTTP enqueue, and
		// shutdown must not leave a task claimable behind it.
		aiService.StartWorker()

		ln, err := net.Listen("tcp", addr)
		if err != nil {
			aiService.StopWorker()
			return err
		}
		if strings.HasPrefix(addr, ":") {
			fmt.Printf("TagFile Web UI 已启动: http://localhost%s\n", addr)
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
