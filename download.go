package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Ferramentas e instaladores de terceiros que NÃO são redistribuídos junto com o programa
// (licença proprietária ou sem permissão de redistribuição). Elas são baixadas das fontes
// oficiais na primeira vez que forem usadas e ficam em cache em %LOCALAPPDATA%\DiagnosticoPC\tools.

type remoteTool struct {
	name   string // nome para mensagens
	url    string
	sha256 string // vazio quando a fonte oficial publica sempre a versão mais nova
	zipped bool
	exe    string // executável dentro do zip (ou nome do arquivo salvo, quando não é zip)
	args   string
	page   string // sem link direto estável: só abre a página oficial
}

var remoteTools = map[string]remoteTool{
	"autoruns":   {name: "Autoruns (Sysinternals)", url: "https://live.sysinternals.com/autoruns64.exe", exe: "autoruns64.exe", args: "-accepteula"},
	"procexp":    {name: "Process Explorer (Sysinternals)", url: "https://live.sysinternals.com/procexp64.exe", exe: "procexp64.exe", args: "-accepteula"},
	"tcpview":    {name: "TCPView (Sysinternals)", url: "https://live.sysinternals.com/tcpview64.exe", exe: "tcpview64.exe", args: "-accepteula"},
	"adwcleaner": {name: "Malwarebytes AdwCleaner", url: "https://adwcleaner.malwarebytes.com/adwcleaner?channel=release", exe: "adwcleaner.exe"},
	"bcu": {name: "Bulk Crap Uninstaller", zipped: true, exe: "BCUninstaller.exe",
		url:    "https://github.com/Klocman/Bulk-Crap-Uninstaller/releases/download/v6.2/BCUninstaller_6.2.0_portable.zip",
		sha256: "93f6c3543fdffa02159967decfb887e035b3904a7d9087f3e5d806bbf06c7b78"},
	"cpuz": {name: "CPU-Z", page: "https://www.cpuid.com/softwares/cpu-z.html"},
}

// Instaladores de requisitos dos sensores, também baixados sob demanda.
var remotePrereqs = map[string]remoteTool{
	"dotnet": {name: ".NET Framework 4.8", exe: "ndp48-x86-x64-allos-enu.exe", args: " /passive /norestart",
		url:    "https://go.microsoft.com/fwlink/?linkid=2088631",
		sha256: "0a3a390c47e639d0f7fc65b21195fee6b7f65b066f80f70c60fab191d14b7e40"},
	"pawnio": {name: "driver PawnIO", exe: "PawnIO_setup.exe",
		url:    "https://github.com/namazso/PawnIO.Setup/releases/download/2.2.0/PawnIO_setup.exe",
		sha256: "1f519a22e47187f70a1379a48ca604981c4fcf694f4e65b734aaa74a9fba3032"},
}

var (
	dlLocks    sync.Map // id -> *sync.Mutex
	dlClient   = &http.Client{Timeout: 20 * time.Minute}
	errOffline = errors.New("sem conexão com a internet")
)

func toolCacheDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if h, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(h, "AppData", "Local")
		} else {
			base = os.TempDir()
		}
	}
	return filepath.Join(base, "DiagnosticoPC", "tools")
}

func friendlyNetErr(t remoteTool, err error) error {
	var ne net.Error
	var de *net.DNSError
	if errors.Is(err, errOffline) || errors.As(err, &de) || (errors.As(err, &ne) && ne.Timeout()) || strings.Contains(err.Error(), "dial tcp") {
		return fmt.Errorf("Sem conexão com a internet: não foi possível baixar %s. Conecte-se e tente de novo.", t.name)
	}
	return fmt.Errorf("Não foi possível baixar %s: %v", t.name, err)
}

// fetchRemote devolve o caminho do executável em cache, baixando-o se preciso.
func fetchRemote(id string, t remoteTool) (string, error) {
	mu, _ := dlLocks.LoadOrStore(id, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	dir := filepath.Join(toolCacheDir(), id)
	exe := filepath.Join(dir, filepath.FromSlash(t.exe))
	if st, err := os.Stat(exe); err == nil && st.Size() > 0 {
		return exe, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	part := filepath.Join(dir, "download.part")
	defer os.Remove(part)
	if err := downloadTo(t, part); err != nil {
		return "", friendlyNetErr(t, err)
	}
	if !t.zipped {
		return exe, os.Rename(part, exe)
	}
	zr, err := zip.OpenReader(part)
	if err != nil {
		return "", fmt.Errorf("arquivo baixado de %s está inválido: %v", t.name, err)
	}
	defer zr.Close()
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
	if _, err := os.Stat(exe); err != nil {
		return "", fmt.Errorf("%s não foi encontrado no pacote baixado", t.exe)
	}
	return exe, nil
}

func downloadTo(t remoteTool, dst string) error {
	resp, err := dlClient.Get(t.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("o servidor respondeu HTTP %d", resp.StatusCode)
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), resp.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if t.sha256 != "" && hex.EncodeToString(h.Sum(nil)) != t.sha256 {
		return errors.New("o arquivo baixado não confere com o SHA-256 esperado")
	}
	return nil
}
