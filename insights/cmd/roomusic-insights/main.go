// roomusic-insights 接收匿名实例心跳并公开聚合统计。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/qlqq/roomusic-site/insights/internal/collector"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18110", "HTTP 监听地址")
	data := flag.String("data", "./data", "统计数据目录")
	site := flag.String("site", "", "门户页面目录；留空时根路径跳转到 /stats")
	summary := flag.Bool("summary", false, "读取 -data 指定的数据目录，将完整汇总以缩进 JSON 输出到标准输出后退出")
	flag.Parse()
	if *summary {
		if err := printSummary(*data); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *addr, *data, *site); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func printSummary(dir string) error {
	store, err := collector.Open(dir)
	if err != nil {
		return errors.New("无法打开统计数据")
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(store.Summary(time.Now())); err != nil {
		return errors.New("无法输出统计汇总")
	}
	return nil
}

func run(ctx context.Context, addr, dir, siteDir string) error {
	store, err := collector.Open(dir)
	if err != nil {
		return errors.New("无法打开统计数据")
	}
	var site fs.FS
	if siteDir != "" {
		site = os.DirFS(siteDir)
		if _, err := fs.Stat(site, "index.html"); err != nil {
			return errors.New("门户页面目录里没有 index.html")
		}
	}
	// net/http 的默认错误日志可能包含对端地址。
	srv := &http.Server{Addr: addr, Handler: collector.NewHandler(store, site), ReadTimeout: 10 * time.Second, ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := srv.Shutdown(shutdown); err != nil {
				return errors.New("统计服务关闭超时")
			}
			return nil
		case <-done:
			return errors.New("统计服务监听失败")
		case now := <-ticker.C:
			if err := store.Prune(now); err != nil {
				fmt.Fprintln(os.Stderr, "统计数据清理失败")
			}
		}
	}
}
