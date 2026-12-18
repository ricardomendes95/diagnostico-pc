package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Ferramentas de terceiros com licença que permite redistribuição, embutidas no executável (as
// demais são baixadas sob demanda, ver download.go). São extraídas para a pasta temporária
// de trabalho na primeira vez que forem abertas e somem quando o programa fecha.

//go:embed bundle/tools
var toolsFS embed.FS

type thirdTool struct {
	file string // arquivo em bundle/tools
	exe  string // executável dentro do zip (vazio quando file já é o .exe)
	args string
}

var thirdTools = map[string]thirdTool{
	"bluescreenview": {file: "bluescreenview.zip", exe: "BlueScreenView.exe"},
	"windirstat":     {file: "windirstat.zip", exe: "x64/WinDirStat.exe"},
	"lhmgui":         {file: "lhm-gui.zip", exe: "LibreHardwareMonitor.exe"},
}

var extractMu sync.Mutex

// extractTool devolve o caminho do executável da ferramenta, extraindo-a se preciso.
func extractTool(id string) (string, error) {
	t, ok := thirdTools[id]
	if !ok {
		return "", fmt.Errorf("ferramenta desconhecida: %s", id)
	}
	extractMu.Lock()
	defer extractMu.Unlock()
	dir := filepath.Join(ensureWorkDir(), "tools", id)
	if t.exe == "" {
		p := filepath.Join(dir, t.file)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		b, err := toolsFS.ReadFile("bundle/tools/" + t.file)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		return p, os.WriteFile(p, b, 0o755)
	}
	exe := filepath.Join(dir, filepath.FromSlash(t.exe))
	if _, err := os.Stat(exe); err == nil {
		return exe, nil
	}
	b, err := toolsFS.ReadFile("bundle/tools/" + t.file)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		dst := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dst, dir+string(filepath.Separator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dst, 0o755)
			continue
		}
		if err := writeZipFile(f, dst); err != nil {
			return "", err
		}
	}
	return exe, nil
}

func writeZipFile(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func runThirdTool(id string) (any, error) {
	if rt, ok := remoteTools[id]; ok {
		if rt.page != "" {
			return map[string]string{"page": rt.page, "name": rt.name}, startVisible(`"` + rt.page + `"`)
		}
		exe, err := fetchRemote(id, rt)
		if err != nil {
			return nil, err
		}
		line := `"` + exe + `"`
		if rt.args != "" {
			line += " " + rt.args
		}
		return map[string]bool{"ok": true}, startVisible(line)
	}
	exe, err := extractTool(id)
	if err != nil {
		return nil, err
	}
	line := `"` + exe + `"`
	if a := thirdTools[id].args; a != "" {
		line += " " + a
	}
	return map[string]bool{"ok": true}, startVisible(line)
}
