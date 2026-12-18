# Busca e remocao de adware, sequestradores de navegador e programas indesejados (PUP).
# Heuristica no estilo do AdwCleaner, sem base de assinaturas: politicas de navegador, tarefas,
# inicializacao, atalhos, proxy, hosts, WMI, exclusoes do Defender e programas conhecidos.
# O DiagnosticoPC define antes deste trecho: $Mode ('scan' ou 'clean'), $ItemsFile e $QDir.
# Saida: JSON no stdout. Somente ASCII.
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'

# Nomes de adware conhecidos (pre-selecionados) e de PUPs (listados, sem pre-selecao).
$Bad = 'WaveBrowser|Wave Browser|OneLaunch|Shift ?Browser|WebCompanion|Web Companion|PC ?App ?Store|Segurazo|SAntivirus|ByteFence|Reimage|Restoro|PC ?Accelerate|Search ?Protect|Conduit|Babylon|MyWay|Mindspark|Yontoo|Ask Toolbar|Wajam|Linkury|Iminent|Spigot|Tuto4PC|WebDiscover|Kinza|MediaGet|Sweetpacks|Delta ?Search|ManualSearch|EasyPDFCombine|ConvertMaster|SearchMine|Hohosearch|Chromium ?Updater|Mystart|Snap\.Do|Vosteran|Trovi|Qone8|Istartsurf|Nationzoom'
$Pup = 'Driver ?Booster|Advanced ?SystemCare|Smart ?Driver|Driver ?Updater|Driver ?Support|PC ?Cleaner|Clean ?Master|SlimCleaner|Tweakbit|Systweak|Advanced PC Cleanup|PC ?Optimizer|Fortect|Baidu|360 ?Total ?Security|Hao123|PC HelpSoft|Outbyte|Auslogics BoostSpeed|WinZip Driver|Avast Driver Updater|AVG Driver Updater'
$Strong = '(?i)(mshta(\.exe)?["\s]|(w|c)script(\.exe)?["\s].*\.(js|jse|vbe)\b|powershell(\.exe)?["\s].*(\s-e(nc|ncodedcommand)?\s|-w(indowstyle)?\s+h(idden)?|iex\b|downloadstring|frombase64|invoke-webrequest)|\\AppData\\Local\\Temp\\|\\Windows\\Temp\\|regsvr32(\.exe)?["\s].*(/i:http|scrobj))'
$BrowserUrl = '(?i)(chrome|msedge|firefox|brave|opera|launcher|vivaldi|iexplore)\.exe"?\s.*https?://'

$Domain = $false
try { $Domain = [bool](Get-CimInstance Win32_ComputerSystem).PartOfDomain } catch {}

function New-Item2($cat, $name, $detail, $sel, $kind, $target, $extra) {
    [ordered]@{ cat = $cat; name = "$name"; detail = "$detail"; sel = [bool]$sel; kind = $kind; target = "$target"; extra = "$extra" }
}

function Rate($text) {
    if ($text -match $Strong -or $text -match $BrowserUrl -or $text -match $Bad) { return 'bad' }
    if ($text -match $Pup -or $text -match '(?i)(w|c)script(\.exe)?["\s].*\.vbs\b') { return 'pup' }
    return $null
}

# Raizes de registro de usuario: HKCU e as colmeias carregadas de outros usuarios.
function UserRoots {
    $roots = @('HKCU:')
    Get-ChildItem 'Registry::HKEY_USERS' | Where-Object { $_.PSChildName -match '^S-1-5-21-[\d-]+$' } | ForEach-Object {
        $roots += "Registry::HKEY_USERS\$($_.PSChildName)"
    }
    $roots | Select-Object -Unique
}

function ProfileDirs {
    $root = Split-Path $env:USERPROFILE
    Get-ChildItem $root -Directory -Force | Where-Object { $_.Name -notin @('Public', 'Default', 'Default User', 'All Users', 'defaultapppool') } | ForEach-Object { $_.FullName }
}

