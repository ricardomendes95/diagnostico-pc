# Coleta de diagnostico do computador. Saida: JSON no stdout.
# Mantenha este arquivo somente com caracteres ASCII.
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
$since = (Get-Date).AddDays(-30)
$r = [ordered]@{}
$r.generatedAt = (Get-Date).ToString('yyyy-MM-dd HH:mm')
$r.isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

function D($dt) { if ($dt) { try { ([datetime]$dt).ToString('yyyy-MM-dd') } catch { $null } } }
function Map($val, $table) { $s = "$val"; if ($table.ContainsKey($s)) { $table[$s] } else { $s } }
function S($v) { if ($null -ne $v) { "$v".Trim() } else { $null } }
function Get-Ev($log, $provider, $ids, $levels) {
    $h = @{ LogName = $log; StartTime = $since }
    if ($provider) { $h.ProviderName = $provider }
    if ($ids) { $h.Id = $ids }
    if ($levels) { $h.Level = $levels }
    try { @(Get-WinEvent -FilterHashtable $h -ErrorAction Stop) } catch { @() }
}
function Msg($e, $max) { $m = "$($e.Message)".Trim(); if ($max -and $m.Length -gt $max) { $m = $m.Substring(0, $max) + '...' }; $m }
function T($e) { $e.TimeCreated.ToString('yyyy-MM-dd HH:mm:ss') }
function Ev-Data($e) {
    $d = @{}
    try { foreach ($n in ([xml]$e.ToXml()).Event.EventData.Data) { if ($n.Name) { $d[$n.Name] = $n.'#text' } } } catch {}
    $d
}

# ---------------- Sistema ----------------
$os = Get-CimInstance Win32_OperatingSystem
$cs = Get-CimInstance Win32_ComputerSystem
$bios = Get-CimInstance Win32_BIOS
$board = Get-CimInstance Win32_BaseBoard
$cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
$chassisTypes = @((Get-CimInstance Win32_SystemEnclosure).ChassisTypes)
$laptopTypes = 8, 9, 10, 11, 12, 14, 18, 21, 30, 31, 32
$isLaptop = $false
foreach ($c in $chassisTypes) { if ($laptopTypes -contains [int]$c) { $isLaptop = $true } }

