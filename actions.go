package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type stepResult struct {
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	Output string `json:"output"`
}

type step struct{ label, line string }

func runSteps(steps []step) []stepResult {
	res := make([]stepResult, 0, len(steps))
	for _, s := range steps {
		var out string
		var err error
		if script, ok := strings.CutPrefix(s.line, "ps:"); ok {
			var b []byte
			b, err = runPS(script, 10*time.Minute)
			out = strings.TrimSpace(string(b))
			if err != nil && out == "" {
				out = err.Error()
			}
		} else {
			out, err = runCmdLine(s.line, 10*time.Minute)
		}
		if err != nil && out == "" {
			out = err.Error()
		}
		res = append(res, stepResult{Label: s.label, OK: err == nil, Output: out})
	}
	return res
}

func netFlush(renew bool) []stepResult {
	steps := []step{
		{"Limpar cache de DNS", "ipconfig /flushdns"},
		{"Limpar tabela ARP", "netsh interface ip delete arpcache"},
		{"Limpar cache NetBIOS", "nbtstat -R"},
		{"Atualizar registros NetBIOS", "nbtstat -RR"},
		{"Limpar cache de destinos", "netsh interface ip delete destinationcache"},
	}
	if renew {
		steps = append(steps,
			step{"Liberar endereço IP", "ipconfig /release"},
			step{"Renovar endereço IP", "ipconfig /renew"},
		)
	}
	steps = append(steps, step{"Registrar DNS novamente", "ipconfig /registerdns"})
	return runSteps(steps)
}

func netReset(firewall, adapters bool) []stepResult {
	steps := []step{
		{"Resetar Winsock", "netsh winsock reset"},
		{"Resetar TCP/IP (IPv4)", "netsh int ipv4 reset"},
		{"Resetar TCP/IP (IPv6)", "netsh int ipv6 reset"},
		{"Remover proxy do sistema (WinHTTP)", "netsh winhttp reset proxy"},
		{"Limpar cache de DNS", "ipconfig /flushdns"},
		{"Limpar tabela ARP", "netsh interface ip delete arpcache"},
	}
	if firewall {
		steps = append(steps, step{"Restaurar o Firewall do Windows ao padrão", "netsh advfirewall reset"})
	}
	if adapters {
		steps = append(steps, step{"Reiniciar adaptadores de rede",
			`powershell -NoProfile -Command "Get-NetAdapter -Physical | Restart-NetAdapter -Confirm:$false"`})
	}
	return runSteps(steps)
}

var tools = map[string]string{
	"sfc":        `cmd /k sfc /scannow`,
	"dism":       `cmd /k DISM /Online /Cleanup-Image /RestoreHealth`,
	"chkdsk":     `cmd /k chkdsk C: /scan`,
	"winsxs":     `cmd /k DISM /Online /Cleanup-Image /StartComponentCleanup`,
	"mdsched":    `mdsched.exe`,
	"cleanmgr":   `cleanmgr.exe /d C:`,
	"devmgmt":    `devmgmt.msc`,
	"eventvwr":   `eventvwr.msc`,
	"reliab":     `perfmon /rel`,
	"msinfo":     `msinfo32.exe`,
	"taskmgr":    `taskmgr.exe`,
	"resmon":     `resmon.exe`,
	"services":   `services.msc`,
	"diskmgmt":   `diskmgmt.msc`,
	"ncpa":       `ncpa.cpl`,
	"appwiz":     `appwiz.cpl`,
	"msconfig":   `msconfig.exe`,
	"update":     `ms-settings:windowsupdate`,
	"startup":    `ms-settings:startupapps`,
	"power":      `powercfg.cpl`,
	"printers":   `control printers`,
	"wsreset":    `wsreset.exe`,
	"quickasst":  `ms-quick-assist:`,
	"credman":    `control /name Microsoft.CredentialManager`,
	"defquick":   `powershell -NoExit -NoProfile -Command "Write-Host Atualizando o antivirus...; Update-MpSignature; Write-Host Verificacao rapida...; Start-MpScan -ScanType QuickScan; Get-MpThreatDetection | Format-List; Write-Host Concluido."`,
	"deffull":    `powershell -NoExit -NoProfile -Command "Write-Host Atualizando o antivirus...; Update-MpSignature; Write-Host Verificacao completa (demora)...; Start-MpScan -ScanType FullScan; Get-MpThreatDetection | Format-List; Write-Host Concluido."`,
	"defoffline": `powershell -NoProfile -Command "Start-MpWDOScan"`,
	"olsafe":     `outlook.exe /safe`,
	"olnav":      `outlook.exe /resetnavpane`,
	"olprof":     `outlook.exe /profiles`,
	"winver":     `winver.exe`,
	"slui":       `ms-settings:activation`,
}

func runTool(id string) (any, error) {
	if id == "battery" {
		dir := reportsDir()
		_ = os.MkdirAll(dir, 0o755)
		host, _ := os.Hostname()
		p := filepath.Join(dir, fmt.Sprintf("bateria-%s-%s.html", host, time.Now().Format("2006-01-02")))
		if out, err := runCmdLine(`powercfg /batteryreport /output "`+p+`"`, time.Minute); err != nil {
			return nil, fmt.Errorf("%v: %s", err, out)
		}
		return map[string]string{"path": p}, startVisible(`"` + p + `"`)
	}
	_, embedded := thirdTools[id]
	_, remote := remoteTools[id]
	if embedded || remote {
		return runThirdTool(id)
	}
	line, ok := tools[id]
	if !ok {
		return nil, fmt.Errorf("ferramenta desconhecida: %s", id)
	}
	return map[string]bool{"ok": true}, startVisible(line)
}

var mbps = regexp.MustCompile(`([\d]+[.,]?[\d]*)\s*MB/s`)

// diskTest mede leitura sequencial e aleatória com o WinSAT do próprio Windows.
func diskTest(drive string) (any, error) {
	drive = strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(drive), ":"))
	if len(drive) != 1 || drive[0] < 'A' || drive[0] > 'Z' {
		drive = "C"
	}
	parse := func(out string) *float64 {
		m := mbps.FindAllStringSubmatch(out, -1)
		if len(m) == 0 {
			return nil
		}
		v, err := strconv.ParseFloat(strings.ReplaceAll(m[len(m)-1][1], ",", "."), 64)
		if err != nil {
			return nil
		}
		return &v
	}
	seqOut, err1 := runCmdLine("winsat disk -drive "+drive+" -seq -read", 3*time.Minute)
	ranOut, err2 := runCmdLine("winsat disk -drive "+drive+" -ran -read", 3*time.Minute)
	res := map[string]any{"drive": drive, "seqRead": parse(seqOut), "randRead": parse(ranOut)}
	if err1 != nil && err2 != nil {
		res["error"] = seqOut
	}
	return res, nil
}