function Scan {
    $items = New-Object System.Collections.ArrayList

    # 1. Politicas de navegador (causam "Gerenciado pela sua organizacao").
    $polKeys = @('SOFTWARE\Policies\Google\Chrome', 'SOFTWARE\Policies\Microsoft\Edge', 'SOFTWARE\Policies\BraveSoftware\Brave', 'SOFTWARE\Policies\Mozilla\Firefox')
    $polVals = 'HomepageLocation|HomepageIsNewTabPage|NewTabPageLocation|RestoreOnStartup|DefaultSearchProvider|ProxySettings|ProxyServer|ProxyMode|ProxyPacUrl|Homepage|SearchEngines|ExtensionSettings'
    $polSubs = 'ExtensionInstallForcelist|RestoreOnStartupURLs|ExtensionInstallSources|ExtensionInstallAllowlist|ExtensionInstallWhitelist'
    foreach ($hive in @('HKLM:') + (UserRoots)) {
        foreach ($k in $polKeys) {
            $key = "$hive\$k"
            if (-not (Test-Path $key)) { continue }
            $p = Get-ItemProperty $key
            foreach ($prop in $p.PSObject.Properties) {
                if ($prop.Name -match '^PS' -or $prop.Name -notmatch "^($polVals)") { continue }
                $items.Add((New-Item2 'policy' "Politica $($prop.Name)" "$key = $($prop.Value)" (-not $Domain) 'regvalue' $key $prop.Name)) | Out-Null
            }
            Get-ChildItem $key | Where-Object { $_.PSChildName -match "^($polSubs)$" } | ForEach-Object {
                $sub = $_.PSPath -replace '^Microsoft\.PowerShell\.Core\\Registry::', 'Registry::'
                $vals = (Get-ItemProperty $_.PSPath).PSObject.Properties | Where-Object { $_.Name -notmatch '^PS' } | ForEach-Object { "$($_.Value)" }
                $items.Add((New-Item2 'policy' "Politica $($_.PSChildName)" (($vals -join ' | ') + "  ($key)") (-not $Domain) 'regkey' $sub '')) | Out-Null
            }
        }
    }

    # 2. Extensoes instaladas por registro (arquivo .crx local = sideload).
    foreach ($base in @('HKLM:\SOFTWARE', 'HKLM:\SOFTWARE\WOW6432Node') + ((UserRoots) | ForEach-Object { "$_\SOFTWARE" })) {
        foreach ($b in @('Google\Chrome\Extensions', 'Microsoft\Edge\Extensions', 'BraveSoftware\Brave-Browser\Extensions')) {
            Get-ChildItem "$base\$b" | ForEach-Object {
                $v = Get-ItemProperty $_.PSPath
                if ($v.path) {
                    $sub = $_.PSPath -replace '^Microsoft\.PowerShell\.Core\\Registry::', 'Registry::'
                    $items.Add((New-Item2 'extension' "Extensao $($_.PSChildName)" "instalada a partir de $($v.path)" $true 'regkey' $sub $v.path)) | Out-Null
                }
            }
        }
    }

    # 3. Programas que iniciam com o Windows (Run / RunOnce).
    $runPaths = @('SOFTWARE\Microsoft\Windows\CurrentVersion\Run', 'SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce', 'SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run', 'SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce')
    foreach ($hive in @('HKLM:') + (UserRoots)) {
        foreach ($rp in $runPaths) {
            $key = "$hive\$rp"
            if (-not (Test-Path $key)) { continue }
            $p = Get-ItemProperty $key
            foreach ($prop in $p.PSObject.Properties) {
                if ($prop.Name -match '^PS') { continue }
                $rate = Rate "$($prop.Name) $($prop.Value)"
                if ($rate) { $items.Add((New-Item2 'startup' "Inicializacao: $($prop.Name)" "$($prop.Value)" ($rate -eq 'bad') 'regvalue' $key $prop.Name)) | Out-Null }
            }
        }
    }

    # 4. Pastas Inicializar.
    $sh = New-Object -ComObject WScript.Shell
    $startDirs = @("$env:ProgramData\Microsoft\Windows\Start Menu\Programs\Startup") + (ProfileDirs | ForEach-Object { "$_\AppData\Roaming\Microsoft\Windows\Start Menu\Programs\Startup" })
    foreach ($d in $startDirs) {
        Get-ChildItem $d -File -Force | Where-Object { $_.Name -ne 'desktop.ini' } | ForEach-Object {
            $text = $_.Name
            if ($_.Extension -eq '.lnk') { $l = $sh.CreateShortcut($_.FullName); $text = "$($_.Name) $($l.TargetPath) $($l.Arguments)" }
            $rate = Rate $text
            $script = $_.Extension -match '^\.(js|jse|vbs|vbe|hta|ps1|wsf)$'
            if ($rate -or $script) { $items.Add((New-Item2 'startup' "Pasta Inicializar: $($_.Name)" $text ($rate -eq 'bad') 'file' $_.FullName '')) | Out-Null }
        }
    }

    # 5. Tarefas agendadas.
    Get-ScheduledTask | ForEach-Object {
        $t = $_
        $acts = @($t.Actions | Where-Object { $_.Execute } | ForEach-Object { "$($_.Execute) $($_.Arguments)".Trim() }) -join ' ; '
        $isMs = $t.TaskPath -like '\Microsoft\*'
        $rate = Rate "$($t.TaskName) $acts"
        if ($isMs -and $rate -ne 'bad') { return }
        if ($rate) { $items.Add((New-Item2 'task' "Tarefa: $($t.TaskPath)$($t.TaskName)" $acts ($rate -eq 'bad') 'task' $t.TaskPath $t.TaskName)) | Out-Null }
    }

    # 6. Atalhos de navegador com site embutido (abre propaganda ao abrir o navegador).
    $lnkDirs = @("$env:PUBLIC\Desktop", "$env:ProgramData\Microsoft\Windows\Start Menu\Programs")
    foreach ($u in ProfileDirs) {
        $lnkDirs += "$u\Desktop", "$u\OneDrive\Desktop", "$u\OneDrive\*rea de Trabalho", "$u\AppData\Roaming\Microsoft\Windows\Start Menu\Programs", "$u\AppData\Roaming\Microsoft\Internet Explorer\Quick Launch"
    }
    foreach ($d in $lnkDirs) {
        Get-ChildItem $d -Filter *.lnk -Recurse -Force -Depth 3 | ForEach-Object {
            $l = $sh.CreateShortcut($_.FullName)
            if ("$($l.TargetPath) $($l.Arguments)" -match $BrowserUrl) {
                $items.Add((New-Item2 'shortcut' "Atalho alterado: $($_.Name)" "$($l.TargetPath) $($l.Arguments)" $true 'shortcut' $_.FullName '')) | Out-Null
            }
        }
    }

    # 7. Proxy do Internet Explorer/Windows.
    foreach ($hive in UserRoots) {
        $key = "$hive\Software\Microsoft\Windows\CurrentVersion\Internet Settings"
        $p = Get-ItemProperty $key
        if ($p.AutoConfigURL -or ($p.ProxyEnable -eq 1 -and $p.ProxyServer)) {
            $items.Add((New-Item2 'proxy' 'Proxy configurado' "$(if ($p.AutoConfigURL) { 'Script: ' + $p.AutoConfigURL } else { 'Servidor: ' + $p.ProxyServer })  ($hive)" (-not $Domain) 'proxy' $key '')) | Out-Null
        }
    }

    # 8. Arquivo hosts.
    $hosts = "$env:SystemRoot\System32\drivers\etc\hosts"
    $lines = @(Get-Content $hosts | Where-Object { $_ -match '^\s*[^#\s]' -and $_ -notmatch '^\s*(127\.0\.0\.1|::1)\s+localhost\s*$' })
    if ($lines.Count) {
        $hijack = ($lines -join ' ') -match '(?i)google|microsoft|windowsupdate|bing|facebook|youtube|avast|avg|kaspersky|eset|malwarebytes|norton|mcafee|bitdefender|virustotal'
        $items.Add((New-Item2 'hosts' "Arquivo hosts modificado ($($lines.Count) linha(s))" (($lines | Select-Object -First 6) -join ' | ') $hijack 'hosts' $hosts '')) | Out-Null
    }

    # 9. Assinaturas de eventos WMI (persistencia usada por malware).
    Get-CimInstance -Namespace root\subscription -ClassName __FilterToConsumerBinding | ForEach-Object {
        $f = "$($_.Filter)"; $c = "$($_.Consumer)"
        if ($f -match 'SCM Event Log Filter|BVTFilter' ) { return }
        $active = $c -match 'CommandLineEventConsumer|ActiveScriptEventConsumer'
        $items.Add((New-Item2 'wmi' 'Gatilho WMI persistente' "$f -> $c" $active 'wmi' $f $c)) | Out-Null
    }

    # 10. Exclusoes do Windows Defender perigosas.
    try {
        $mp = Get-MpPreference
        foreach ($x in @($mp.ExclusionPath)) {
            if (-not $x) { continue }
            if ($x -match '^[A-Za-z]:\\?$' -or $x -match '(?i)\\(AppData|Temp|ProgramData|Users)\\?$|\\AppData\\(Local|Roaming)\\?$' -or $x -match $Bad) {
                $items.Add((New-Item2 'defender' "Exclusao do antivirus: $x" 'O Windows Defender nao verifica esta pasta.' $true 'defexcl' $x '')) | Out-Null
            }
        }
        foreach ($x in @($mp.ExclusionProcess)) {
            if ($x -and $x -match '(?i)powershell|cmd\.exe|wscript|mshta|rundll32|regsvr32') {
                $items.Add((New-Item2 'defender' "Exclusao do antivirus: $x" 'O Windows Defender ignora este programa.' $true 'defproc' $x '')) | Out-Null
            }
        }
    } catch {}

    # 11. Programas instalados conhecidos como adware/PUP.
    $unKeys = @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall') + ((UserRoots) | ForEach-Object { "$_\Software\Microsoft\Windows\CurrentVersion\Uninstall" })
    foreach ($uk in $unKeys) {
        Get-ChildItem $uk | ForEach-Object {
            $p = Get-ItemProperty $_.PSPath
            if (-not $p.DisplayName) { return }
            $rate = Rate "$($p.DisplayName) $($p.Publisher)"
            if (-not $rate) { return }
            $cmd = if ($p.QuietUninstallString) { $p.QuietUninstallString } else { $p.UninstallString }
            if (-not $cmd) { return }
            $items.Add((New-Item2 'program' "Programa: $($p.DisplayName)" "$($p.Publisher) $($p.DisplayVersion)".Trim() ($rate -eq 'bad') 'uninstall' $cmd $p.InstallLocation)) | Out-Null
        }
    }

    # 12. Pastas de adware conhecidas (instaladas sem permissao de administrador).
    $known = @('AppData\Local\WaveBrowser', 'AppData\Local\OneLaunch', 'AppData\Local\Shift\Application', 'PCAppStore', 'AppData\Local\PCAppStore', 'AppData\Roaming\WebCompanion', 'AppData\Local\Kinza', 'AppData\Local\ChromiumUpdater')
    foreach ($u in ProfileDirs) {
        foreach ($k in $known) {
            $p = Join-Path $u $k
            if (Test-Path $p) { $items.Add((New-Item2 'folder' "Pasta de adware: $(Split-Path $k -Leaf)" $p $true 'folder' $p '')) | Out-Null }
        }
    }
    foreach ($p in @("$env:ProgramFiles\Segurazo", "$env:ProgramFiles\ByteFence", "${env:ProgramFiles(x86)}\ByteFence", "$env:ProgramFiles\OneLaunch")) {
        if (Test-Path $p) { $items.Add((New-Item2 'folder' "Pasta de adware: $(Split-Path $p -Leaf)" $p $true 'folder' $p '')) | Out-Null }
    }

    [ordered]@{ domain = $Domain; items = @($items) }
}

