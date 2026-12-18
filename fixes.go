package main

import (
	"fmt"
	"time"
)

// Reparos rápidos do dia a dia do suporte. Cada um devolve os passos executados.

const restorePointPS = `powershell -NoProfile -ExecutionPolicy Bypass -Command "` +
	`Set-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore' -Name SystemRestorePointCreationFrequency -Value 0 -Type DWord; ` +
	`Enable-ComputerRestore -Drive ($env:SystemDrive + '\'); ` +
	`Checkpoint-Computer -Description 'DiagnosticoPC' -RestorePointType MODIFY_SETTINGS -ErrorAction Stop; 'Ponto de restauracao criado.'"`

func createRestorePoint() stepResult {
	out, err := runCmdLine(restorePointPS, 5*time.Minute)
	return stepResult{Label: "Criar ponto de restauração", OK: err == nil, Output: out}
}

var fixes = map[string][]step{
	"spooler": {
		{"Parar o serviço de impressão (Spooler)", `net stop spooler /y >nul 2>&1 & sc query spooler | find "STOPPED"`},
		{"Esvaziar a fila de impressão travada", `del /f /s /q "%SystemRoot%\System32\spool\PRINTERS\*.*" & exit /b 0`},
		{"Deixar o Spooler em início automático", `sc config spooler start= auto`},
		{"Iniciar o Spooler", `net start spooler >nul 2>&1 & sc query spooler | find "RUNNING"`},
	},
	"winupdate": {
		{"Parar os serviços do Windows Update", `net stop wuauserv /y & net stop bits /y & net stop cryptsvc /y & net stop dosvc /y & net stop msiserver /y & exit /b 0`},
		{"Renomear o cache de atualizações (SoftwareDistribution)", `(if exist "%SystemRoot%\SoftwareDistribution.old" rd /s /q "%SystemRoot%\SoftwareDistribution.old") & ren "%SystemRoot%\SoftwareDistribution" SoftwareDistribution.old`},
		{"Renomear o catálogo de assinaturas (catroot2)", `(if exist "%SystemRoot%\System32\catroot2.old" rd /s /q "%SystemRoot%\System32\catroot2.old") & ren "%SystemRoot%\System32\catroot2" catroot2.old`},
		{"Iniciar os serviços de novo", `net start cryptsvc & net start bits & net start wuauserv & exit /b 0`},
	},
	"time": {
		{"Ativar o serviço de horário", `sc config w32time start= auto >nul & net start w32time >nul 2>&1 & sc query w32time | find "RUNNING"`},
		{"Configurar servidores de hora (NTP.br e Microsoft)", `w32tm /config /manualpeerlist:"a.st1.ntp.br,0x9 time.windows.com,0x9" /syncfromflags:manual /reliable:no /update`},
		{"Sincronizar agora", `w32tm /resync /force`},
	},
	"explorer": {
		{"Fechar o Explorer e apagar o cache de ícones e miniaturas", `taskkill /f /im explorer.exe & del /f /q /a "%LOCALAPPDATA%\IconCache.db" & del /f /q /a "%LOCALAPPDATA%\Microsoft\Windows\Explorer\iconcache_*.db" & del /f /q /a "%LOCALAPPDATA%\Microsoft\Windows\Explorer\thumbcache_*.db" & exit /b 0`},
		{"Abrir o Explorer de novo", `ping -n 4 127.0.0.1 >nul & (tasklist /fi "imagename eq explorer.exe" | find /i "explorer.exe" >nul || start "" explorer.exe) & exit /b 0`},
	},
	"audio": {
		{"Reiniciar os serviços de áudio", `net stop audiosrv /y & net stop AudioEndpointBuilder /y & net start AudioEndpointBuilder & net start audiosrv & exit /b 0`},
		{"Conferir se o áudio está rodando", `sc query audiosrv | find "RUNNING"`},
	},
	"search": {
		{"Reiniciar a Pesquisa do Windows", `net stop wsearch /y & net start wsearch & exit /b 0`},
		{"Reiniciar o menu Iniciar e a barra de pesquisa", `taskkill /f /im SearchHost.exe & taskkill /f /im SearchApp.exe & taskkill /f /im StartMenuExperienceHost.exe & exit /b 0`},
	},
	"gpupdate": {
		{"Reaplicar as políticas do computador", `gpupdate /force`},
	},
	"teams": {
		{"Fechar o Teams", `taskkill /f /im ms-teams.exe & taskkill /f /im Teams.exe & exit /b 0`},
		{"Apagar o cache do Teams (novo e clássico)", "ps:" + teamsCachePS},
		{"Abrir o Teams de novo", `start "" ms-teams: & exit /b 0`},
	},
	"officeid": {
		{"Fechar os programas do Office", `for %p in (winword excel powerpnt outlook onenote msaccess mspub lync ms-teams Teams OneDrive) do @taskkill /f /im %p.exe >nul 2>&1 & exit /b 0`},
		{"Apagar a conta e o login guardados do Office", "ps:" + officeIdentityPS},
	},
	"officerepair": {
		{"Abrir o Reparo Rápido do Office", "ps:" + officeRepairPS},
	},
	"dns": {
		{"Limpar o cache de DNS", `ipconfig /flushdns`},
		{"Registrar o DNS de novo", `ipconfig /registerdns`},
	},
}

