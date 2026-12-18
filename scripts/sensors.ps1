# Leitura de sensores (temperatura, tensao, ventoinha, potencia). Somente ASCII.
# Ordem de preferencia: LibreHardwareMonitor (WMI ou servidor web) > contador Thermal Zone > ACPI.

function Num($v) {
    if ($null -eq $v) { return $null }
    $m = [regex]::Match("$v", '-?\d+([.,]\d+)?')
    if (-not $m.Success) { return $null }
    [math]::Round([double]::Parse($m.Value.Replace(',', '.'), [Globalization.CultureInfo]::InvariantCulture), 2)
}

function Kind($t) {
    switch -regex ("$t") {
        'cpu' { 'cpu'; break }
        'gpu' { 'gpu'; break }
        'superio|lpc|motherboard|mainboard' { 'board'; break }
        'storage|nvme|hdd|ssd|ata' { 'storage'; break }
        'battery' { 'battery'; break }
        'memory|ram' { 'memory'; break }
        default { 'other' }
    }
}

# --- Biblioteca do LibreHardwareMonitor carregada direto (sem abrir a janela dele) ---
# $LhmDir e definido pelo DiagnosticoPC antes deste trecho.
$script:LhmComputer = $null
$script:LhmError = $null
function Open-LhmLib {
    if ($script:LhmComputer) { return $script:LhmComputer }
    if ($script:LhmError) { return $null }
    if (-not $LhmDir) { $script:LhmError = 'ausente'; return $null }
    $dll = Join-Path $LhmDir 'LibreHardwareMonitorLib.dll'
    if (-not (Test-Path $dll)) { $script:LhmError = 'ausente'; return $null }
    $rel = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\NET Framework Setup\NDP\v4\Full').Release
    if (-not $rel -or $rel -lt 461808) { $script:LhmError = 'dotnet'; return $null }
    try {
        $script:LhmResolve = [ResolveEventHandler] {
            param($sender, $e)
            $n = (New-Object Reflection.AssemblyName($e.Name)).Name
            $p = Join-Path $LhmDir ($n + '.dll')
            if (Test-Path $p) { return [Reflection.Assembly]::LoadFrom($p) }
            return $null
        }
        [AppDomain]::CurrentDomain.add_AssemblyResolve($script:LhmResolve)
        [void][Reflection.Assembly]::LoadFrom($dll)
        $c = New-Object LibreHardwareMonitor.Hardware.Computer
        $c.IsCpuEnabled = $true
        $c.IsGpuEnabled = $true
        $c.IsMotherboardEnabled = $true
        $c.Open()
        $script:LhmComputer = $c
        foreach ($h in $c.Hardware) { $h.Update(); foreach ($sh in $h.SubHardware) { $sh.Update() } }
        Start-Sleep -Milliseconds 600
    } catch { $script:LhmError = "$($_.Exception.InnerException.Message) $($_.Exception.Message)".Trim() }
    $script:LhmComputer
}

function Read-LhmLib {
    $out = New-Object System.Collections.ArrayList
    $c = Open-LhmLib
    if (-not $c) { return ,$out.ToArray() }
    $want = 'Temperature', 'Voltage', 'Fan', 'Power'
    $add = {
        param($h)
        foreach ($s in $h.Sensors) {
            $t = "$($s.SensorType)"
            if ($want -notcontains $t) { continue }
            [void]$out.Add([ordered]@{ hw = "$($h.Name)"; kind = Kind "$($h.HardwareType)"; type = $t; name = "$($s.Name)"; value = Num $s.Value; max = Num $s.Max; id = "$($s.Identifier)" })
        }
    }
    try {
        foreach ($h in $c.Hardware) {
            $h.Update()
            & $add $h
            foreach ($sh in $h.SubHardware) { $sh.Update(); & $add $sh }
        }
    } catch { $script:LhmError = "$($_.Exception.Message)" }
    ,$out.ToArray()
}

