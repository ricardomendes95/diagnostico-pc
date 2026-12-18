# Teste de conexao em camadas. Saida: JSON no stdout. Somente ASCII.
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
$r = [ordered]@{}

function Ping-Host($h) {
    $p = New-Object System.Net.NetworkInformation.Ping
    $ok = 0; $times = @()
    for ($i = 0; $i -lt 4; $i++) {
        try { $rep = $p.Send($h, 1500); if ($rep.Status -eq 'Success') { $ok++; $times += $rep.RoundtripTime } } catch {}
    }
    [ordered]@{ host = $h; sent = 4; received = $ok; avgMs = if ($times.Count) { [math]::Round(($times | Measure-Object -Average).Average, 0) } else { $null } }
}

$phys = @(Get-NetAdapter -Physical | ForEach-Object { $_.InterfaceIndex })
$cfgs = @(Get-NetIPConfiguration | Where-Object { $_.NetAdapter.Status -eq 'Up' -and $phys -contains $_.InterfaceIndex })
$r.adapters = @($cfgs | ForEach-Object {
    [ordered]@{
        name = $_.InterfaceAlias
        desc = $_.InterfaceDescription
        ipv4 = @($_.IPv4Address | ForEach-Object { $_.IPAddress })
        gateway = @($_.IPv4DefaultGateway | ForEach-Object { $_.NextHop } | Where-Object { $_ })
        dns = @($_.DNSServer | Where-Object { $_.AddressFamily -eq 2 } | ForEach-Object { $_.ServerAddresses })
        speed = "$($_.NetAdapter.LinkSpeed)"
        mac = "$($_.NetAdapter.MacAddress)"
        wifi = ("$($_.NetAdapter.PhysicalMediaType)" -match '802\.11' -or "$($_.InterfaceDescription)" -match 'Wi-?Fi|Wireless|WLAN')
    }
})
$r.allAdapters = @(Get-NetAdapter -Physical | ForEach-Object { [ordered]@{ name = $_.Name; desc = $_.InterfaceDescription; status = "$($_.Status)" } })

$gw = $null
foreach ($a in $r.adapters) { if (-not $gw -and $a.gateway.Count) { $gw = $a.gateway[0] } }
$r.apipa = @($r.adapters | Where-Object { @($_.ipv4 | Where-Object { $_ -like '169.254.*' }).Count -gt 0 }).Count -gt 0

$r.pingGateway = if ($gw) { Ping-Host $gw } else { $null }
$r.pingInternet = Ping-Host '8.8.8.8'
$r.pingInternet2 = Ping-Host '1.1.1.1'

$sw = [Diagnostics.Stopwatch]::StartNew()
$dnsOk = $false
try { $res = Resolve-DnsName -Name 'www.google.com' -Type A -DnsOnly -NoHostsFile -ErrorAction Stop; $dnsOk = [bool]$res } catch {}
$r.dns = [ordered]@{ ok = $dnsOk; ms = $sw.ElapsedMilliseconds }

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$httpOk = $false
try { $w = Invoke-WebRequest 'https://www.google.com/generate_204' -UseBasicParsing -TimeoutSec 8 -ErrorAction Stop; $httpOk = ($w.StatusCode -lt 400) } catch {}
$r.https = $httpOk

$wl = (netsh wlan show interfaces) -join "`n"
$sig = [regex]::Match($wl, '(\d{1,3})\s*%')
$ssid = [regex]::Match($wl, '(?m)^\s*SSID\s*:\s*(.+)$')
$r.wifi = if ($sig.Success) { [ordered]@{ signalPct = [int]$sig.Groups[1].Value; ssid = $ssid.Groups[1].Value.Trim() } } else { $null }

$is = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
$r.proxy = if ($is.ProxyEnable -eq 1) { "$($is.ProxyServer)" } else { $null }

[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
$r | ConvertTo-Json -Depth 6 -Compress