# ---------------- Limpeza ----------------
function RegFile($psPath) { ($psPath -replace '^Registry::', '' -replace '^HKLM:', 'HKEY_LOCAL_MACHINE' -replace '^HKCU:', 'HKEY_CURRENT_USER') }

function Backup-Reg($psPath, $tag) {
    $n = Join-Path $QDir ("{0:000}-{1}.reg" -f $script:seq, $tag); $script:seq++
    & reg.exe export (RegFile $psPath) $n /y 2>&1 | Out-Null
}

function Quarantine($path) {
    $dest = Join-Path $QDir ("{0:000}-{1}" -f $script:seq, (Split-Path $path -Leaf)); $script:seq++
    Move-Item -LiteralPath $path -Destination $dest -Force -ErrorAction Stop
    $dest
}

function Stop-From($dir) {
    Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath -like "$dir\*" } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
    Start-Sleep -Milliseconds 800
}

function Clean-One($it) {
    switch ($it.kind) {
        'regvalue' {
            Backup-Reg $it.target 'valor'
            Remove-ItemProperty -LiteralPath $it.target -Name $it.extra -Force -ErrorAction Stop
            "Valor $($it.extra) removido"
        }
        'regkey' {
            Backup-Reg $it.target 'chave'
            Remove-Item -LiteralPath $it.target -Recurse -Force -ErrorAction Stop
            if ($it.extra -and (Test-Path -LiteralPath $it.extra)) { $q = Quarantine $it.extra; "Chave removida; arquivo em quarentena: $q" } else { 'Chave removida' }
        }
        'file' { "Movido para a quarentena: $(Quarantine $it.target)" }
        'folder' {
            Stop-From $it.target
            "Movido para a quarentena: $(Quarantine $it.target)"
        }
        'task' {
            $x = Export-ScheduledTask -TaskPath $it.target -TaskName $it.extra
            if ($x) { Set-Content -LiteralPath (Join-Path $QDir ("{0:000}-tarefa.xml" -f $script:seq)) -Value $x; $script:seq++ }
            Unregister-ScheduledTask -TaskPath $it.target -TaskName $it.extra -Confirm:$false -ErrorAction Stop
            'Tarefa removida'
        }
        'shortcut' {
            Copy-Item -LiteralPath $it.target -Destination (Join-Path $QDir ("{0:000}-{1}" -f $script:seq, (Split-Path $it.target -Leaf))); $script:seq++
            $sh = New-Object -ComObject WScript.Shell
            $l = $sh.CreateShortcut($it.target)
            $l.Arguments = ($l.Arguments -replace '"?https?://[^"\s]*"?', '').Trim()
            $l.Save()
            'Site removido do atalho'
        }
        'proxy' {
            Backup-Reg $it.target 'proxy'
            Set-ItemProperty -LiteralPath $it.target -Name ProxyEnable -Value 0 -ErrorAction Stop
            Remove-ItemProperty -LiteralPath $it.target -Name AutoConfigURL, ProxyServer
            'Proxy desativado'
        }
        'hosts' {
            Copy-Item -LiteralPath $it.target -Destination (Join-Path $QDir 'hosts') -Force
            $def = "# Copyright (c) 1993-2009 Microsoft Corp.`r`n#`r`n# localhost name resolution is handled within DNS itself.`r`n#`t127.0.0.1       localhost`r`n#`t::1             localhost`r`n"
            [IO.File]::WriteAllText($it.target, $def)
            & ipconfig.exe /flushdns | Out-Null
            'Arquivo hosts restaurado ao padrao'
        }
        'wmi' {
            $b = Get-CimInstance -Namespace root\subscription -ClassName __FilterToConsumerBinding | Where-Object { "$($_.Filter)" -eq $it.target -and "$($_.Consumer)" -eq $it.extra }
            foreach ($x in @($b)) {
                $f = $x.Filter; $c = $x.Consumer
                $x | Remove-CimInstance
                Get-CimInstance -Namespace root\subscription -ClassName __EventFilter | Where-Object { $_.Name -eq $f.Name } | Remove-CimInstance
                Get-CimInstance -Namespace root\subscription -ClassName $c.CimClass.CimClassName | Where-Object { $_.Name -eq $c.Name } | Remove-CimInstance
            }
            'Gatilho WMI removido'
        }
        'defexcl' { Remove-MpPreference -ExclusionPath $it.target -ErrorAction Stop; 'Exclusao removida' }
        'defproc' { Remove-MpPreference -ExclusionProcess $it.target -ErrorAction Stop; 'Exclusao removida' }
        'uninstall' {
            $cmd = $it.target
            if ($cmd -match '(?i)msiexec') {
                $guid = [regex]::Match($cmd, '\{[0-9A-Fa-f-]{36}\}').Value
                $p = Start-Process msiexec.exe -ArgumentList "/x $guid /qb /norestart" -PassThru
            } else {
                $m = [regex]::Match($cmd, '^\s*"([^"]+)"\s*(.*)$')
                if ($m.Success) { $exe = $m.Groups[1].Value; $args2 = $m.Groups[2].Value } else { $i = $cmd.IndexOf('.exe', [StringComparison]::OrdinalIgnoreCase); $exe = $cmd.Substring(0, $i + 4); $args2 = $cmd.Substring($i + 4) }
                $p = if ($args2.Trim()) { Start-Process -FilePath $exe -ArgumentList $args2 -PassThru } else { Start-Process -FilePath $exe -PassThru }
            }
            if ($p -and -not $p.WaitForExit(180000)) { return 'Desinstalador aberto: conclua na janela dele' }
            if ($it.extra -and (Test-Path -LiteralPath $it.extra)) { Stop-From $it.extra; try { $q = Quarantine $it.extra; return "Desinstalado; restos em quarentena: $q" } catch {} }
            'Desinstalador executado'
        }
        default { throw "tipo desconhecido: $($it.kind)" }
    }
}

if ($Mode -eq 'scan') {
    Scan | ConvertTo-Json -Depth 6 -Compress
} else {
    $script:seq = 1
    New-Item -ItemType Directory -Path $QDir -Force | Out-Null
    $list = Get-Content -LiteralPath $ItemsFile -Raw -Encoding UTF8 | ConvertFrom-Json
    $res = @(foreach ($it in @($list)) {
        try { $msg = Clean-One $it; [ordered]@{ id = $it.id; ok = $true; output = "$msg" } }
        catch { [ordered]@{ id = $it.id; ok = $false; output = "$($_.Exception.Message)" } }
    })
    ConvertTo-Json -InputObject $res -Depth 4 -Compress
}
