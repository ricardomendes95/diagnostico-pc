# Avisos de software de terceiros

O código do Diagnóstico PC é MIT (ver `LICENSE`). O programa usa as ferramentas abaixo, cada uma sob a licença de seus autores. Nada de terceiros fica versionado neste repositório.

| Ferramenta | Licença | Como é entregue |
|---|---|---|
| LibreHardwareMonitor / LibreHardwareMonitorLib v0.9.6 | MPL-2.0 | Embutida (baixada no build por `scripts/fetch-bundle.sh`) |
| WinDirStat v2.9.3 | GPL-3.0 | Embutida (idem) |
| BlueScreenView (NirSoft) | Freeware, redistribuição permitida sem modificação | Embutida (idem) |
| Bulk Crap Uninstaller v6.2.0 | Apache-2.0 | Baixada na primeira vez que o usuário abre |
| Autoruns, Process Explorer, TCPView (Sysinternals) | Licença Microsoft Sysinternals, sem redistribuição | Baixada de `live.sysinternals.com` na primeira vez que o usuário abre |
| Malwarebytes AdwCleaner | Proprietária, sem redistribuição | Baixada de `adwcleaner.malwarebytes.com` na primeira vez que o usuário abre |
| CPU-Z (CPUID) | Proprietária, sem redistribuição | Não é baixada: o botão abre a página oficial `cpuid.com` |
| .NET Framework 4.8 (Microsoft) | Licença Microsoft | Baixada de `go.microsoft.com` só se o usuário clicar em instalar (SHA-256 conferido) |
| PawnIO 2.2.0 (driver de sensores) | GPL-2.0 (driver) | Baixada do GitHub oficial só se o usuário clicar em instalar (SHA-256 conferido) |

As ferramentas baixadas em tempo de execução ficam em `%LOCALAPPDATA%\DiagnosticoPC\tools`. Os downloads com versão fixa têm o SHA-256 conferido; as da Sysinternals e do AdwCleaner são sempre a versão atual publicada pelo fabricante, via HTTPS.

Os arquivos embutidos mantêm suas licenças e avisos originais (dentro dos respectivos pacotes). Código-fonte: LibreHardwareMonitor (github.com/LibreHardwareMonitor/LibreHardwareMonitor), WinDirStat (github.com/windirstat/windirstat).
