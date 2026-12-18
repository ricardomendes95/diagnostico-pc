package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type cleanTarget struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Default bool   `json:"default"`
	Size    int64  `json:"size"`
	Files   int    `json:"files"`
	paths   func() []string // pastas cujo conteúdo é apagado
	globs   func() []string // arquivos avulsos (padrões)
	before  func()
	after   func()
}

type cleanResult struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Freed   int64  `json:"freed"`
	Deleted int    `json:"deleted"`
	Skipped int    `json:"skipped"`
}

// userProfiles lista as pastas de todos os usuários (C:\Users\*).
func userProfiles() []string {
	root := filepath.Join(os.Getenv("SystemDrive")+`\`, "Users")
	if up := os.Getenv("USERPROFILE"); up != "" {
		root = filepath.Dir(up)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	skip := []string{"public", "default", "default user", "all users", "defaultapppool"}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !slices.Contains(skip, strings.ToLower(e.Name())) {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

func perUser(rel ...string) func() []string {
	return func() []string {
		var out []string
		for _, u := range userProfiles() {
			out = append(out, filepath.Join(append([]string{u}, rel...)...))
		}
		return out
	}
}

func fixedDrives() []string {
	var out []string
	for c := 'C'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		if _, err := os.Stat(d); err == nil {
			out = append(out, d)
		}
	}
	return out
}

func browserCaches() []string {
	var out []string
	chromium := [][]string{
		{"Google", "Chrome", "User Data"},
		{"Microsoft", "Edge", "User Data"},
		{"BraveSoftware", "Brave-Browser", "User Data"},
		{"Opera Software", "Opera Stable"},
	}
	for _, u := range userProfiles() {
		local := filepath.Join(u, "AppData", "Local")
		for _, b := range chromium {
			base := filepath.Join(append([]string{local}, b...)...)
			profiles, _ := filepath.Glob(filepath.Join(base, "*"))
			profiles = append(profiles, base)
			for _, p := range profiles {
				for _, c := range []string{`Cache`, `Code Cache`, `GPUCache`, `Service Worker\CacheStorage`} {
					if d := filepath.Join(p, c); isDir(d) {
						out = append(out, d)
					}
				}
			}
		}
		ff, _ := filepath.Glob(filepath.Join(local, "Mozilla", "Firefox", "Profiles", "*", "cache2"))
		out = append(out, ff...)
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func targets() []*cleanTarget {
	winDir := sysPath()
	return []*cleanTarget{
		{ID: "usertemp", Name: "Temporários dos usuários (%TEMP%)", Desc: `AppData\Local\Temp de todos os usuários`, Default: true,
			paths: perUser("AppData", "Local", "Temp")},
		{ID: "wintemp", Name: "Temporários do Windows (Temp)", Desc: `C:\Windows\Temp`, Default: true,
			paths: func() []string { return []string{filepath.Join(winDir, "Temp")} }},
		{ID: "prefetch", Name: "Prefetch", Desc: `C:\Windows\Prefetch (o Windows recria; o 1º boot pode ficar um pouco mais lento)`, Default: true,
			paths: func() []string { return []string{filepath.Join(winDir, "Prefetch")} }},
		{ID: "wucache", Name: "Cache do Windows Update", Desc: `SoftwareDistribution\Download (atualizações já baixadas)`, Default: true,
			paths:  func() []string { return []string{filepath.Join(winDir, "SoftwareDistribution", "Download")} },
			before: func() { runCmdLine("net stop wuauserv /y & net stop bits /y", 2*time.Minute) },
			after:  func() { runCmdLine("net start bits & net start wuauserv", 2*time.Minute) }},
		{ID: "delivery", Name: "Otimização de Entrega", Desc: "Cache de atualizações compartilhadas", Default: true,
			paths: func() []string {
				return []string{filepath.Join(winDir, "ServiceProfiles", "NetworkService", "AppData", "Local", "Microsoft", "Windows", "DeliveryOptimization", "Cache")}
			},
			before: func() { runCmdLine("net stop dosvc /y", time.Minute) },
			after:  func() { runCmdLine("net start dosvc", time.Minute) }},
		{ID: "wer", Name: "Relatórios de erro do Windows", Desc: "Relatórios de falhas já enviados ou na fila (WER)", Default: true,
			paths: func() []string {
				pd := os.Getenv("ProgramData")
				out := []string{
					filepath.Join(pd, "Microsoft", "Windows", "WER", "ReportArchive"),
					filepath.Join(pd, "Microsoft", "Windows", "WER", "ReportQueue"),
					filepath.Join(pd, "Microsoft", "Windows", "WER", "Temp"),
				}
				return append(out, perUser("AppData", "Local", "Microsoft", "Windows", "WER")()...)
			}},
		{ID: "browsers", Name: "Cache dos navegadores", Desc: "Chrome, Edge, Brave, Opera e Firefox (não apaga senhas, histórico nem logins)", Default: true,
			paths: browserCaches},
		{ID: "recycle", Name: "Lixeira", Desc: "Lixeira de todos os discos e usuários", Default: false,
			paths: func() []string {
				var out []string
				for _, d := range fixedDrives() {
					sids, _ := filepath.Glob(filepath.Join(d, "$Recycle.Bin", "*"))
					out = append(out, sids...)
				}
				return out
			}},
		{ID: "thumbs", Name: "Cache de miniaturas e ícones", Desc: "thumbcache/iconcache do Explorer (alguns ficam em uso até reiniciar)", Default: false,
			globs: func() []string {
				var out []string
				for _, u := range userProfiles() {
					dir := filepath.Join(u, "AppData", "Local", "Microsoft", "Windows", "Explorer")
					a, _ := filepath.Glob(filepath.Join(dir, "thumbcache_*.db"))
					b, _ := filepath.Glob(filepath.Join(dir, "iconcache_*.db"))
					out = append(append(out, a...), b...)
				}
				return out
			}},
		{ID: "dumps", Name: "Despejos de memória (tela azul)", Desc: "Minidump e MEMORY.DMP — apague só depois de concluir o diagnóstico", Default: false,
			paths: func() []string {
				return append([]string{filepath.Join(winDir, "Minidump"), filepath.Join(winDir, "LiveKernelReports")}, perUser("AppData", "Local", "CrashDumps")()...)
			},
			globs: func() []string { return []string{filepath.Join(winDir, "MEMORY.DMP")} }},
	}
}

// protected evita apagar a pasta de trabalho do próprio programa (compara pelo caminho longo).
func protected(p string) bool {
	if workDir == "" {
		return false
	}
	if strings.Contains(p, "~") {
		p = longPath(p)
	}
	c, w := strings.ToLower(p), strings.ToLower(workDir)
	return c == w || strings.HasPrefix(c, w+`\`)
}

// walkTarget percorre os arquivos do alvo; se del=true tenta apagar.
func walkTarget(t *cleanTarget, del bool) (size int64, files, skipped int) {
	handle := func(path string, info fs.FileInfo) {
		if strings.EqualFold(filepath.Base(path), "desktop.ini") || protected(path) {
			return
		}
		sz := info.Size()
		if !del {
			size += sz
			files++
			return
		}
		err := os.Remove(path)
		if err != nil {
			_ = os.Chmod(path, 0o666) // tira o atributo somente-leitura e tenta de novo
			err = os.Remove(path)
		}
		if err != nil {
			skipped++
			return
		}
		size += sz
		files++
	}
	if t.paths != nil {
		for _, root := range t.paths() {
			if !isDir(root) || protected(root) {
				continue
			}
			var dirs []string
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if protected(p) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					if p != root {
						dirs = append(dirs, p)
					}
					return nil
				}
				if info, err := d.Info(); err == nil {
					handle(p, info)
				}
				return nil
			})
			if del {
				for i := len(dirs) - 1; i >= 0; i-- {
					_ = os.Remove(dirs[i]) // só remove se ficou vazia
				}
			}
		}
	}
	if t.globs != nil {
		for _, f := range t.globs() {
			if info, err := os.Lstat(f); err == nil && !info.IsDir() {
				handle(f, info)
			}
		}
	}
	return
}

func cleanScan() []*cleanTarget {
	ts := targets()
	for _, t := range ts {
		t.Size, t.Files, _ = walkTarget(t, false)
	}
	return ts
}

func cleanRun(ids []string) []cleanResult {
	var res []cleanResult
	for _, t := range targets() {
		if !slices.Contains(ids, t.ID) {
			continue
		}
		if t.before != nil {
			t.before()
		}
		freed, n, skipped := walkTarget(t, true)
		if t.after != nil {
			t.after()
		}
		res = append(res, cleanResult{ID: t.ID, Name: t.Name, Freed: freed, Deleted: n, Skipped: skipped})
	}
	return res
}
