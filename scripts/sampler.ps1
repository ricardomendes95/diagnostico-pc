# Amostrador do teste de energia: imprime uma linha JSON por amostra ate ser encerrado. Somente ASCII.
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
while ($true) {
    $p = Get-CimInstance Win32_PerfFormattedData_Counters_ProcessorInformation -Filter "Name='_Total'"
    $b = Get-CimInstance -Namespace root/wmi BatteryStatus | Select-Object -First 1
    $hw = Get-HwTemps
    $o = [ordered]@{
        perfPct = if ($p) { [double]$p.PercentProcessorPerformance } else { $null }
        baseMHz = if ($p) { [double]$p.ProcessorFrequency } else { $null }
        utilPct = if ($p) { [double]$p.PercentProcessorUtility } else { $null }
        tempC = $hw.cpuTempC
        cpuPowerW = $hw.cpuPowerW
        gpuTempC = $hw.gpuTempC
        gpuPowerW = $hw.gpuPowerW
        v12 = $hw.v12
        v5 = $hw.v5
        v33 = $hw.v33
        sensorSource = $hw.source
        battery = [bool]$b
        ac = if ($b) { [bool]$b.PowerOnline } else { $null }
        charging = if ($b) { [bool]$b.Charging } else { $null }
        chargeRate = if ($b) { [int]$b.ChargeRate } else { $null }
        dischargeRate = if ($b) { [int]$b.DischargeRate } else { $null }
        remaining = if ($b) { [int]$b.RemainingCapacity } else { $null }
        voltage = if ($b) { [int]$b.Voltage } else { $null }
    }
    [Console]::Out.WriteLine(($o | ConvertTo-Json -Compress))
    [Console]::Out.Flush()
    Start-Sleep -Milliseconds 1200
}
