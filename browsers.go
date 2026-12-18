package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Perfis de navegador de todos os usuários: notificações de sites e extensões suspeitas.

type browserProfile struct {
	Browser string // nome exibido
	User    string
	Dir     string // pasta do perfil
	Firefox bool
}

func (p browserProfile) label() string {
	name := filepath.Base(p.Dir)
	if _, after, ok := strings.Cut(name, "."); p.Firefox && ok {
		name = after // "abcd1234.default-release" -> "default-release"
	}
	return fmt.Sprintf("%s · %s · perfil %s", p.Browser, p.User, name)
}

var chromiumRoots = []struct{ name, rel string }{
	{"Chrome", `AppData\Local\Google\Chrome\User Data`},
	{"Edge", `AppData\Local\Microsoft\Edge\User Data`},
	{"Brave", `AppData\Local\BraveSoftware\Brave-Browser\User Data`},
	{"Vivaldi", `AppData\Local\Vivaldi\User Data`},
	{"Opera", `AppData\Roaming\Opera Software\Opera Stable`},
	{"Opera GX", `AppData\Roaming\Opera Software\Opera GX Stable`},
}

func browserProfiles() []browserProfile {
	var out []browserProfile
	for _, u := range userProfiles() {
		user := filepath.Base(u)
		for _, r := range chromiumRoots {
			root := filepath.Join(u, r.rel)
			if _, err := os.Stat(filepath.Join(root, "Preferences")); err == nil {
				out = append(out, browserProfile{r.name, user, root, false}) // Opera: o próprio diretório é o perfil
				continue
			}
			entries, _ := os.ReadDir(root)
			for _, e := range entries {
				d := filepath.Join(root, e.Name())
				if _, err := os.Stat(filepath.Join(d, "Preferences")); e.IsDir() && err == nil {
					out = append(out, browserProfile{r.name, user, d, false})
				}
			}
		}
		ff, _ := filepath.Glob(filepath.Join(u, `AppData\Roaming\Mozilla\Firefox\Profiles\*`))
		for _, d := range ff {
			if isDir(d) {
				out = append(out, browserProfile{"Firefox", user, d, true})
			}
		}
	}
	return out
}

// ---- JSON das preferências do Chromium (preserva números) ----

func readJSON(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

func writeJSON(path string, m map[string]any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return err
	}
	if _, err := os.Stat(path + ".diagpc.bak"); err != nil {
		if old, err := os.ReadFile(path); err == nil {
			_ = os.WriteFile(path+".diagpc.bak", old, 0o644)
		}
	}
	return os.WriteFile(path, bytes.TrimSpace(buf.Bytes()), 0o644)
}

// node devolve (criando, se pedido) o objeto no caminho a.b.c.
func node(m map[string]any, create bool, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		nx, ok := cur[k].(map[string]any)
		if !ok {
			if !create {
				return nil
			}
			nx = map[string]any{}
			cur[k] = nx
		}
		cur = nx
	}
	return cur
}

func num(v any) int {
	switch x := v.(type) {
	case json.Number:
		n, _ := strconv.Atoi(x.String())
		return n
	case float64:
		return int(x)
	}
	return -1
}

// ---- Notificações ----

// chromiumNotifSites lista os sites com permissão para mostrar notificações.
func chromiumNotifSites(prefs map[string]any) []string {
	ex := node(prefs, false, "profile", "content_settings", "exceptions", "notifications")
	var sites []string
	for pat, v := range ex {
		if s, ok := v.(map[string]any); ok && num(s["setting"]) == 1 {
			sites = append(sites, strings.Split(pat, ",")[0])
		}
	}
	sort.Strings(sites)
	return sites
}

type notifResult struct {
	Profile string   `json:"profile"`
	Sites   []string `json:"sites"`
	OK      bool     `json:"ok"`
	Output  string   `json:"output"`
}

// notifScan conta as permissões de notificação por perfil.
func notifScan() []notifResult {
	out := []notifResult{}
	for _, p := range browserProfiles() {
		r := notifResult{Profile: p.label(), OK: true}
		if p.Firefox {
			b, _ := os.ReadFile(filepath.Join(p.Dir, "permissions.sqlite"))
			r.Sites = firefoxNotifSites(b)
		} else if prefs, err := readJSON(filepath.Join(p.Dir, "Preferences")); err == nil {
			r.Sites = chromiumNotifSites(prefs)
		}
		if len(r.Sites) > 0 {
			out = append(out, r)
		}
	}
	return out
}

var originRe = regexp.MustCompile(`https?://[a-zA-Z0-9.\-]+(:\d+)?`)

