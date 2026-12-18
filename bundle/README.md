# bundle/

Componentes de terceiros embutidos no executável. Os binários não ficam versionados: rode `scripts/fetch-bundle.sh`, que baixa cada um da fonte oficial e confere o SHA-256.

- `bundle/lhm/`: DLLs do LibreHardwareMonitorLib (MPL-2.0)
- `bundle/tools/lhm-gui.zip`: LibreHardwareMonitor (MPL-2.0)
- `bundle/tools/windirstat.zip`: WinDirStat (GPL)
- `bundle/tools/bluescreenview.zip`: BlueScreenView (NirSoft, freeware redistribuível sem modificação)

Ferramentas sem permissão de redistribuição (Sysinternals, CPU-Z, AdwCleaner), além de Bulk Crap Uninstaller, .NET Framework 4.8 e PawnIO, não entram no executável: o programa baixa das fontes oficiais quando o usuário pede. Detalhes em `THIRD_PARTY_NOTICES.md`.