function Get-LhmSensors {
    $lib = Read-LhmLib
    if ($lib.Count) { return ,$lib }
    $out = New-Object System.Collections.ArrayList
    $want = 'Temperature', 'Voltage', 'Fan', 'Power'
    try {
        $hw = @{}
        Get-CimInstance -Namespace root/LibreHardwareMonitor -ClassName Hardware -ErrorAction Stop | ForEach-Object { $hw[$_.Identifier] = $_ }
        foreach ($s in (Get-CimInstance -Namespace root/LibreHardwareMonitor -ClassName Sensor -ErrorAction Stop)) {
            if ($want -notcontains "$($s.SensorType)") { continue }
            $h = $hw[$s.Parent]
            $ht = if ($h) { "$($h.HardwareType)" } else { "$($s.Parent)" }
            [void]$out.Add([ordered]@{ hw = if ($h) { "$($h.Name)" } else { "$($s.Parent)" }; kind = Kind $ht; type = "$($s.SensorType)"; name = "$($s.Name)"; value = Num $s.Value; max = Num $s.Max; id = "$($s.Identifier)" })
        }
    } catch {}
    if ($out.Count -eq 0) {
        try {
            $root = Invoke-RestMethod 'http://127.0.0.1:8085/data.json' -TimeoutSec 2 -ErrorAction Stop
            $stack = New-Object System.Collections.Stack
            $stack.Push(@($root, ''))
            while ($stack.Count) {
                $pair = $stack.Pop(); $n = $pair[0]; $hwName = $pair[1]
                if ($n.SensorId) {
                    $t = "$($n.Type)"
                    if (-not $t) { $seg = ("$($n.SensorId)" -split '/')[-2]; $t = (Get-Culture).TextInfo.ToTitleCase("$seg") }
                    if ($want -contains $t) {
                        [void]$out.Add([ordered]@{ hw = $hwName; kind = Kind $n.SensorId; type = $t; name = "$($n.Text)"; value = Num $n.Value; max = Num $n.Max; id = "$($n.SensorId)" })
                    }
                    continue
                }
                $name = $hwName
                if ($n.ImageURL -and $n.ImageURL -notmatch 'computer|transparent' -and $n.Children -and -not ($n.Text -match '^(Temperatures|Voltages|Fans|Powers|Clocks|Loads|Data|Controls|Levels|Factors|Throughput|Currents|Energy|Noise)$')) { $name = "$($n.Text)" }
                foreach ($c in @($n.Children)) { if ($c) { $stack.Push(@($c, $name)) } }
            }
        } catch {}
    }
    ,$out.ToArray()
}

