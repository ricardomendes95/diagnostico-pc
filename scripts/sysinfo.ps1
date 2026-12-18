# Informacoes para o suporte: licenca, BitLocker, Wi-Fi e programas. $Part e definido antes.
# Saida: JSON no stdout. Somente ASCII.
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
$r = [ordered]@{}

function Decode-Key($id) {
    if (-not $id -or $id.Length -lt 67) { return $null }
    $key = [byte[]]$id[52..66]
    $isWin8 = [int]([math]::Floor($key[14] / 6)) -band 1
    $key[14] = ($key[14] -band 0xF7) -bor (($isWin8 -band 2) * 4)
    $chars = 'BCDFGHJKMPQRTVWXY2346789'
    $out = ''; $last = 0
    for ($i = 24; $i -ge 0; $i--) {
        $cur = 0
        for ($x = 14; $x -ge 0; $x--) {
            $cur = $cur * 256 + $key[$x]
            $key[$x] = [byte][math]::Floor($cur / 24)
            $cur = $cur % 24
        }
        $out = $chars[$cur] + $out
        $last = $cur
    }
    if ($isWin8 -eq 1) { $s = $out.Substring(1); $out = $s.Insert($last, 'N') }
    ($out.Substring(0, 5), $out.Substring(5, 5), $out.Substring(10, 5), $out.Substring(15, 5), $out.Substring(20, 5)) -join '-'
}

if ($Part -eq 'license') {
    $os = Get-CimInstance Win32_OperatingSystem
    $cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    $lp = Get-CimInstance SoftwareLicensingProduct -Filter "ApplicationID='55c92734-d682-4d71-983e-d6ec3f16059f' AND PartialProductKey IS NOT NULL" | Select-Object -First 1
    $svc = Get-CimInstance SoftwareLicensingService
    $status = @{ 0 = 'Sem licenca'; 1 = 'Ativado'; 2 = 'Periodo de carencia (OOB)'; 3 = 'Carencia (hardware alterado)'; 4 = 'Carencia (nao original)'; 5 = 'Notificacao (nao ativado)'; 6 = 'Carencia estendida' }
    $r.os = "$($os.Caption)"
    $r.version = "$($cv.DisplayVersion) (build $($cv.CurrentBuild).$($cv.UBR))"
    $r.installDate = $os.InstallDate.ToString('yyyy-MM-dd')
    $r.activated = ($lp.LicenseStatus -eq 1)
    $r.status = $status[[int]$lp.LicenseStatus]
    $r.channel = "$($lp.ProductKeyChannel)"
    $r.description = "$($lp.Description)"
    $r.partialKey = "$($lp.PartialProductKey)"
    $r.installedKey = Decode-Key $cv.DigitalProductId
    $r.oemKey = "$($svc.OA3xOriginalProductKey)"
    $r.oemKeyDesc = "$($svc.OA3xOriginalProductKeyDescription)"
    # Office
    $r.office = @(Get-CimInstance SoftwareLicensingProduct -Filter "ApplicationID='0ff1ce15-a989-479d-af46-f275c6370663' AND PartialProductKey IS NOT NULL" | ForEach-Object {
        [ordered]@{ name = "$($_.Name)"; partialKey = "$($_.PartialProductKey)"; activated = ($_.LicenseStatus -eq 1) }
    })
}

if ($Part -eq 'bitlocker') {
    $ns = 'root\cimv2\security\microsoftvolumeencryption'
    $r.volumes = @(Get-CimInstance -Namespace $ns -ClassName Win32_EncryptableVolume | ForEach-Object {
        $v = $_
        $prot = (Invoke-CimMethod -InputObject $v -MethodName GetProtectionStatus).ProtectionStatus
        $conv = Invoke-CimMethod -InputObject $v -MethodName GetConversionStatus
        $ids = (Invoke-CimMethod -InputObject $v -MethodName GetKeyProtectors -Arguments @{ KeyProtectorType = [uint32]3 }).VolumeKeyProtectorID
        $keys = @(foreach ($id in @($ids)) {
            if (-not $id) { continue }
            [ordered]@{ id = "$id"; password = "$((Invoke-CimMethod -InputObject $v -MethodName GetKeyProtectorNumericalPassword -Arguments @{ VolumeKeyProtectorID = $id }).NumericalPassword)" }
        })
        [ordered]@{
            drive = "$($v.DriveLetter)"
            protection = [int]$prot  # 0 desligada, 1 ligada, 2 desconhecida (bloqueado)
            conversion = [int]$conv.ConversionStatus  # 0 descriptografado, 1 criptografado, 2-5 em andamento
            percent = [int]$conv.EncryptionPercentage
            keys = $keys
        }
    })
    $r.available = ($r.volumes.Count -gt 0)
}

if ($Part -eq 'wifi') {
    $tmp = Join-Path $env:TEMP ('wlan-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp -Force | Out-Null
    netsh wlan export profile key=clear folder="$tmp" | Out-Null
    $r.profiles = @(Get-ChildItem $tmp -Filter *.xml | ForEach-Object {
        [xml]$x = Get-Content -LiteralPath $_.FullName -Raw
        $sec = $x.WLANProfile.MSM.security
        [ordered]@{
            name = "$($x.WLANProfile.name)"
            auth = "$($sec.authEncryption.authentication)"
            password = "$($sec.sharedKey.keyMaterial)"
            auto = ("$($x.WLANProfile.connectionMode)" -eq 'auto')
        }
    } | Sort-Object { $_.name })
    Remove-Item $tmp -Recurse -Force
    $cur = netsh wlan show interfaces | Select-String '^\s+SSID\s+:\s+(.+)$' | Select-Object -First 1
    $r.current = if ($cur) { $cur.Matches[0].Groups[1].Value.Trim() } else { '' }
}

if ($Part -eq 'programs') {
    $r.programs = @(Get-Programs | Sort-Object { $_.name })
}

[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
$r | ConvertTo-Json -Depth 6 -Compress