$pending = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending') -or
           (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired')

$lastUpdate = $null
try { $lastUpdate = D ((Get-HotFix | Where-Object InstalledOn | Sort-Object InstalledOn -Descending | Select-Object -First 1).InstalledOn) } catch {}

$activated = $null
try {
    $lic = Get-CimInstance SoftwareLicensingProduct -Filter "PartialProductKey IS NOT NULL AND ApplicationID='55c92734-d682-4d71-983e-d6ec3f16059f'" | Select-Object -First 1
    if ($lic) { $activated = ($lic.LicenseStatus -eq 1) }
} catch {}

$osBuild = "$($os.BuildNumber)"
if ($cv.UBR) { $osBuild = "$osBuild.$($cv.UBR)" }
$osName = S $os.Caption
if ([int]$os.BuildNumber -ge 22000) { $osName = $osName -replace 'Windows 10', 'Windows 11' }

$secureBoot = $null
try { $secureBoot = Confirm-SecureBootUEFI -ErrorAction Stop } catch {}
$tpm = $null
try { $t = Get-CimInstance -Namespace root/cimv2/security/microsofttpm Win32_Tpm -ErrorAction Stop; if ($t) { $tpm = (("$($t.SpecVersion)" -split ',')[0]).Trim() } } catch {}
$plan = $null
try { $pl = Get-CimInstance -Namespace root/cimv2/power Win32_PowerPlan -Filter 'IsActive=True' -ErrorAction Stop; if ($pl) { $plan = $pl.ElementName } } catch {}
if (-not $plan) { $g = (powercfg /getactivescheme) -join ' '; $m = [regex]::Match($g, '\(([^)]+)\)'); if ($m.Success) { $plan = $m.Groups[1].Value } }
$fast = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power').HiberbootEnabled
$hotfixes = @(Get-HotFix | Where-Object InstalledOn | Sort-Object InstalledOn -Descending | Select-Object -First 6 | ForEach-Object { "$($_.HotFixID) ($(D $_.InstalledOn))" })
$r.system = [ordered]@{
    biosMode     = $env:firmware_type
    secureBoot   = $secureBoot
    tpm          = $tpm
    powerPlan    = $plan
    fastStartup  = if ($null -ne $fast) { [bool]$fast } else { $null }
    hotfixes     = $hotfixes
    computerName = $env:COMPUTERNAME
    userName     = S $cs.UserName
    manufacturer = S $cs.Manufacturer
    model        = S $cs.Model
    board        = S ("$($board.Manufacturer) $($board.Product)")
    serial       = S $bios.SerialNumber
    biosVersion  = S $bios.SMBIOSBIOSVersion
    biosDate     = D $bios.ReleaseDate
    osName       = $osName
    osVersion    = if ($cv.DisplayVersion) { S $cv.DisplayVersion } else { S $cv.ReleaseId }
    osBuild      = $osBuild
    osArch       = S $os.OSArchitecture
    installDate  = D $os.InstallDate
    lastBoot     = if ($os.LastBootUpTime) { $os.LastBootUpTime.ToString('yyyy-MM-dd HH:mm') } else { $null }
    uptimeHours  = if ($os.LastBootUpTime) { [math]::Round(((Get-Date) - $os.LastBootUpTime).TotalHours, 1) } else { $null }
    isLaptop     = $isLaptop
    activated    = $activated
    pendingReboot = [bool]$pending
    lastUpdate   = $lastUpdate
}

# ---------------- Processador ----------------
$cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
$loads = @()
for ($i = 0; $i -lt 3; $i++) {
    $p = Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'"
    if ($p) { $loads += [double]$p.PercentProcessorTime }
    Start-Sleep -Milliseconds 700
}
$hwT = Get-HwTemps -Full
$r.sensors = $hwT
$temp = $hwT.cpuTempC
$thrEv = Get-Ev 'System' 'Microsoft-Windows-Kernel-Processor-Power' 37
$throttle = $thrEv.Count

$r.cpu = [ordered]@{
    name     = S $cpu.Name
    cores    = $cpu.NumberOfCores
    threads  = $cpu.NumberOfLogicalProcessors
    maxMHz   = $cpu.MaxClockSpeed
    loadPct  = if ($loads.Count) { [math]::Round(($loads | Measure-Object -Average).Average, 0) } else { $null }
    tempC    = $temp
    tempSource = $hwT.cpuTempName
    throttleEvents = $throttle
    throttleLast = @($thrEv | Select-Object -First 5 | ForEach-Object { T $_ })
    currentMHz = $cpu.CurrentClockSpeed
    l2KB = $cpu.L2CacheSize
    l3KB = $cpu.L3CacheSize
    socket = S $cpu.SocketDesignation
    virtualization = $cpu.VirtualizationFirmwareEnabled
    manufacturer = S $cpu.Manufacturer
}

# ---------------- Memoria ----------------
$memTypes = @{ '20' = 'DDR'; '21' = 'DDR2'; '24' = 'DDR3'; '26' = 'DDR4'; '27' = 'LPDDR'; '28' = 'LPDDR2'; '29' = 'LPDDR3'; '30' = 'LPDDR4'; '34' = 'DDR5'; '35' = 'LPDDR5' }
$mods = @(Get-CimInstance Win32_PhysicalMemory | ForEach-Object {
    $t = Map $_.SMBIOSMemoryType $memTypes
    if ($t -match '^\d+$') { $t = $null }
    $spd = $_.ConfiguredClockSpeed; if (-not $spd) { $spd = $_.Speed }
    [ordered]@{
        slot = S $_.DeviceLocator
        sizeGB = [math]::Round($_.Capacity / 1GB, 1)
        speed = $spd
        type = $t
        manufacturer = S $_.Manufacturer
        part = S $_.PartNumber
        serial = S $_.SerialNumber
        formFactor = Map $_.FormFactor @{ '8' = 'DIMM'; '12' = 'SODIMM'; '0' = $null }
        voltageMV = $_.ConfiguredVoltage
        bank = S $_.BankLabel
    }
})
$arr = @(Get-CimInstance Win32_PhysicalMemoryArray | Where-Object { $_.Use -eq 3 -or $_.Use -eq $null })
$maxKB = 0; $slots = 0
foreach ($a in $arr) {
    $mk = $a.MaxCapacityEx; if (-not $mk) { $mk = $a.MaxCapacity }
    $maxKB += [double]$mk; $slots += [int]$a.MemoryDevices
}
$memDiag = $null
$md = Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-MemoryDiagnostics-Results' } -MaxEvents 1 -ErrorAction SilentlyContinue
if ($md) { $memDiag = [ordered]@{ date = D $md.TimeCreated; ok = ($md.Id -eq 1101 -or $md.Id -eq 1201) ; id = $md.Id; message = Msg $md 600 } }

$r.memory = [ordered]@{
    totalGB   = [math]::Round($cs.TotalPhysicalMemory / 1GB, 1)
    usedPct   = if ($os.TotalVisibleMemorySize) { [math]::Round((1 - $os.FreePhysicalMemory / $os.TotalVisibleMemorySize) * 100, 0) } else { $null }
    slotsTotal = $slots
    slotsUsed = $mods.Count
    maxGB     = if ($maxKB -gt 0) { [math]::Round($maxKB / 1MB, 0) } else { $null }
    modules   = $mods
    diagResult = $memDiag
}

# ---------------- Video ----------------
$r.gpus = @(Get-CimInstance Win32_VideoController | ForEach-Object {
    [ordered]@{
        name = S $_.Name
        driverVersion = S $_.DriverVersion
        driverDate = D $_.DriverDate
        status = S $_.Status
        errorCode = $_.ConfigManagerErrorCode
        resolution = if ($_.CurrentHorizontalResolution) { "$($_.CurrentHorizontalResolution)x$($_.CurrentVerticalResolution)" } else { $null }
    }
})
$gr = Get-Ev 'System' 'Display' 4101
$r.gpuResets = $gr.Count
$r.gpuResetTimes = @($gr | Select-Object -First 20 | ForEach-Object { T $_ })

# ---------------- Discos ----------------
$mediaT = @{ '0' = 'Desconhecido'; '3' = 'HDD'; '4' = 'SSD'; '5' = 'SCM'; 'Unspecified' = 'Desconhecido' }
$busT = @{ '1' = 'SCSI'; '2' = 'ATAPI'; '3' = 'ATA'; '6' = 'Fibre'; '7' = 'USB'; '8' = 'RAID'; '9' = 'iSCSI'; '10' = 'SAS'; '11' = 'SATA'; '12' = 'SD'; '13' = 'MMC'; '15' = 'Virtual'; '17' = 'NVMe' }
$healthT = @{ '0' = 'Healthy'; '1' = 'Warning'; '2' = 'Unhealthy'; '5' = 'Unknown' }
$sysLetter = $env:SystemDrive.TrimEnd(':')

$r.disks = @(Get-PhysicalDisk | Sort-Object { [int]$_.DeviceId } | ForEach-Object {
    $d = $_
    $rel = $d | Get-StorageReliabilityCounter
    $letters = @()
    try { $letters = @(Get-Partition -DiskNumber $d.DeviceId -ErrorAction Stop | Where-Object DriveLetter | ForEach-Object { "$($_.DriveLetter)" }) } catch {}
    $media = Map $d.MediaType $mediaT
    $bus = Map $d.BusType $busT
    if ($media -eq 'Desconhecido' -and $bus -eq 'NVMe') { $media = 'SSD' }
    if ($media -eq 'Desconhecido' -and $d.SpindleSpeed -eq 0) { $media = 'SSD' }
    [ordered]@{
        number = [int]$d.DeviceId
        name = S $d.FriendlyName
        serial = S $d.SerialNumber
        firmware = S $d.FirmwareVersion
        media = $media
        bus = $bus
        sizeGB = [math]::Round($d.Size / 1GB, 0)
        health = Map $d.HealthStatus $healthT
        opStatus = S (@($d.OperationalStatus) -join ', ')
        tempC = if ($rel.Temperature) { [int]$rel.Temperature } else { $null }
        tempMaxC = if ($rel.TemperatureMax) { [int]$rel.TemperatureMax } else { $null }
        wearPct = if ($null -ne $rel.Wear) { [int]$rel.Wear } else { $null }
        powerOnHours = $rel.PowerOnHours
        readErrors = $rel.ReadErrorsTotal
        readErrorsUncorrected = $rel.ReadErrorsUncorrected
        writeErrors = $rel.WriteErrorsTotal
        writeErrorsUncorrected = $rel.WriteErrorsUncorrected
        loadUnloadCycles = $rel.LoadUnloadCycleCount
        startStopCycles = $rel.StartStopCycleCount
        readLatencyMaxMs = $rel.ReadLatencyMax
        writeLatencyMaxMs = $rel.WriteLatencyMax
        flushLatencyMaxMs = $rel.FlushLatencyMax
        manufactureDate = S $rel.ManufactureDate
        smartCountersAvailable = [bool]$rel
        letters = $letters
        isSystem = ($letters -contains $sysLetter)
    }
})
$pf = @(Get-CimInstance -Namespace root/wmi MSStorageDriver_FailurePredictStatus | Where-Object PredictFailure)
$r.predictFailure = ($pf.Count -gt 0)

$r.volumes = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | ForEach-Object {
    [ordered]@{
        letter = $_.DeviceID.TrimEnd(':')
        label = S $_.VolumeName
        fs = S $_.FileSystem
        sizeGB = [math]::Round($_.Size / 1GB, 1)
        freeGB = [math]::Round($_.FreeSpace / 1GB, 1)
    }
})

