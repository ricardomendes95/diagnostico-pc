package main

import (
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Job é uma tarefa longa (teste de memória, teste de energia) acompanhada pela interface.
type Job struct {
	mu       sync.Mutex
	ID       string  `json:"id"`
	Type     string  `json:"type"`
	Running  bool    `json:"running"`
	Progress float64 `json:"progress"`
	Phase    string  `json:"phase"`
	Result   any     `json:"result,omitempty"`
	Error    string  `json:"error,omitempty"`
	Started  string  `json:"started"`
	cancel   chan struct{}
}

func (j *Job) set(progress float64, phase string) {
	j.mu.Lock()
	j.Progress, j.Phase = progress, phase
	j.mu.Unlock()
}

func (j *Job) cancelled() bool {
	select {
	case <-j.cancel:
		return true
	default:
		return false
	}
}

func (j *Job) snapshot() json.RawMessage {
	j.mu.Lock()
	defer j.mu.Unlock()
	b, _ := json.Marshal(j)
	return b
}

var (
	jobMu  sync.Mutex
	curJob *Job
)

func startJob(typ, mode string) (*Job, error) {
	jobMu.Lock()
	defer jobMu.Unlock()
	if curJob != nil {
		curJob.mu.Lock()
		running := curJob.Running
		curJob.mu.Unlock()
		if running {
			return nil, errors.New("já existe um teste em andamento")
		}
	}
	var run func(*Job, string) (any, error)
	switch typ {
	case "memtest":
		run = memTest
	case "powertest":
		run = powerTest
	default:
		return nil, errors.New("teste desconhecido")
	}
	j := &Job{ID: randHex(6), Type: typ, Running: true, Started: time.Now().Format("2006-01-02 15:04:05"), cancel: make(chan struct{})}
	curJob = j
	go func() {
		res, err := run(j, mode)
		j.mu.Lock()
		j.Running, j.Result, j.Progress = false, res, 1
		if err != nil {
			j.Error = err.Error()
		}
		j.mu.Unlock()
	}()
	return j, nil
}

func jobStatus(id string) (json.RawMessage, error) {
	jobMu.Lock()
	j := curJob
	jobMu.Unlock()
	if j == nil || (id != "" && j.ID != id) {
		return nil, errors.New("teste não encontrado")
	}
	return j.snapshot(), nil
}

func cancelJob() {
	jobMu.Lock()
	defer jobMu.Unlock()
	if curJob != nil {
		select {
		case <-curJob.cancel:
		default:
			close(curJob.cancel)
		}
	}
}