function Get-NvidiaSmi {
    $exe = @("$env:SystemRoot\System32\nvidia-smi.exe", "$env:ProgramFiles\NVIDIA Corporation\NVSMI\nvidia-smi.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    if (-not $exe) { return ,@() }
    $rows = & $exe --query-gpu=name,temperature.gpu,power.draw,utilization.gpu,fan.speed,clocks.gr --format=csv,noheader,nounits 2>$null
    ,@($rows | Where-Object { $_ } | ForEach-Object {
        $p = $_ -split ',\s*'
        [ordered]@{ name = $p[0].Trim(); tempC = Num $p[1]; powerW = Num $p[2]; utilPct = Num $p[3]; fanPct = Num $p[4]; clockMHz = Num $p[5] }
    })
}

function Get-Rail($list, $nominal) {
    $pat = switch ($nominal) { 12 { '^\+?12\s?V|12V' } 5 { '^\+?5\s?V$|^\+?5V|5VCC|5VSB' } 3.3 { '^\+?3\.3\s?V|3VCC|^\+?3\.3V' } }
    $c = @($list | Where-Object { $_.type -eq 'Voltage' -and $_.kind -eq 'board' -and $_.name -match $pat -and $_.name -notmatch 'VSB|Standby|AVSB|3VSB' -and $_.value -gt $nominal * 0.7 -and $_.value -lt $nominal * 1.3 })
    if ($c.Count) { $c[0].value } else { $null }
}

# Resumo dos sensores. -Full inclui a lista completa.
function Get-HwTemps([switch]$Full) {
    $lhm = Get-LhmSensors
    $nv = Get-NvidiaSmi
    $pawn = (Test-Path 'HKLM:\SYSTEM\CurrentControlSet\Services\PawnIO')
    $r = [ordered]@{ lhmError = $script:LhmError; pawnio = $pawn; source = $null; cpuTempC = $null; cpuTempName = $null; cpuPowerW = $null; gpuTempC = $null; gpuPowerW = $null; v12 = $null; v5 = $null; v33 = $null; boardTempC = $null }
    if ($lhm.Count) {
        $r.source = 'lhm'
        $ct = @($lhm | Where-Object { $_.kind -eq 'cpu' -and $_.type -eq 'Temperature' -and $null -ne $_.value -and $_.value -gt 0 -and $_.name -notmatch 'Distance|TjMax' })
        $pick = @($ct | Where-Object { $_.name -match 'Package|Tctl|Tdie|CCD' }) + @($ct | Where-Object { $_.name -match 'Max' }) + $ct
        if ($pick.Count) { $r.cpuTempC = $pick[0].value; $r.cpuTempName = $pick[0].name }
        $cp = @($lhm | Where-Object { $_.kind -eq 'cpu' -and $_.type -eq 'Power' -and $_.name -match 'Package' })
        if ($cp.Count -and $cp[0].value -gt 0) { $r.cpuPowerW = $cp[0].value }
        $gt = @($lhm | Where-Object { $_.kind -eq 'gpu' -and $_.type -eq 'Temperature' -and $_.value -gt 0 } | Sort-Object { if ($_.name -match 'Core|GPU$') { 0 } else { 1 } })
        if ($gt.Count) { $r.gpuTempC = ($gt | Sort-Object { $_.value } -Descending | Select-Object -First 1).value }
        $gp = @($lhm | Where-Object { $_.kind -eq 'gpu' -and $_.type -eq 'Power' -and $_.name -match 'Package|Power|Total' -and $_.value -gt 0 })
        if ($gp.Count) { $r.gpuPowerW = ($gp | ForEach-Object { $_.value } | Measure-Object -Maximum).Maximum }
        $r.v12 = Get-Rail $lhm 12
        $r.v5 = Get-Rail $lhm 5
        $r.v33 = Get-Rail $lhm 3.3
        $bt = @($lhm | Where-Object { $_.kind -eq 'board' -and $_.type -eq 'Temperature' -and $_.value -gt 5 -and $_.value -lt 120 })
        if ($bt.Count) { $r.boardTempC = ($bt | ForEach-Object { $_.value } | Measure-Object -Maximum).Maximum }
    }
    if ($nv.Count) {
        if ($null -eq $r.gpuTempC) { $r.gpuTempC = $nv[0].tempC }
        if ($null -eq $r.gpuPowerW) { $r.gpuPowerW = $nv[0].powerW }
        if (-not $r.source) { $r.source = 'windows' }
    }
    if ($null -eq $r.cpuTempC) {
        $vals = @(Get-CimInstance Win32_PerfFormattedData_Counters_ThermalZoneInformation | ForEach-Object {
            if ($_.HighPrecisionTemperature) { [math]::Round($_.HighPrecisionTemperature / 10 - 273.15, 0) } elseif ($_.Temperature) { [math]::Round($_.Temperature - 273.15, 0) }
        } | Where-Object { $_ -gt 15 -and $_ -lt 125 })
        if (-not $vals.Count) {
            $vals = @(Get-CimInstance -Namespace root/wmi MSAcpi_ThermalZoneTemperature | ForEach-Object { [math]::Round($_.CurrentTemperature / 10 - 273.15, 0) } | Where-Object { $_ -gt 15 -and $_ -lt 125 })
        }
        if ($vals.Count) { $r.cpuTempC = ($vals | Measure-Object -Maximum).Maximum; $r.cpuTempName = 'Zona termica do Windows (aproximada)'; if (-not $r.source) { $r.source = 'windows' } }
    }
    if ($Full) { $r.list = $lhm; $r.nvidia = $nv }
    $r
}