$diskProviders = 'disk', 'Ntfs', 'Microsoft-Windows-Ntfs', 'stornvme', 'storahci', 'iaStorAC', 'iaStorA', 'iaStorAVC', 'atapi', 'volmgr'
$dEv = @()
foreach ($p in $diskProviders) { $dEv += Get-Ev 'System' $p $null @(1, 2, 3) }
# Ignora avisos comuns e inofensivos (ex.: Ntfs 98 = verificacao ok, volmgr 46 = dump nao configurado)
$dEv = @($dEv | Where-Object { -not (($_.ProviderName -match 'Ntfs' -and $_.Id -eq 98) -or ($_.ProviderName -eq 'volmgr' -and $_.Id -in 46, 49, 161)) })
$r.diskEvents = @($dEv | Group-Object { "$($_.ProviderName)|$($_.Id)" } | Sort-Object Count -Descending | ForEach-Object {
    $f = $_.Group[0]
    $msg = S $f.Message
    if ($msg -and $msg.Length -gt 220) { $msg = $msg.Substring(0, 220) + '...' }
    [ordered]@{ source = $f.ProviderName; id = $f.Id; count = $_.Count; last = D $_.Group[0].TimeCreated; sample = $msg }
})

$r.diskEventList = @($dEv | Sort-Object TimeCreated -Descending | Select-Object -First 30 | ForEach-Object { [ordered]@{ time = T $_; source = $_.ProviderName; id = $_.Id; level = $_.LevelDisplayName; message = Msg $_ 800 } })

