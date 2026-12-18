package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Backup e restauração de drivers (pnputil), na pasta Laudos ao lado do executável.

func driverBackup() ([]stepResult, error) {
	host, _ := os.Hostname()
	dir := filepath.Join(reportsDir(), fmt.Sprintf("Drivers-%s-%s", safeName(host), time.Now().Format("2006-01-02_15-04")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	out, err := runCmdLine(`pnputil /export-driver * "`+dir+`"`, 30*time.Minute)
	n, _ := filepath.Glob(filepath.Join(dir, "*"))
	msg := fmt.Sprintf("%d driver(s) salvos em %s", len(n), dir)
	if err != nil {
		msg = out
	}
	return []stepResult{{Label: "Exportar os drivers de terceiros instalados", OK: err == nil, Output: msg}}, nil
}

type driverBackupInfo struct {
	Name    string `json:"name"`
	Drivers int    `json:"drivers"`
}

func driverBackups() []driverBackupInfo {
	dirs, _ := filepath.Glob(filepath.Join(reportsDir(), "Drivers-*"))
	out := []driverBackupInfo{}
	for _, d := range dirs {
		if !isDir(d) {
			continue
		}
		n, _ := filepath.Glob(filepath.Join(d, "*"))
		out = append(out, driverBackupInfo{filepath.Base(d), len(n)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

func driverRestore(name string) ([]stepResult, error) {
	if name == "" || strings.ContainsAny(name, `\/:`) || !strings.HasPrefix(name, "Drivers-") {
		return nil, fmt.Errorf("backup inválido")
	}
	dir := filepath.Join(reportsDir(), name)
	if !isDir(dir) {
		return nil, fmt.Errorf("backup não encontrado")
	}
	out, err := runCmdLine(`pnputil /add-driver "`+dir+`\*.inf" /subdirs /install`, 60*time.Minute)
	lines := strings.Split(out, "\n")
	if len(lines) > 12 {
		out = strings.Join(lines[len(lines)-12:], "\n")
	}
	// pnputil devolve erro quando algum driver não serve para este hardware, o que é normal.
	ok := err == nil || strings.Contains(strings.ToLower(out), "added") || strings.Contains(strings.ToLower(out), "adicionad")
	return []stepResult{{Label: "Instalar os drivers do backup " + name, OK: ok, Output: out}}, nil
}
