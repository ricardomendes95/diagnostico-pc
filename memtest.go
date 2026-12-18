package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx     = kernel32.NewProc("GlobalMemoryStatusEx")
	procVirtualAlloc             = kernel32.NewProc("VirtualAlloc")
	procVirtualFree              = kernel32.NewProc("VirtualFree")
	procVirtualLock              = kernel32.NewProc("VirtualLock")
	procVirtualUnlock            = kernel32.NewProc("VirtualUnlock")
	procGetCurrentProcess        = kernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSize = kernel32.NewProc("SetProcessWorkingSetSize")
)

type memStatusEx struct {
	Length, MemoryLoad                    uint32
	TotalPhys, AvailPhys                  uint64
	TotalPageFile, AvailPageFile          uint64
	TotalVirtual, AvailVirtual, AvailExtV uint64
}

func memStatus() (total, avail uint64) {
	var m memStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	return m.TotalPhys, m.AvailPhys
}

type memError struct {
	Test     string `json:"test"`
	OffsetMB uint64 `json:"offsetMB"`
	Address  string `json:"address"`
	Expected string `json:"expected"`
	Got      string `json:"got"`
	BitsDiff string `json:"bitsDiff"`
}

type memTestResult struct {
	TotalGB    float64    `json:"totalGB"`
	TestedGB   float64    `json:"testedGB"`
	TestedPct  float64    `json:"testedPct"`
	Locked     bool       `json:"locked"`
	Passes     int        `json:"passes"`
	Tests      []string   `json:"tests"`
	Seconds    float64    `json:"seconds"`
	Errors     int64      `json:"errors"`
	ErrorList  []memError `json:"errorList"`
	BandwidthGBs float64  `json:"bandwidthGBs"`
	Cancelled  bool       `json:"cancelled"`
}

