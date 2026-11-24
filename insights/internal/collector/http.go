package collector

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"net/netip"
	"path"
	"sync"
	"time"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

// 每个地址最多持有 30 枚令牌，每枚消耗一小时后归还。
// 按消耗顺序循环使用，保证任意连续一小时内最多放行 30 次。
type bucket struct {
	available [30]time.Time
	next      int
	expires   time.Time
}

type limiter struct {
	mu        sync.Mutex
	clients   map[netip.Prefix]*bucket
	nextSweep time.Time
}

func (l *limiter) allow(addr netip.Addr, now time.Time) bool {
	ip := addr.Unmap()
	bits := 32
	if ip.Is6() {
		bits = 64
	}
	key := netip.PrefixFrom(ip, bits).Masked()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.nextSweep) {
		for k, b := range l.clients {
			if !now.Before(b.expires) {
				delete(l.clients, k)
			}
		}
		l.nextSweep = now.Add(time.Hour)
	}
	b := l.clients[key]
	if b == nil {
		b = &bucket{}
		l.clients[key] = b
	}
	if now.Before(b.available[b.next]) {
		return false
	}
	b.expires = now.Add(time.Hour)
	b.available[b.next] = b.expires
	b.next = (b.next + 1) % len(b.available)
	return true
}

// NewHandler 返回统计端的路由。site 是门户页面目录（index.html、logo.svg、fonts/*.woff2）；
// 为 nil 时根路径跳转到 /stats。
func NewHandler(store *Store, site fs.FS) http.Handler {
	limit := limiter{clients: make(map[netip.Prefix]*bucket)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		// 优先按 X-Real-IP 中合法且不带 zone 的 IP 限速，否则按 TCP 对端地址限速。
		addr, err := netip.ParseAddr(r.Header.Get("X-Real-IP"))
		if err != nil || addr.Zone() != "" {
			peer, err := netip.ParseAddrPort(r.RemoteAddr)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			addr = peer.Addr()
		}
		if !limit.allow(addr, time.Now()) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		p, err := heartbeat.Decode(http.MaxBytesReader(w, r.Body, heartbeat.MaxBytes))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := store.put(p, time.Now()); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/v1/summary", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Public(store.Summary(time.Now())))
	})
	if site == nil {
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/stats", http.StatusFound)
		})
	} else {
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, site, "index.html")
		})
		mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, site, "logo.svg")
		})
		// 只提供字体文件，不列目录，也不暴露 fonts/ 下的脚本与说明。
		mux.HandleFunc("GET /fonts/{name}", func(w http.ResponseWriter, r *http.Request) {
			name := r.PathValue("name")
			if path.Ext(name) != ".woff2" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.ServeFileFS(w, r, site, "fonts/"+name)
		})
	}
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		// 先渲染到缓冲区，模板出错时返回 500，而不是半截页面。
		var page bytes.Buffer
		if err := summaryPage.Execute(&page, newPageView(Public(store.Summary(time.Now())))); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = page.WriteTo(w)
	})
	return mux
}
