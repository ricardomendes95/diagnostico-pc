package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

//go:embed web/dist/index.html
var indexHTML []byte

//go:embed scripts/diag.ps1
var diagPS1 string

//go:embed scripts/nettest.ps1
var netTestPS1 string

//go:embed scripts/sampler.ps1
var samplerPS1 string

//go:embed scripts/sensors.ps1
var sensorsPS1 string

//go:embed scripts/adware.ps1
var adwarePS1 string

//go:embed scripts/sysinfo.ps1
var sysinfoPS1 string

//go:embed scripts/programs.ps1
var programsPS1 string

//go:embed web/icon.png
var iconPNG []byte

var (
	token    string
	hostPort string
	exeDir   string
	workDir  string
	admin    bool
	lastPing atomic.Int64
	byeAt    atomic.Int64
	uiPID    int    // processo do navegador que mostra a interface (não é fechado na limpeza)
	uiExe    string // executável desse navegador
)

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdmin = shell32.NewProc("IsUserAnAdmin")
	procShellExecute  = shell32.NewProc("ShellExecuteW")
)

func isAdmin() bool {
	r, _, _ := procIsUserAnAdmin.Call()
	return r != 0
}

// relaunchElevated reabre o próprio executável pedindo elevação (UAC).
// Retorna true se o processo elevado foi iniciado.
func relaunchElevated() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	args := strings.Join(os.Args[1:], " ")
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(args)
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	r, _, _ := procShellExecute.Call(0,
		uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)), uintptr(unsafe.Pointer(dir)), 1)
	return r > 32
}

// longPath converte caminhos 8.3 (ex.: C:\Users\COORDE~1) para o nome completo.
func longPath(p string) string {
	in, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, 1024)
	n, err := syscall.GetLongPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return p
	}
	return syscall.UTF16ToString(buf[:n])
}

// ensureWorkDir recria a pasta de trabalho se ela tiver sido apagada.
func ensureWorkDir() string {
	_ = os.MkdirAll(workDir, 0o755)
	return workDir
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// findBrowser procura um navegador moderno que aceite o modo janela de aplicativo (--app).
func findBrowser() string {
	cands := [][]string{
		{"Microsoft", "Edge", "Application", "msedge.exe"},
		{"Google", "Chrome", "Application", "chrome.exe"},
		{"BraveSoftware", "Brave-Browser", "Application", "brave.exe"},
		{"Chromium", "Application", "chrome.exe"},
	}
	for _, c := range cands {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			p := filepath.Join(append([]string{os.Getenv(env)}, c...)...)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

func findFirefox() string {
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		p := filepath.Join(os.Getenv(env), "Mozilla Firefox", "firefox.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func openUI(url string) {
	if b := findBrowser(); b != "" {
		c := exec.Command(b,
			"--app="+url,
			"--user-data-dir="+filepath.Join(workDir, "browser"),
			"--no-first-run", "--no-default-browser-check",
			"--window-size=1280,880")
		if c.Start() == nil {
			uiPID, uiExe = c.Process.Pid, filepath.Base(b)
			return
		}
	}
	if ff := findFirefox(); ff != "" {
		if exec.Command(ff, "-new-window", url).Start() == nil {
			uiExe = "firefox.exe"
			return
		}
	}
	_ = hiddenCmd("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// watchdog encerra o programa quando a janela é fechada (sem pings).
func watchdog(noBrowser bool) {
	start := time.Now()
	for range time.Tick(2 * time.Second) {
		now := time.Now().UnixMilli()
		lp := lastPing.Load()
		if b := byeAt.Load(); b > 0 && now-b > 6000 && lp < b {
			exit()
		}
		if lp == 0 {
			if !noBrowser && time.Since(start) > 3*time.Minute {
				exit()
			}
			continue
		}
		if now-lp > 4*60*1000 {
			exit()
		}
	}
}

func exit() {
	_ = os.RemoveAll(workDir)
	os.Exit(0)
}

func main() {
	noElevate := flag.Bool("no-elevate", false, "não pedir elevação de administrador")
	noBrowser := flag.Bool("no-browser", false, "não abrir a janela (modo de teste)")
	port := flag.Int("port", 0, "porta local (0 = aleatória)")
	fixedToken := flag.String("token", "", "token fixo (modo de teste)")
	flag.Parse()

	admin = isAdmin()
	if !admin && !*noElevate {
		if relaunchElevated() {
			return
		}
	}

	exe, _ := os.Executable()
	exeDir = filepath.Dir(exe)
	var err error
	workDir, err = os.MkdirTemp(longPath(os.TempDir()), "diagpc-")
	if err != nil {
		workDir = filepath.Join(exeDir, ".diagpc-tmp")
		_ = os.MkdirAll(workDir, 0o755)
	}
	workDir = longPath(workDir)

	token = randHex(16)
	if *fixedToken != "" {
		token = *fixedToken
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		os.Exit(1)
	}
	hostPort = ln.Addr().String()
	url := fmt.Sprintf("http://%s/?t=%s", hostPort, token)

	go findLHMDir()
	go watchdog(*noBrowser)
	if !*noBrowser {
		openUI(url)
	}
	_ = http.Serve(ln, routes())
	exit()
}
