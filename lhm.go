package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sensores via biblioteca do LibreHardwareMonitor (LibreHardwareMonitorLib.dll), embutida no executável.
// As DLLs são extraídas para a pasta temporária de trabalho na primeira leitura de sensores e
// carregadas direto pelos scripts PowerShell; a janela do LibreHardwareMonitor não é aberta.
// O instalador do driver PawnIO também vai embutido. O .NET Framework 4.8 já vem no Windows 10 1903+
// e no Windows 11; nas versões antigas ele é instalado a partir de "Requisitos\" (se existir) ou
// baixado da Microsoft.

//go:embed bundle/lhm/*.dll
var lhmFS embed.FS

//go:embed bundle/PawnIO_setup.exe
var pawnioSetup []byte

//go:embed bundle/ndp48-x86-x64-allos-enu.exe
var dotnetSetup []byte

var (
	lhmOnce sync.Once
	lhmDir  string
)

// findLHMDir extrai a biblioteca embutida (uma vez) e devolve a pasta onde ela está.
func findLHMDir() string {
	lhmOnce.Do(func() {
		dir := filepath.Join(ensureWorkDir(), "lhm")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		entries, err := lhmFS.ReadDir("bundle/lhm")
		if err != nil {
			return
		}
		for _, e := range entries {
			b, err := lhmFS.ReadFile("bundle/lhm/" + e.Name())
			if err != nil || os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644) != nil {
				return
			}
		}
		lhmDir = dir
	})
	return lhmDir
}

// psPrelude define variáveis usadas pelo módulo de sensores.
func psPrelude() string {
	return "$LhmDir = '" + strings.ReplaceAll(findLHMDir(), "'", "''") + "'\n"
}

var releaseRe = regexp.MustCompile(`(?i)Release\s+REG_DWORD\s+0x([0-9a-f]+)`)

func dotnetRelease() int {
	out, _ := runCmdLine(`reg query "HKLM\SOFTWARE\Microsoft\NET Framework Setup\NDP\v4\Full" /v Release`, 15*time.Second)
	if m := releaseRe.FindStringSubmatch(out); m != nil {
		v, _ := strconv.ParseInt(m[1], 16, 64)
		return int(v)
	}
	return 0
}

func pawnIOInstalled() bool {
	_, err := runCmdLine(`reg query "HKLM\SYSTEM\CurrentControlSet\Services\PawnIO"`, 15*time.Second)
	return err == nil
}

const (
	netInstaller    = "ndp48-x86-x64-allos-enu.exe"
	pawnioInstaller = "PawnIO_setup.exe"
)

func lhmStatus() map[string]any {
	rel := dotnetRelease()
	return map[string]any{
		"path":            findLHMDir(),
		"dotnetRelease":   rel,
		"dotnetOk":        rel >= 461808, // .NET Framework 4.7.2 ou mais novo
		"pawnio":          pawnIOInstalled(),
		"netInstaller":    true, // embutido
		"pawnioInstaller": true, // embutido
	}
}

// installPrereq extrai o instalador embutido e abre numa janela visível.
func installPrereq(id string) error {
	var name string
	var data []byte
	args := ""
	switch id {
	case "dotnet":
		name, data, args = netInstaller, dotnetSetup, " /passive /norestart"
	case "pawnio":
		name, data = pawnioInstaller, pawnioSetup
	default:
		return fmt.Errorf("requisito desconhecido")
	}
	p := filepath.Join(ensureWorkDir(), name)
	if err := os.WriteFile(p, data, 0o755); err != nil {
		return err
	}
	return startVisible(`"` + p + `"` + args)
}