// memTest testa a memória livre no próprio Windows (sem reiniciar).
// Reserva a maior parte da RAM disponível, trava-a na memória física e roda padrões clássicos.
func memTest(j *Job, mode string) (any, error) {
	total, avail := memStatus()
	const mb = 1 << 20
	reserve := uint64(900 * mb) // deixa folga para o Windows
	if avail <= reserve+256*mb {
		return nil, errors.New("pouca memória livre para testar; feche programas e tente de novo")
	}
	size := (avail - reserve) / 100 * 85
	size &^= 64*mb - 1
	if size < 128*mb {
		size = 128 * mb
	}

	cur, _, _ := procGetCurrentProcess.Call()
	procSetProcessWorkingSetSize.Call(cur, uintptr(size+64*mb), uintptr(size+512*mb))
	const memCommitReserve, pageRW, memRelease = 0x3000, 0x04, 0x8000
	j.set(0, "Reservando memória")
	addr, _, err := procVirtualAlloc.Call(0, uintptr(size), memCommitReserve, pageRW)
	if addr == 0 {
		return nil, fmt.Errorf("não foi possível reservar memória: %v", err)
	}
	defer procVirtualFree.Call(addr, 0, memRelease)
	locked, _, _ := procVirtualLock.Call(addr, uintptr(size))
	if locked != 0 {
		defer procVirtualUnlock.Call(addr, uintptr(size))
	}

	// memória do sistema (fora do GC do Go)
	base := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	words := unsafe.Slice((*uint64)(base), size/8)
	passes := 1
	if mode == "full" {
		passes = 3
	}

	type test struct {
		name string
		run  func(chunk []uint64, base uint64, report func(i int, exp, got uint64))
	}
	fillVerify := func(p uint64) func([]uint64, uint64, func(int, uint64, uint64)) {
		return func(c []uint64, _ uint64, rep func(int, uint64, uint64)) {
			for i := range c {
				c[i] = p
			}
			for i := range c {
				if v := c[i]; v != p {
					rep(i, p, v)
				}
			}
		}
	}
	tests := []test{
		{"Bits todos 0", fillVerify(0)},
		{"Bits todos 1", fillVerify(^uint64(0))},
		{"Xadrez 0101", fillVerify(0x5555555555555555)},
		{"Xadrez 1010", fillVerify(0xAAAAAAAAAAAAAAAA)},
		{"Endereço no endereço", func(c []uint64, base uint64, rep func(int, uint64, uint64)) {
			for i := range c {
				c[i] = (base + uint64(i)) ^ 0x9E3779B97F4A7C15
			}
			for i := range c {
				if exp := (base + uint64(i)) ^ 0x9E3779B97F4A7C15; c[i] != exp {
					rep(i, exp, c[i])
				}
			}
		}},
		{"Inversões móveis", func(c []uint64, _ uint64, rep func(int, uint64, uint64)) {
			p := uint64(0x0F0F0F0F0F0F0F0F)
			for i := range c {
				c[i] = p
			}
			for i := range c {
				if c[i] != p {
					rep(i, p, c[i])
				}
				c[i] = ^p
			}
			for i := len(c) - 1; i >= 0; i-- {
				if c[i] != ^p {
					rep(i, ^p, c[i])
				}
			}
		}},
		{"Aleatório", func(c []uint64, base uint64, rep func(int, uint64, uint64)) {
			seed := base*2654435761 + 88172645463325252
			x := seed
			for i := range c {
				x ^= x << 13
				x ^= x >> 7
				x ^= x << 17
				c[i] = x
			}
			x = seed
			for i := range c {
				x ^= x << 13
				x ^= x >> 7
				x ^= x << 17
				if c[i] != x {
					rep(i, x, c[i])
				}
			}
		}},
	}

	res := &memTestResult{
		TotalGB: round1(float64(total) / (1 << 30)), TestedGB: round1(float64(size) / (1 << 30)),
		TestedPct: round1(float64(size) / float64(total) * 100), Locked: locked != 0, Passes: passes,
	}
	for _, t := range tests {
		res.Tests = append(res.Tests, t.name)
	}

	const chunkWords = 8 * mb / 8 // blocos de 8 MB
	nChunks := (len(words) + chunkWords - 1) / chunkWords
	workers := runtime.NumCPU()
	var errCount atomic.Int64
	var errMu sync.Mutex
	start := time.Now()
	totalSteps := float64(passes * len(tests) * nChunks)
	var done atomic.Int64

	for p := 1; p <= passes && !j.cancelled(); p++ {
		for _, t := range tests {
			if j.cancelled() {
				break
			}
			j.set(float64(done.Load())/totalSteps, fmt.Sprintf("Passada %d de %d · %s", p, passes, t.name))
			next := atomic.Int64{}
			var wg sync.WaitGroup
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						ci := int(next.Add(1) - 1)
						if ci >= nChunks || j.cancelled() {
							return
						}
						lo := ci * chunkWords
						hi := min(lo+chunkWords, len(words))
						t.run(words[lo:hi], uint64(lo), func(i int, exp, got uint64) {
							errCount.Add(1)
							errMu.Lock()
							if len(res.ErrorList) < 100 {
								off := uint64(lo+i) * 8
								res.ErrorList = append(res.ErrorList, memError{
									Test: t.name, OffsetMB: off / mb,
									Address:  fmt.Sprintf("0x%X", uint64(addr)+off),
									Expected: fmt.Sprintf("%016X", exp), Got: fmt.Sprintf("%016X", got),
									BitsDiff: fmt.Sprintf("%016X", exp^got),
								})
							}
							errMu.Unlock()
						})
						d := done.Add(1)
						if d%32 == 0 {
							j.set(float64(d)/totalSteps, fmt.Sprintf("Passada %d de %d · %s", p, passes, t.name))
						}
					}
				}()
			}
			wg.Wait()
		}
	}
	res.Seconds = round1(time.Since(start).Seconds())
	res.Errors = errCount.Load()
	res.Cancelled = j.cancelled()
	if res.Seconds > 0 {
		// cada teste escreve e lê a área toda pelo menos uma vez
		bytes := float64(size) * 2 * float64(int(done.Load())) / float64(nChunks)
		res.BandwidthGBs = round1(bytes / res.Seconds / (1 << 30))
	}
	return res, nil
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }
