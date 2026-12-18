package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

func sysPath(parts ...string) string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// runCmdLine executa uma linha de comando do cmd.exe, com saída em UTF-8.
func runCmdLine(line string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmdExe := sysPath("System32", "cmd.exe")
	c := exec.CommandContext(ctx, cmdExe)
	c.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
		CmdLine:       `cmd.exe /d /c "chcp 65001>nul & ` + line + `"`,
	}
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// startVisible abre um programa/console visível para o técnico (não espera).
func startVisible(line string) error {
	cmdExe := sysPath("System32", "cmd.exe")
	c := exec.Command(cmdExe)
	c.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
		CmdLine:       `cmd.exe /d /c "start "" ` + line + `"`,
	}
	return c.Start()
}

// runPS grava o script num arquivo temporário e executa no PowerShell 5.1.
func runPS(script string, timeout time.Duration) ([]byte, error) {
	f, err := os.CreateTemp(ensureWorkDir(), "s-*.ps1")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	defer os.Remove(name)
	// BOM UTF-8 para o PowerShell 5.1 ler o arquivo corretamente.
	_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
	_, _ = f.WriteString(script)
	f.Close()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ps := sysPath("System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	c := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", name)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err = c.Run()
	out := bytes.TrimPrefix(bytes.TrimSpace(stdout.Bytes()), []byte{0xEF, 0xBB, 0xBF})
	if err != nil && len(out) == 0 {
		return nil, &psError{err: err, stderr: stderr.String()}
	}
	return out, nil
}

type psError struct {
	err    error
	stderr string
}

func (e *psError) Error() string { return e.err.Error() + ": " + e.stderr }
