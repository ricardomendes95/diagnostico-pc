package main

// Ajuda, opcional e transparente, para o falso positivo do Windows Defender.
//
// O DiagnosticoPC.exe não é assinado, então a heurística do Defender pode
// marcá-lo como falso positivo e até removê-lo. Enquanto não há assinatura de
// código, o app oferece — só quando a exceção ainda não existe — um atalho para
// adicioná-la, e também mostra o comando para quem preferir fazer à mão.
//
// Nada aqui é silencioso: adicionar exceção ao Defender é uma operação oficial
// da Microsoft e o Windows SEMPRE exige o consentimento de administrador (UAC);
// o app não consegue contornar o antivírus. Ler as exceções não precisa de admin.

import (
	"errors"
	"os"
	"strings"
	"time"
)

// defenderExePath devolve o caminho completo deste executável (vazio em erro).
func defenderExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// defenderManualCommand é o comando que o usuário pode rodar num PowerShell de
// administrador para adicionar a exceção à mão.
func defenderManualCommand() string {
	exe := defenderExePath()
	if exe == "" {
		exe = `C:\caminho\DiagnosticoPC.exe`
	}
	return "Add-MpPreference -ExclusionPath '" + exe + "'"
}

// defenderExcluded informa se este exe já está coberto por uma exclusão do
// Defender — o próprio arquivo ou uma pasta que o contém. Erro de leitura é
// propagado.
func defenderExcluded() (bool, error) {
	exe := defenderExePath()
	if exe == "" {
		return false, errors.New("não foi possível resolver o caminho do executável")
	}
	exe = strings.ToLower(exe)
	out, err := runPS("(Get-MpPreference).ExclusionPath", 15*time.Second)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		entry := strings.ToLower(strings.TrimSpace(line))
		if entry == "" {
			continue
		}
		if exe == entry || strings.HasPrefix(exe, strings.TrimRight(entry, `\`)+`\`) {
			return true, nil
		}
	}
	return false, nil
}

// requestDefenderExclusion dispara um PowerShell elevado (UAC) para adicionar a
// exclusão deste exe. Volta assim que a janela do UAC é solicitada; o resultado
// real depende de o usuário confirmar. Erro só se nem foi possível iniciar.
func requestDefenderExclusion() error {
	exe := defenderExePath()
	if exe == "" {
		return errors.New("não foi possível resolver o caminho do executável")
	}
	// Aspas simples no caminho (o PowerShell as trata como literal, aceitando
	// espaços); '' é o escape de aspas simples dentro da string da ArgumentList.
	inner := "Start-Process powershell -Verb RunAs -ArgumentList '-NoProfile -WindowStyle Hidden -Command Add-MpPreference -ExclusionPath ''" + exe + "'''"
	return hiddenCmd("powershell", "-NoProfile", "-Command", inner).Start()
}