# ---------------- Bateria ----------------
$r.battery = $null
$bat = Get-CimInstance Win32_Battery | Select-Object -First 1
if ($bat) {
    $b = [ordered]@{ present = $true; chargePct = $bat.EstimatedChargeRemaining; status = $bat.BatteryStatus; designmWh = $null; fullmWh = $null; healthPct = $null; cycles = $null; runtimeMin = $null; manufacturer = $null; chemistry = $null; name = S $bat.Name }
    $xmlPath = Join-Path $env:TEMP ("dpc-bat-" + [guid]::NewGuid().ToString('N') + '.xml')
    & powercfg.exe /batteryreport /xml /output $xmlPath | Out-Null
    if (Test-Path $xmlPath) {
        try {
            [xml]$x = Get-Content -Raw -Path $xmlPath
            $bb = @($x.BatteryReport.Batteries.Battery)[0]
            if ($bb) {
                $b.designmWh = [int]$bb.DesignCapacity
                $b.fullmWh = [int]$bb.FullChargeCapacity
                if ($b.designmWh -gt 0) { $b.healthPct = [math]::Round($b.fullmWh / $b.designmWh * 100, 0) }
                if ($bb.CycleCount) { $b.cycles = [int]$bb.CycleCount }
                $b.manufacturer = S $bb.Manufacturer
                $b.chemistry = S $bb.Chemistry
                $b.serial = S $bb.SerialNumber
                $b.id = S $bb.Id
            }
            $b.history = @(@($x.BatteryReport.History.HistoryEntry) | Select-Object -Last 12 | ForEach-Object { [ordered]@{ date = D $_.StartDate; fullmWh = [int]$_.FullChargeCapacity; designmWh = [int]$_.DesignCapacity } })
            $rt = $x.BatteryReport.RuntimeEstimates.FullChargeCapacity.ActiveRuntime
            if ($rt) { $b.runtimeMin = [math]::Round([System.Xml.XmlConvert]::ToTimeSpan($rt).TotalMinutes, 0) }
        } catch {}
        Remove-Item $xmlPath -Force
    }
    $r.battery = $b
}

