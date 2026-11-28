// Dopler — installer builder.
// Copyright (C) 2026 Dopler contributors
// SPDX-License-Identifier: GPL-3.0-or-later WITH Dopler-packaged-program-exception
// See LICENSE and LICENSE-EXCEPTION.md.

// Command gui (built as "dopler-gui") is the graphical client. It serves a
// small local web UI on 127.0.0.1 and opens it in the default browser, so it
// needs no cgo and cross-compiles to every target OS.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/mefoxdev/dopler-installer/internal/core"
	_ "github.com/mefoxdev/dopler-installer/internal/linux"
	_ "github.com/mefoxdev/dopler-installer/internal/macos"
	_ "github.com/mefoxdev/dopler-installer/internal/windows"
)

//go:embed index.html
var assets embed.FS

type packReq struct {
	Manifest string `json:"manifest"` // path to dopler.json
	Out      string `json:"out"`
}

func main() {
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	flag.Parse()

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(assets))
	mux.HandleFunc("/api/platforms", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, core.Platforms())
	})
	mux.HandleFunc("/api/example", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, core.Example())
	})
	mux.HandleFunc("/api/pack", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var req packReq
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		m, err := core.Load(req.Manifest)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		out := req.Out
		if out == "" {
			out = "out"
		}
		paths, err := core.Build(m, filepath.Dir(req.Manifest), out)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "written": paths})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"written": paths})
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Println("Dopler GUI:", url)
	if !*noOpen {
		openBrowser(url)
	}
	log.Fatal(http.Serve(ln, guardHost(mux, ln.Addr().String())))
}

// guardHost rejects requests whose Host header is not our loopback address
// (DNS-rebinding protection) and cross-origin POSTs.
func guardHost(next http.Handler, host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "open the URL above in your browser:", err)
	}
}
