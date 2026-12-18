package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Varredura de adware no estilo do AdwCleaner: o PowerShell (adware.ps1) cobre registro, tarefas,
// inicialização, atalhos, proxy, hosts, WMI, Defender e programas; o Go cobre os perfis dos
// navegadores (extensões e notificações). A limpeza só age sobre itens da última varredura.

type adwItem struct {
	ID     string `json:"id"`
	Cat    string `json:"cat"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Sel    bool   `json:"sel"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Extra  string `json:"extra"`
}

type adwScanResult struct {
	Domain bool       `json:"domain"`
	Items  []*adwItem `json:"items"`
}

var (
	adwMu   sync.Mutex
	adwLast map[string]*adwItem
)

func itemID(parts ...string) string {
	h := sha1.Sum([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:6])
}

func adwPrelude(mode, items, qdir string) string {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	return "$Mode = " + q(mode) + "\n$ItemsFile = " + q(items) + "\n$QDir = " + q(qdir) + "\n"
}

func adwScan() (*adwScanResult, error) {
	out, err := runPS(adwPrelude("scan", "", "")+adwarePS1, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	var res adwScanResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("resposta inválida da varredura: %v", err)
	}
	for _, p := range browserProfiles() {
		if p.Firefox {
			continue
		}
		for _, e := range suspiciousExtensions(p, res.Domain) {
			name := e.Name
			if e.Version != "" {
				name += " " + e.Version
			}
			res.Items = append(res.Items, &adwItem{Cat: "extension", Name: "Extensão: " + name,
				Detail: p.label() + " — " + e.Reason, Sel: e.Sel, Kind: "chromeext", Target: p.Dir, Extra: e.ID})
		}
	}
	for _, n := range notifScan() {
		res.Items = append(res.Items, &adwItem{Cat: "notif", Name: fmt.Sprintf("Notificações de %d site(s)", len(n.Sites)),
			Detail: n.Profile + " — " + strings.Join(n.Sites, ", "), Sel: true, Kind: "notif", Target: n.Profile})
	}
	adwMu.Lock()
	adwLast = map[string]*adwItem{}
	for _, it := range res.Items {
		it.ID = itemID(it.Kind, it.Target, it.Extra, it.Name)
		adwLast[it.ID] = it
	}
	adwMu.Unlock()
	return &res, nil
}

func quarantineDir() string {
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	return filepath.Join(drive+`\`, "ProgramData", "DiagnosticoPC", "Quarentena", time.Now().Format("2006-01-02_15-04-05"))
}

type adwCleanResult struct {
	Quarantine string       `json:"quarantine"`
	Log        string       `json:"log"`
	Results    []stepResult `json:"results"`
}

func adwClean(ids []string, restorePoint bool) (*adwCleanResult, error) {
	adwMu.Lock()
	var sel []*adwItem
	for _, id := range ids {
		if it, ok := adwLast[id]; ok {
			sel = append(sel, it)
		}
	}
	adwMu.Unlock()
	if len(sel) == 0 {
		return nil, fmt.Errorf("nada selecionado; analise de novo")
	}
	res := &adwCleanResult{Quarantine: quarantineDir()}
	if restorePoint {
		res.Results = append(res.Results, createRestorePoint())
	}

	var sysItems []*adwItem
	browser := false
	for _, it := range sel {
		if it.Kind == "chromeext" || it.Kind == "notif" {
			browser = true
		} else {
			sysItems = append(sysItems, it)
		}
	}
	if browser {
		closeBrowsers()
	}

	byID := map[string]stepResult{}
	if len(sysItems) > 0 {
		if err := os.MkdirAll(res.Quarantine, 0o755); err != nil {
			return nil, err
		}
		f := filepath.Join(ensureWorkDir(), "adw-itens.json")
		b, _ := json.Marshal(sysItems)
		if err := os.WriteFile(f, b, 0o644); err != nil {
			return nil, err
		}
		out, err := runPS(adwPrelude("clean", f, res.Quarantine)+adwarePS1, 15*time.Minute)
		if err != nil {
			return nil, err
		}
		var rr []struct {
			ID     string `json:"id"`
			OK     bool   `json:"ok"`
			Output string `json:"output"`
		}
		if err := json.Unmarshal(out, &rr); err != nil {
			return nil, fmt.Errorf("resposta inválida da limpeza: %v", err)
		}
		for _, r := range rr {
			byID[r.ID] = stepResult{OK: r.OK, Output: r.Output}
		}
	}
	notifDone := false
	for _, it := range sel {
		switch it.Kind {
		case "chromeext":
			err := removeExtension(browserProfile{Dir: it.Target}, it.Extra)
			byID[it.ID] = stepResult{OK: err == nil, Output: errText(err, "Extensão removida")}
		case "notif":
			if !notifDone { // a limpeza de notificações já passa por todos os perfis
				notifDone = true
				notifClean(false)
			}
			byID[it.ID] = stepResult{OK: true, Output: "Permissões de notificação removidas"}
		}
	}

	var log strings.Builder
	fmt.Fprintf(&log, "DiagnosticoPC - limpeza de adware em %s\r\nQuarentena: %s\r\n\r\n", time.Now().Format("02/01/2006 15:04"), res.Quarantine)
	for _, it := range sel {
		r := byID[it.ID]
		r.Label = it.Name
		if r.Output == "" && !r.OK {
			r.Output = "sem resposta"
		}
		res.Results = append(res.Results, r)
		st := "OK "
		if !r.OK {
			st = "ERRO"
		}
		fmt.Fprintf(&log, "[%s] %s\r\n       %s\r\n       %s\r\n", st, it.Name, it.Detail, r.Output)
	}
	host, _ := os.Hostname()
	res.Log = filepath.Join(reportsDir(), fmt.Sprintf("adware-%s-%s.txt", safeName(host), time.Now().Format("2006-01-02_15-04")))
	_ = os.MkdirAll(res.Quarantine, 0o755)
	_ = os.WriteFile(res.Log, []byte(log.String()), 0o644)
	_ = os.WriteFile(filepath.Join(res.Quarantine, "registro.txt"), []byte(log.String()), 0o644)

	adwMu.Lock()
	adwLast = nil
	adwMu.Unlock()
	return res, nil
}

func errText(err error, ok string) string {
	if err != nil {
		return err.Error()
	}
	return ok
}