# ---------------- Desligamentos e erros (30 dias) ----------------
$shut = @()
foreach ($e in (Get-Ev 'System' 'Microsoft-Windows-Kernel-Power' 41)) {
    $d = Ev-Data $e
    $bc = 0; $pb = 0
    try { $bc = [int64]$d['BugcheckCode'] } catch {}
    try { $pb = [int64]$d['PowerButtonTimestamp'] } catch {}
    $type = if ($bc -ne 0) { 'bsod' } elseif ($pb -ne 0) { 'button' } else { 'abrupt' }
    $raw = ($d.GetEnumerator() | Where-Object { $_.Value -and $_.Value -ne '0' -and $_.Value -ne 'false' } | ForEach-Object { "$($_.Key)=$($_.Value)" }) -join '; '
    $shut += [ordered]@{ date = D $e.TimeCreated; time = $e.TimeCreated.ToString('HH:mm'); type = $type; code = if ($bc -ne 0) { '0x{0:X}' -f $bc } else { $null }; raw = $raw }
}
foreach ($e in (Get-Ev 'System' 'User32' 1074)) {
    $shut += [ordered]@{ date = D $e.TimeCreated; time = $e.TimeCreated.ToString('HH:mm'); type = 'normal'; code = $null; raw = Msg $e 300 }
}
$bsods = @()
foreach ($e in (Get-Ev 'System' 'Microsoft-Windows-WER-SystemErrorReporting' 1001)) {
    $code = $null
    $m = [regex]::Match("$($e.Message)", '0x[0-9a-fA-F]{8}')
    if ($m.Success) { $code = '0x{0:X}' -f [Convert]::ToInt64($m.Value.Substring(2), 16) }
    $bsods += [ordered]@{ date = D $e.TimeCreated; time = T $e; code = $code; message = Msg $e 1000 }
    $already = @($shut | Where-Object { $_.type -eq 'bsod' -and $_.date -eq (D $e.TimeCreated) }).Count
    if (-not $already) { $shut += [ordered]@{ date = D $e.TimeCreated; time = $e.TimeCreated.ToString('HH:mm'); type = 'bsod'; code = $code; raw = Msg $e 300 } }
}

$whea = Get-Ev 'System' 'Microsoft-Windows-WHEA-Logger'
$wheaSamples = @($whea | Group-Object Id | ForEach-Object {
    $msg = S $_.Group[0].Message
    if ($msg -and $msg.Length -gt 200) { $msg = $msg.Substring(0, 200) + '...' }
    [ordered]@{ id = [int]$_.Name; count = $_.Count; sample = $msg }
})
$wheaList = @($whea | Select-Object -First 25 | ForEach-Object { [ordered]@{ time = T $_; id = $_.Id; level = $_.LevelDisplayName; message = Msg $_ 1500 } })

