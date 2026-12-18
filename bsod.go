package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// Leitura das telas azuis a partir dos minidumps (C:\Windows\Minidump): código do erro,
// parâmetros e o driver mais provável (primeiro módulo de terceiros citado no dump).

type bsodInfo struct {
	File   string   `json:"file"`
	Date   string   `json:"date"`
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Hint   string   `json:"hint"`
	Params []string `json:"params"`
	Driver string   `json:"driver"`
}

var bugchecks = map[uint32][2]string{
	0x0A:  {"IRQL_NOT_LESS_OR_EQUAL", "Driver acessando memória inválida. Atualize drivers (rede, vídeo, chipset) e teste a RAM."},
	0x1A:  {"MEMORY_MANAGEMENT", "Quase sempre memória RAM ou overclock/XMP. Rode o teste de memória."},
	0x1E:  {"KMODE_EXCEPTION_NOT_HANDLED", "Driver com defeito. Veja o driver apontado e atualize ou remova."},
	0x3B:  {"SYSTEM_SERVICE_EXCEPTION", "Driver ou antivírus de terceiros. Atualize o driver apontado; rode SFC/DISM."},
	0x50:  {"PAGE_FAULT_IN_NONPAGED_AREA", "RAM, disco ou driver. Teste a memória e o disco."},
	0x7E:  {"SYSTEM_THREAD_EXCEPTION_NOT_HANDLED", "Driver com defeito (muito comum: vídeo). Atualize o driver apontado."},
	0x7F:  {"UNEXPECTED_KERNEL_MODE_TRAP", "Hardware: RAM, superaquecimento ou overclock."},
	0x9F:  {"DRIVER_POWER_STATE_FAILURE", "Driver não respondeu ao suspender/hibernar. Atualize drivers de rede/USB/vídeo e desative a inicialização rápida."},
	0xC2:  {"BAD_POOL_CALLER", "Driver de terceiros (antivírus, VPN). Atualize ou remova."},
	0xC5:  {"DRIVER_CORRUPTED_EXPOOL", "Driver corrompendo memória. Atualize o driver apontado."},
	0xD1:  {"DRIVER_IRQL_NOT_LESS_OR_EQUAL", "Driver com defeito, geralmente rede ou Wi-Fi. Atualize o driver apontado."},
	0xEF:  {"CRITICAL_PROCESS_DIED", "Processo essencial do Windows morreu: disco com defeito ou sistema corrompido. Rode CHKDSK, SFC e DISM."},
	0xF4:  {"CRITICAL_OBJECT_TERMINATION", "Disco ou cabo SATA falhando. Teste o disco."},
	0x101: {"CLOCK_WATCHDOG_TIMEOUT", "Processador travou: overclock, temperatura, BIOS desatualizada."},
	0x116: {"VIDEO_TDR_FAILURE", "Placa de vídeo travou: reinstale o driver de vídeo (limpo), verifique temperatura."},
	0x117: {"VIDEO_TDR_TIMEOUT_DETECTED", "Placa de vídeo travou: driver de vídeo ou temperatura."},
	0x119: {"VIDEO_SCHEDULER_INTERNAL_ERROR", "Driver de vídeo. Reinstale a versão do fabricante."},
	0x124: {"WHEA_UNCORRECTABLE_ERROR", "Erro de hardware (CPU, RAM, fonte ou overclock). Rode os testes de memória e energia."},
	0x133: {"DPC_WATCHDOG_VIOLATION", "Driver travado, comum em SSD (firmware/driver SATA) e rede. Atualize firmware do SSD e drivers de chipset."},
	0x139: {"KERNEL_SECURITY_CHECK_FAILURE", "Driver incompatível ou RAM. Atualize drivers e teste a memória."},
	0x13A: {"KERNEL_MODE_HEAP_CORRUPTION", "Driver corrompendo memória, frequentemente vídeo."},
	0x154: {"UNEXPECTED_STORE_EXCEPTION", "Disco/SSD com problema ou driver de armazenamento. Teste o disco."},
	0x15F: {"CONNECTED_STANDBY_WATCHDOG_TIMEOUT_LIVEDUMP", "Driver no modo de espera moderno. Atualize drivers e BIOS."},
	0x1D3: {"DRIVER_PNP_WATCHDOG", "Driver Plug and Play travou ao iniciar."},
	0x7A:  {"KERNEL_DATA_INPAGE_ERROR", "Falha ao ler do disco: disco, cabo ou memória. Teste o disco."},
	0x77:  {"KERNEL_STACK_INPAGE_ERROR", "Falha de leitura do disco ou memória."},
	0xBE:  {"ATTEMPTED_WRITE_TO_READONLY_MEMORY", "Driver com defeito."},
	0xC4:  {"DRIVER_VERIFIER_DETECTED_VIOLATION", "O Verificador de Driver está ligado e pegou um driver. Desligue com: verifier /reset."},
}