func runFix(id string) ([]stepResult, error) {
	if id == "restore" {
		return []stepResult{createRestorePoint()}, nil
	}
	s, ok := fixes[id]
	if !ok {
		return nil, fmt.Errorf("reparo desconhecido: %s", id)
	}
	return runSteps(s), nil
}

const teamsCachePS = `$ErrorActionPreference = 'SilentlyContinue'
$n = 0
$new = Join-Path $env:LOCALAPPDATA 'Packages\MSTeams_8wekyb3d8bbwe\LocalCache\Microsoft\MSTeams'
if (Test-Path $new) { Remove-Item $new -Recurse -Force; $n++ }
$old = Join-Path $env:APPDATA 'Microsoft\Teams'
foreach ($d in 'Cache', 'blob_storage', 'databases', 'GPUCache', 'IndexedDB', 'Local Storage', 'tmp', 'Code Cache', 'Service Worker\CacheStorage', 'Application Cache') {
    $p = Join-Path $old $d
    if (Test-Path $p) { Remove-Item $p -Recurse -Force; $n++ }
}
if ($n) { "$n pasta(s) de cache apagada(s). O login do Teams sera pedido de novo." } else { 'Nenhum cache do Teams encontrado.' }`

const officeIdentityPS = `$ErrorActionPreference = 'SilentlyContinue'
$done = @()
foreach ($v in '16.0', '15.0') {
    $k = "HKCU:\Software\Microsoft\Office\$v\Common\Identity"
    if (Test-Path $k) { Remove-Item $k -Recurse -Force; $done += "registro Identity $v" }
}
foreach ($d in 'Microsoft\IdentityCache', 'Microsoft\OneAuth', 'Microsoft\Office\16.0\Licensing') {
    $p = Join-Path $env:LOCALAPPDATA $d
    if (Test-Path $p) { Remove-Item $p -Recurse -Force; $done += $d }
}
$creds = cmdkey /list | Select-String -Pattern '(MicrosoftOffice1[56]_Data:[^\s]+|virtualapp/didlogical[^\s]*)' -AllMatches | ForEach-Object { $_.Matches } | ForEach-Object { $_.Value } | Select-Object -Unique
foreach ($c in $creds) { cmdkey /delete:$c | Out-Null; $done += "credencial $c" }
if ($done) { 'Apagado: ' + ($done -join ', ') + '. Abra o Word ou o Outlook e entre com a conta de novo.' } else { 'Nada para apagar: nenhum login do Office guardado.' }`

const officeRepairPS = `$ErrorActionPreference = 'Stop'
$c2r = Join-Path $env:CommonProgramFiles 'Microsoft Shared\ClickToRun\OfficeClickToRun.exe'
if (-not (Test-Path $c2r)) { throw 'Office Clique-para-Executar nao encontrado (Office MSI: use Programas e Recursos > Alterar > Reparar).' }
$cfg = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Office\ClickToRun\Configuration'
$plat = if ($cfg.Platform) { $cfg.Platform } else { 'x64' }
$cult = if ($cfg.ClientCulture) { $cfg.ClientCulture } else { 'pt-br' }
Start-Process -FilePath $c2r -ArgumentList "scenario=Repair platform=$plat culture=$cult RepairType=QuickRepair forceappshutdown=True DisplayLevel=True"
"Reparo rapido iniciado ($plat, $cult). Acompanhe na janela do Office; se nao resolver, rode o Reparo Online pelo Painel de Controle."`
