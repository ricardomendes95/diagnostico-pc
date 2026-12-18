# Lista de programas instalados (todas as arquiteturas e usuarios carregados). Somente ASCII.
function Get-Programs {
    $keys = @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall', 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall')
    Get-ChildItem 'Registry::HKEY_USERS' -ErrorAction SilentlyContinue | Where-Object { $_.PSChildName -match '^S-1-5-21-[\d-]+$' } | ForEach-Object {
        $keys += "Registry::HKEY_USERS\$($_.PSChildName)\Software\Microsoft\Windows\CurrentVersion\Uninstall"
    }
    $seen = @{}
    foreach ($k in $keys) {
        Get-ChildItem $k -ErrorAction SilentlyContinue | ForEach-Object {
            $p = Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue
            if (-not $p.DisplayName -or $p.SystemComponent -eq 1 -or $p.ParentKeyName -or $p.ReleaseType -match 'Update|Hotfix') { return }
            $id = "$($p.DisplayName)|$($p.DisplayVersion)"
            if ($seen[$id]) { return }
            $seen[$id] = $true
            $d = "$($p.InstallDate)"
            $date = if ($d -match '^(\d{4})(\d{2})(\d{2})$') { "$($Matches[1])-$($Matches[2])-$($Matches[3])" } else { '' }
            [ordered]@{
                name = "$($p.DisplayName)".Trim()
                version = "$($p.DisplayVersion)"
                publisher = "$($p.Publisher)".Trim()
                date = $date
                sizeMB = if ($p.EstimatedSize) { [math]::Round([double]$p.EstimatedSize / 1024, 0) } else { $null }
            }
        }
    }
}
