package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type powerSample struct {
	T             float64  `json:"t"`
	Phase         string   `json:"phase"`
	PerfPct       *float64 `json:"perfPct"`
	BaseMHz       *float64 `json:"baseMHz"`
	UtilPct       *float64 `json:"utilPct"`
	TempC         *float64 `json:"tempC"`
	CPUPowerW     *float64 `json:"cpuPowerW"`
	GPUTempC      *float64 `json:"gpuTempC"`
	GPUPowerW     *float64 `json:"gpuPowerW"`
	V12           *float64 `json:"v12"`
	V5            *float64 `json:"v5"`
	V33           *float64 `json:"v33"`
	SensorSource  *string  `json:"sensorSource"`
	Battery       bool     `json:"battery"`
	AC            *bool    `json:"ac"`
	Charging      *bool    `json:"charging"`
	ChargeRate    *int     `json:"chargeRate"`
	DischargeRate *int     `json:"dischargeRate"`
	Remaining     *int     `json:"remaining"`
	Voltage       *int     `json:"voltage"`
}

type powerResult struct {
	Mode       string        `json:"mode"`
	Threads    int           `json:"threads"`
	IdleSec    int           `json:"idleSec"`
	LoadSec    int           `json:"loadSec"`
	CoolSec    int           `json:"coolSec"`
	Samples    []powerSample `json:"samples"`
	Cancelled  bool          `json:"cancelled"`
	Throttle   int           `json:"throttleEvents"`
	PowerEvents []string     `json:"powerEvents"`
}

func markerPath() string { return filepath.Join(reportsDir(), "teste-energia-em-andamento.json") }

// interruptedPowerTest indica que o último teste de energia não terminou (o PC desligou ou travou).
func interruptedPowerTest() map[string]any {
	b, err := os.ReadFile(markerPath())
	if err != nil {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func clearPowerMarker() { _ = os.Remove(markerPath()) }

// powerTest coloca o processador em carga máxima e acompanha desempenho, temperatura e bateria/carregador.
func powerTest(j *Job, mode string) (any, error) {
	idle, load, cool := 20, 60, 20
	if mode == "full" {
		idle, load, cool = 30, 300, 30
	}
	total := idle + load + cool
	startAt := time.Now()

	_ = os.MkdirAll(reportsDir(), 0o755)
	marker, _ := json.Marshal(map[string]any{"started": startAt.Format("2006-01-02 15:04:05"), "mode": mode})
	_ = os.WriteFile(markerPath(), marker, 0o644)
	defer clearPowerMarker()

	// amostrador em PowerShell rodando em paralelo
	f, err := os.CreateTemp(ensureWorkDir(), "sampler-*.ps1")
	if err != nil {
		return nil, err
	}
	_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
	_, _ = f.WriteString(psPrelude() + sensorsPS1 + "\n" + samplerPS1)
	f.Close()
	defer os.Remove(f.Name())
	ps := sysPath("System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	c := exec.Command(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f.Name())
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	scanDone := make(chan struct{})
	stopSampler := func() { _ = c.Process.Kill(); _ = c.Wait(); <-scanDone }

	res := &powerResult{Mode: mode, Threads: runtime.NumCPU(), IdleSec: idle, LoadSec: load, CoolSec: cool}
	var smu sync.Mutex
	phase := atomic.Value{}
	phase.Store("idle")
	go func() {
		defer close(scanDone)
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			var s powerSample
			if json.Unmarshal(sc.Bytes(), &s) != nil {
				continue
			}
			s.T = round1(time.Since(startAt).Seconds())
			s.Phase = phase.Load().(string)
			smu.Lock()
			res.Samples = append(res.Samples, s)
			smu.Unlock()
		}
	}()

	var stop atomic.Bool
	var wg sync.WaitGroup
	wait := func(sec int, label string, offset int) bool {
		for i := 0; i < sec*2; i++ {
			if j.cancelled() {
				return false
			}
			el := float64(offset) + float64(i)/2
			j.set(el/float64(total), fmt.Sprintf("%s · %ds restantes", label, total-int(el)))
			time.Sleep(500 * time.Millisecond)
		}
		return true
	}

	ok := wait(idle, "Medindo em repouso", 0)
	if ok {
		phase.Store("load")
		for w := 0; w < runtime.NumCPU(); w++ {
			wg.Add(1)
			go func(seed float64) {
				defer wg.Done()
				x := seed
				for !stop.Load() {
					for k := 0; k < 200000; k++ {
						x = math.Sqrt(x*x+1.0001) * math.Sin(x+seed)
					}
				}
				_ = x
			}(float64(w) + 1.5)
		}
		ok = wait(load, "Processador em carga máxima", idle)
		stop.Store(true)
		wg.Wait()
	}
	if ok {
		phase.Store("cool")
		ok = wait(cool, "Esfriando", idle+load)
	}
	res.Cancelled = !ok
	stopSampler()

	// eventos de energia/limitação registrados durante o teste
	q := fmt.Sprintf(`$s=[datetime]'%s'; $ErrorActionPreference='SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
$e=@(Get-WinEvent -FilterHashtable @{LogName='System';StartTime=$s} | Where-Object { $_.ProviderName -match 'Kernel-Power|Kernel-Processor-Power|WHEA|ACPI' })
@{ throttle=@($e | Where-Object Id -eq 37).Count; list=@($e | Select-Object -First 20 | ForEach-Object { $_.TimeCreated.ToString('HH:mm:ss') + ' ' + $_.ProviderName + ' ' + $_.Id + ': ' + ("$($_.Message)" -split '\r?\n')[0] }) } | ConvertTo-Json -Compress`,
		startAt.Format("2006-01-02T15:04:05"))
	if b, err := runPS(q, time.Minute); err == nil {
		var ev struct {
			Throttle int      `json:"throttle"`
			List     []string `json:"list"`
		}
		if json.Unmarshal(b, &ev) == nil {
			res.Throttle, res.PowerEvents = ev.Throttle, ev.List
		}
	}
	return res, nil
}