$crashes = Get-Ev 'Application' 'Application Error' 1000
$topCrash = @($crashes | Group-Object { "$($_.Properties[0].Value)" } | Sort-Object Count -Descending | Select-Object -First 6 | ForEach-Object { [ordered]@{ app = $_.Name; count = $_.Count } })
$hangs = Get-Ev 'Application' 'Application Hang' 1002
$crashList = @($crashes | Select-Object -First 40 | ForEach-Object { $pp = $_.Properties; [ordered]@{ time = T $_; app = "$($pp[0].Value)"; appVersion = "$($pp[1].Value)"; module = "$($pp[3].Value)"; moduleVersion = "$($pp[4].Value)"; exception = "$($pp[6].Value)"; offset = "$($pp[7].Value)" } })
$hangList = @($hangs | Select-Object -First 20 | ForEach-Object { [ordered]@{ time = T $_; app = "$($_.Properties[0].Value)"; appVersion = "$($_.Properties[1].Value)" } })
$svc = Get-Ev 'System' 'Service Control Manager' @(7031, 7034)
$svcTop = @($svc | Group-Object { "$($_.Properties[0].Value)" } | Sort-Object Count -Descending | Select-Object -First 8 | ForEach-Object { [ordered]@{ service = $_.Name; count = $_.Count; last = T $_.Group[0] } })
$wu = Get-Ev 'System' 'Microsoft-Windows-WindowsUpdateClient' 20
$wuList = @($wu | Select-Object -First 15 | ForEach-Object { [ordered]@{ time = T $_; message = Msg $_ 400 } })

$dumpDir = Join-Path $env:SystemRoot 'Minidump'
$dumps = @(Get-ChildItem $dumpDir -Filter *.dmp -ErrorAction SilentlyContinue)

$r.events = [ordered]@{
    shutdowns = @($shut | Sort-Object { $_.date + ' ' + $_.time })
    bsods = $bsods
    whea = [ordered]@{ count = $whea.Count; byId = $wheaSamples; events = $wheaList }
    appCrashes = [ordered]@{ count = $crashes.Count; top = $topCrash }
    appCrashList = $crashList
    appHangs = $hangs.Count
    appHangList = $hangList
    serviceCrashes = [ordered]@{ count = $svc.Count; top = $svcTop }
    updateFailures = [ordered]@{ count = $wu.Count; list = $wuList }
    minidumpFiles = @($dumps | Sort-Object LastWriteTime -Descending | Select-Object -First 15 | ForEach-Object { [ordered]@{ name = $_.Name; date = $_.LastWriteTime.ToString('yyyy-MM-dd HH:mm'); sizeKB = [math]::Round($_.Length / 1KB, 0) } })
    minidumps = $dumps.Count
    minidumpsRecent = @($dumps | Where-Object { $_.LastWriteTime -ge $since }).Count
}

# ---------------- Confiabilidade ----------------
$r.stability = $null
try {
    $st = Get-CimInstance Win32_ReliabilityStabilityMetrics -ErrorAction Stop | Sort-Object TimeGenerated -Descending | Select-Object -First 1
    if ($st) { $r.stability = [math]::Round($st.SystemStabilityIndex, 1) }
} catch {}

# ---------------- Drivers / dispositivos ----------------
$r.devices = @(Get-CimInstance Win32_PnPEntity -Filter 'ConfigManagerErrorCode<>0' | Where-Object { $_.ConfigManagerErrorCode -notin 22, 24, 45 } | ForEach-Object {
    [ordered]@{ name = S $_.Name; code = $_.ConfigManagerErrorCode; cls = S $_.PNPClass; id = S $_.PNPDeviceID; manufacturer = S $_.Manufacturer; service = S $_.Service }
})

# ---------------- Inicializacao / seguranca / processos ----------------
$startup = @(Get-CimInstance Win32_StartupCommand | ForEach-Object { S $_.Name } | Sort-Object -Unique)
$r.startup = $startup
$r.startupCount = $startup.Count

$r.antivirus = @(Get-CimInstance -Namespace root/SecurityCenter2 AntiVirusProduct | ForEach-Object {
    $hexs = '{0:x6}' -f [int]$_.productState
    [ordered]@{ name = S $_.displayName; enabled = ($hexs.Substring(2, 2) -in '10', '11'); updated = ($hexs.Substring(4, 2) -eq '00') }
})

$r.topProcesses = @(Get-Process | Group-Object ProcessName | ForEach-Object {
    [ordered]@{ name = $_.Name; memMB = [math]::Round(($_.Group | Measure-Object WorkingSet64 -Sum).Sum / 1MB, 0) }
} | Sort-Object { $_.memMB } -Descending | Select-Object -First 6)

# ---------------- Programas instalados ----------------
$r.programs = @(Get-Programs | Sort-Object { $_.name })

[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
$r | ConvertTo-Json -Depth 8 -Compress
