package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(iconPNG)
	})
	api := func(path string, h func(r *http.Request) (any, error)) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Token") != token {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			res, err := h(r)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			if raw, ok := res.(json.RawMessage); ok {
				_, _ = w.Write(raw)
				return
			}
			_ = json.NewEncoder(w).Encode(res)
		})
	}

	// Encerramento: o navegador avisa quando a janela fecha (sendBeacon não envia cabeçalhos).
	mux.HandleFunc("POST /api/bye", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == token {
			byeAt.Store(time.Now().UnixMilli())
		}
	})

	api("/api/ping", func(r *http.Request) (any, error) {
		lastPing.Store(time.Now().UnixMilli())
		return map[string]bool{"ok": true}, nil
	})
	api("/api/info", func(r *http.Request) (any, error) {
		host, _ := os.Hostname()
		return map[string]any{"admin": admin, "computer": host, "reportsDir": reportsDir(), "interruptedPowerTest": interruptedPowerTest(), "lhm": lhmStatus()}, nil
	})
	api("/api/diag", func(r *http.Request) (any, error) {
		out, err := runPS(psPrelude()+sensorsPS1+"\n"+programsPS1+"\n"+diagPS1, 4*time.Minute)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(out), nil
	})
	api("/api/disktest", func(r *http.Request) (any, error) {
		var in struct{ Drive string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return diskTest(in.Drive)
	})
	api("/api/clean/scan", func(r *http.Request) (any, error) { return cleanScan(), nil })
	api("/api/clean/run", func(r *http.Request) (any, error) {
		var in struct{ IDs []string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return cleanRun(in.IDs), nil
	})
	api("/api/net/test", func(r *http.Request) (any, error) {
		out, err := runPS(netTestPS1, 2*time.Minute)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(out), nil
	})
	api("/api/net/flush", func(r *http.Request) (any, error) {
		var in struct{ Renew bool }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return netFlush(in.Renew), nil
	})
	api("/api/net/reset", func(r *http.Request) (any, error) {
		var in struct{ Firewall, Adapters bool }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return netReset(in.Firewall, in.Adapters), nil
	})
	api("/api/fix", func(r *http.Request) (any, error) {
		var in struct{ ID string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return runFix(in.ID)
	})
	api("/api/notif/clean", func(r *http.Request) (any, error) {
		var in struct{ Block bool }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return notifClean(in.Block), nil
	})
	api("/api/adw/scan", func(r *http.Request) (any, error) { return adwScan() })
	api("/api/adw/clean", func(r *http.Request) (any, error) {
		var in struct {
			IDs     []string
			Restore bool
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		return adwClean(in.IDs, in.Restore)
	})
	api("/api/sysinfo", func(r *http.Request) (any, error) {
		var in struct{ Part string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Part == "bsod" {
			return bsodList(), nil
		}
		out, err := runPS("$Part = '"+regexp.MustCompile(`[^a-z]`).ReplaceAllString(in.Part, "")+"'\n"+programsPS1+"\n"+sysinfoPS1, 3*time.Minute)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(out), nil
	})
	api("/api/defender/status", func(r *http.Request) (any, error) {
		// Se não dá para verificar, tratamos como coberto para o painel não aparecer.
		excluded, err := defenderExcluded()
		if err != nil {
			excluded = true
		}
		return map[string]any{"excluded": excluded, "exe": defenderExePath(), "command": defenderManualCommand()}, nil
	})
	api("/api/defender/add", func(r *http.Request) (any, error) {
		if err := requestDefenderExclusion(); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	})
	api("/api/drivers/backup", func(r *http.Request) (any, error) { return driverBackup() })
	api("/api/drivers/list", func(r *http.Request) (any, error) { return driverBackups(), nil })
	api("/api/drivers/restore", func(r *http.Request) (any, error) {
		var in struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return driverRestore(in.Name)
	})
	api("/api/tool", func(r *http.Request) (any, error) {
		var in struct{ ID string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return runTool(in.ID)
	})
	api("/api/job/start", func(r *http.Request) (any, error) {
		var in struct{ Type, Mode string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		j, err := startJob(in.Type, in.Mode)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": j.ID}, nil
	})
	api("/api/job/status", func(r *http.Request) (any, error) {
		var in struct{ ID string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return jobStatus(in.ID)
	})
	api("/api/job/cancel", func(r *http.Request) (any, error) {
		cancelJob()
		return map[string]bool{"ok": true}, nil
	})
	api("/api/power/clear", func(r *http.Request) (any, error) {
		clearPowerMarker()
		return map[string]bool{"ok": true}, nil
	})
	api("/api/prereq", func(r *http.Request) (any, error) {
		var in struct{ ID string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		return map[string]bool{"ok": true}, installPrereq(in.ID)
	})
	api("/api/reboot", func(r *http.Request) (any, error) {
		_, err := runCmdLine("shutdown /r /t 10", 10*time.Second)
		return map[string]bool{"ok": err == nil}, err
	})
	api("/api/report/save", func(r *http.Request) (any, error) {
		var in struct{ Name, HTML string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		dir := reportsDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		p := filepath.Join(dir, safeName(in.Name)+".html")
		if err := os.WriteFile(p, []byte(in.HTML), 0o644); err != nil {
			return nil, err
		}
		return map[string]string{"path": p}, nil
	})
	api("/api/report/open", func(r *http.Request) (any, error) {
		dir := reportsDir()
		_ = os.MkdirAll(dir, 0o755)
		return map[string]bool{"ok": true}, hiddenCmd("explorer.exe", dir).Start()
	})

	// Proteção contra DNS rebinding: só aceita o host exato do servidor.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != hostPort {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var unsafeChars = regexp.MustCompile(`[^\pL\pN ._-]+`)

func safeName(s string) string {
	s = strings.TrimSpace(unsafeChars.ReplaceAllString(s, "_"))
	if s == "" {
		s = "laudo-" + time.Now().Format("20060102-150405")
	}
	return s
}

// reportsDir: pasta "Laudos" ao lado do executável (pendrive); se não der para gravar, na Área de Trabalho.
func reportsDir() string {
	dir := filepath.Join(exeDir, "Laudos")
	if err := os.MkdirAll(dir, 0o755); err == nil {
		test := filepath.Join(dir, ".w")
		if os.WriteFile(test, nil, 0o644) == nil {
			os.Remove(test)
			return dir
		}
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "Desktop", "Laudos")
}