// Módulos do próprio Windows que aparecem em quase todo dump e não apontam o culpado.
var coreModules = regexp.MustCompile(`(?i)^(ntoskrnl|ntkrnlmp|ntkrpamp|hal|ci|clfs|tm|pshed|kd|bootvid|cng|ksecdd|ksecpkg|msrpc|fltmgr|ndis|netio|tcpip|fwpkclnt|wdf01000|wdfldr|acpi|pci|partmgr|volmgr|volmgrx|mountmgr|disk|classpnp|storport|stornvme|storahci|ataport|fileinfo|ntfs|fastfat|ksecdd|cmimcext|werkernel|ntosext|win32k|win32kbase|win32kfull|cdd|dxgkrnl|dxgmms2|watchdog|ks|portcls|usbport|usbhub|usbhub3|ucx01000|usbxhci|hidclass|hidparse|kbdclass|mouclass|spaceport|volsnap|rdyboost|mup|vwififlt|afd|tdx|pdc|intelppm|amdppm|wmilib|msisadrv|vdrvroot|pcw|cea|bam|ahcache|crashdmp|dumpfve|dumpstorport|dump_.*|fvevol|iorate|condrv|beep|null|npfs|msfs|rdpbus|nsiproxy|ksthunk|monitor|luafv|wcifs|cldflt|bindflt|wof|storqosflt|filecrypt|tbs|vmbus|winhv|hvsocket|bowser|mrxsmb.*|rdbss|csc|dfsc|srvnet|srv2|http|peauth|mmcss|wfplwfs|nwifi|ndiswan|raspppoe|rasl2tp|raspptp|rassstp|ndistapi|wanarp|msquic|wtd|wd|wdboot|wdfilter|wdnisdrv|mpkslcc.*|sgrmagent|vmswitch|vid|hvservice|storufs|sdbus|sdstor|iastora?|secdrv|swenum|umbus|umpass|serenum|serial|i8042prt|kbdhid|mouhid|hidusb|hidi2c|spb.*|gpio.*|iaLPSS.*|sermouse|mssmbios|cmbatt|battc|wmiacpi|acpiex|acpipagr|intelpep|uefi|tpm|rspndr|lltdio|mslldp|ndisuio|netbt|netbios|tunnel|vwifibus|wpprecorder|wdiwifi|wificx|bthport|bthusb|bthenum|rfcomm|bthmini|hdaudbus|hdaudio|drmk|portcls)\.sys$`)

var sysNameRe = regexp.MustCompile(`(?i)^[a-z0-9_\-.]{2,40}\.sys$`)

func readDumpHeader(b []byte) (code uint32, params []uint64, ok bool) {
	if len(b) < 0x60 {
		return
	}
	switch string(b[:8]) {
	case "PAGEDU64":
		code = binary.LittleEndian.Uint32(b[0x38:])
		for i := 0; i < 4; i++ {
			params = append(params, binary.LittleEndian.Uint64(b[0x40+8*i:]))
		}
		return code, params, true
	case "PAGEDUMP":
		code = binary.LittleEndian.Uint32(b[0x20:])
		for i := 0; i < 4; i++ {
			params = append(params, uint64(binary.LittleEndian.Uint32(b[0x24+4*i:])))
		}
		return code, params, true
	}
	return
}

// dumpModules extrai os nomes de drivers (.sys) gravados em UTF-16 no dump, na ordem.
func dumpModules(b []byte) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i+8 < len(b); i += 2 {
		// procura ".sys" em UTF-16
		if b[i] != '.' || b[i+1] != 0 || (b[i+2]|0x20) != 's' || (b[i+4]|0x20) != 'y' || (b[i+6]|0x20) != 's' {
			continue
		}
		j := i
		for j >= 2 && b[j-1] == 0 && b[j-2] >= 0x20 && b[j-2] < 0x7f && b[j-2] != '\\' && i-j < 80 {
			j -= 2
		}
		u := make([]uint16, 0, (i+8-j)/2)
		for k := j; k < i+8; k += 2 {
			u = append(u, binary.LittleEndian.Uint16(b[k:]))
		}
		name := strings.ToLower(string(utf16.Decode(u)))
		if sysNameRe.MatchString(name) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func bsodList() []bsodInfo {
	files, _ := filepath.Glob(sysPath("Minidump", "*.dmp"))
	sort.Slice(files, func(i, j int) bool {
		a, _ := os.Stat(files[i])
		b, _ := os.Stat(files[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	if len(files) > 20 {
		files = files[:20]
	}
	out := []bsodInfo{}
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			out = append(out, bsodInfo{File: filepath.Base(f), Date: st.ModTime().Format("2006-01-02 15:04"), Hint: "Sem permissão para ler o arquivo."})
			continue
		}
		info := bsodInfo{File: filepath.Base(f), Date: st.ModTime().Format("2006-01-02 15:04")}
		if code, params, ok := readDumpHeader(b); ok {
			info.Code = fmt.Sprintf("0x%08X", code)
			if bc, ok := bugchecks[code]; ok {
				info.Name, info.Hint = bc[0], bc[1]
			}
			for _, p := range params {
				info.Params = append(info.Params, fmt.Sprintf("0x%X", p))
			}
		}
		for _, m := range dumpModules(b) {
			if !coreModules.MatchString(m) {
				info.Driver = m
				break
			}
		}
		out = append(out, info)
	}
	return out
}