// firefoxNotifSites é uma leitura aproximada do permissions.sqlite (sem driver SQLite):
// procura origens próximas do tipo "desktop-notification".
func firefoxNotifSites(b []byte) []string {
	seen := map[string]bool{}
	for i := 0; ; {
		j := bytes.Index(b[i:], []byte("desktop-notification"))
		if j < 0 {
			break
		}
		j += i
		lo := max(0, j-300)
		if m := originRe.FindAll(b[lo:j], -1); len(m) > 0 {
			seen[string(m[len(m)-1])] = true
		}
		i = j + 1
	}
	var out []string
	for s := range seen {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// notifClean remove as permissões de notificação de todos os perfis e, se pedido,
// passa a bloquear novos pedidos. Os navegadores precisam estar fechados.
func notifClean(block bool) []notifResult {
	closeBrowsers()
	out := []notifResult{}
	for _, p := range browserProfiles() {
		r := notifResult{Profile: p.label(), OK: true}
		if p.Firefox {
			r.Sites, r.Output, r.OK = firefoxNotifClean(p, block)
		} else {
			r.Sites, r.Output, r.OK = chromiumNotifClean(p, block)
		}
		if len(r.Sites) > 0 || !r.OK || block {
			out = append(out, r)
		}
	}
	return out
}

func chromiumNotifClean(p browserProfile, block bool) ([]string, string, bool) {
	path := filepath.Join(p.Dir, "Preferences")
	prefs, err := readJSON(path)
	if err != nil {
		return nil, err.Error(), false
	}
	sites := chromiumNotifSites(prefs)
	if ex := node(prefs, false, "profile", "content_settings", "exceptions"); ex != nil {
		ex["notifications"] = map[string]any{}
	}
	if block {
		node(prefs, true, "profile", "default_content_setting_values")["notifications"] = json.Number("2")
	}
	if err := writeJSON(path, prefs); err != nil {
		return sites, err.Error(), false
	}
	msg := fmt.Sprintf("%d site(s) removido(s)", len(sites))
	if block {
		msg += "; novos pedidos bloqueados"
	}
	return sites, msg, true
}

func firefoxNotifClean(p browserProfile, block bool) ([]string, string, bool) {
	db := filepath.Join(p.Dir, "permissions.sqlite")
	b, _ := os.ReadFile(db)
	sites := firefoxNotifSites(b)
	msg := []string{}
	if len(sites) > 0 {
		// Sem driver SQLite: o arquivo de permissões é renomeado e o Firefox cria outro vazio.
		bak := db + ".diagpc-" + time.Now().Format("20060102-150405")
		if err := os.Rename(db, bak); err != nil {
			return sites, err.Error(), false
		}
		msg = append(msg, fmt.Sprintf("%d site(s) removido(s) (as demais permissões de sites do Firefox também foram zeradas)", len(sites)))
	}
	if block {
		uj := filepath.Join(p.Dir, "user.js")
		old, _ := os.ReadFile(uj)
		line := `user_pref("permissions.default.desktop-notification", 2);`
		if !bytes.Contains(old, []byte(line)) {
			f, err := os.OpenFile(uj, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				return sites, err.Error(), false
			}
			_, _ = f.WriteString("\r\n" + line + "\r\n")
			f.Close()
		}
		msg = append(msg, "novos pedidos bloqueados")
	}
	return sites, strings.Join(msg, "; "), true
}

// ---- Extensões ----

var officialUpdate = regexp.MustCompile(`(?i)^https?://(clients2\.google\.com/service/update2/crx|edge\.microsoft\.com/extensionwebstorebase/|extension-updates\.opera\.com/|update\.vivaldi\.com/)`)
var badExtName = regexp.MustCompile(`(?i)search|sear?ch ?(bar|tool|engine|protect)|new ?tab|tab ?(search|plus)|pdf ?(converter|merge|combine)|weather|coupon|shopping|video ?download|manual|recipe|maps? ?(direction|search)|track ?package|astro|horoscope|movie|streaming|sport|wave|onelaunch|mindspark|conduit|babylon`)

type extInfo struct {
	ID, Name, Version, Reason string
	Sel                       bool
}

func extName(dir string, fallback string) (string, string) {
	vers, _ := os.ReadDir(dir)
	if len(vers) == 0 {
		return fallback, ""
	}
	vd := filepath.Join(dir, vers[len(vers)-1].Name())
	m, err := readJSON(filepath.Join(vd, "manifest.json"))
	if err != nil {
		return fallback, ""
	}
	name, _ := m["name"].(string)
	ver, _ := m["version"].(string)
	if strings.HasPrefix(name, "__MSG_") {
		key := strings.TrimSuffix(strings.TrimPrefix(name, "__MSG_"), "__")
		loc, _ := m["default_locale"].(string)
		for _, l := range []string{"pt_BR", "pt_PT", loc, "en", "en_US"} {
			if msgs, err := readJSON(filepath.Join(vd, "_locales", l, "messages.json")); err == nil {
				for k, v := range msgs {
					if strings.EqualFold(k, key) {
						if mm, ok := v.(map[string]any); ok {
							if s, ok := mm["message"].(string); ok {
								return s, ver
							}
						}
					}
				}
			}
		}
	}
	if name == "" {
		name = fallback
	}
	return name, ver
}

// suspiciousExtensions lista extensões instaladas fora da loja ou com nome típico de adware.
func suspiciousExtensions(p browserProfile, domain bool) []extInfo {
	settings := map[string]any{}
	for _, f := range []string{"Preferences", "Secure Preferences"} {
		if m, err := readJSON(filepath.Join(p.Dir, f)); err == nil {
			for k, v := range node(m, false, "extensions", "settings") {
				settings[k] = v
			}
		}
	}
	var out []extInfo
	for id, v := range settings {
		s, ok := v.(map[string]any)
		if !ok {
			continue
		}
		loc := num(s["location"])
		if loc == 5 || loc == 10 { // componentes do próprio navegador
			continue
		}
		dir := filepath.Join(p.Dir, "Extensions", id)
		if loc == 4 {
			if pth, ok := s["path"].(string); ok {
				dir = pth
			}
		}
		man, _ := s["manifest"].(map[string]any)
		upd, _ := man["update_url"].(string)
		name, _ := man["name"].(string)
		ver, _ := man["version"].(string)
		if loc == 4 {
			if m, err := readJSON(filepath.Join(dir, "manifest.json")); err == nil {
				name, _ = m["name"].(string)
				ver, _ = m["version"].(string)
			}
		} else if n, v := extName(dir, name); n != "" {
			name, ver = n, v
			if upd == "" {
				vers, _ := os.ReadDir(dir)
				if len(vers) > 0 {
					if m, err := readJSON(filepath.Join(dir, vers[len(vers)-1].Name(), "manifest.json")); err == nil {
						upd, _ = m["update_url"].(string)
					}
				}
			}
		}
		if name == "" {
			if !isDir(dir) {
				continue // registro órfão
			}
			name = id
		}
		e := extInfo{ID: id, Name: name, Version: ver}
		switch {
		case loc == 4:
			e.Reason, e.Sel = "carregada de uma pasta (modo desenvolvedor), comum em adware: "+dir, !domain
		case loc == 7 || loc == 9:
			e.Reason = "instalada por política (veja os itens de política)"
		case upd != "" && !officialUpdate.MatchString(upd):
			e.Reason, e.Sel = "atualiza fora da loja oficial: "+upd, !domain
		case badExtName.MatchString(name):
			e.Reason = "nome típico de extensão de propaganda/busca; confira se o cliente usa"
		default:
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// removeExtension apaga a extensão do disco e das preferências do perfil.
func removeExtension(p browserProfile, id string) error {
	var errs []string
	for _, f := range []string{"Preferences", "Secure Preferences"} {
		path := filepath.Join(p.Dir, f)
		m, err := readJSON(path)
		if err != nil {
			continue
		}
		changed := false
		if st := node(m, false, "extensions", "settings"); st != nil {
			if s, ok := st[id].(map[string]any); ok && num(s["location"]) == 4 {
				if pth, ok := s["path"].(string); ok && pth != "" && filepath.IsAbs(pth) {
					_ = os.RemoveAll(pth)
				}
			}
			if _, ok := st[id]; ok {
				delete(st, id)
				changed = true
			}
		}
		if macs := node(m, false, "protection", "macs", "extensions", "settings"); macs != nil {
			delete(macs, id)
			changed = true
		}
		if changed {
			if err := writeJSON(path, m); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	for _, d := range []string{"Extensions", "Local Extension Settings", "Sync Extension Settings"} {
		pth := filepath.Join(p.Dir, d, id)
		if err := os.RemoveAll(pth); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// closeBrowsers fecha os navegadores do cliente, preservando a janela desta ferramenta.
func closeBrowsers() {
	names := []string{"chrome.exe", "msedge.exe", "brave.exe", "opera.exe", "vivaldi.exe", "firefox.exe"}
	if uiExe == "firefox.exe" {
		names = names[:len(names)-1]
	}
	script := fmt.Sprintf(`$keep = @{}
$all = @(Get-CimInstance Win32_Process)
$q = New-Object System.Collections.Queue
if (%d -gt 0) { $q.Enqueue([uint32]%d) }
while ($q.Count) { $p = $q.Dequeue(); if ($keep[$p]) { continue }; $keep[$p] = $true; $all | Where-Object { $_.ParentProcessId -eq $p } | ForEach-Object { $q.Enqueue($_.ProcessId) } }
$names = @('%s')
$all | Where-Object { $names -contains $_.Name.ToLower() -and -not $keep[$_.ProcessId] } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
Start-Sleep -Milliseconds 1500
'ok'`, uiPID, uiPID, strings.Join(names, "','"))
	_, _ = runPS(script, time.Minute)
}
