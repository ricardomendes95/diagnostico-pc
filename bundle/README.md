# bundle/

Ferramentas de terceiros usadas pelo diagnóstico. Os binários não ficam versionados (tamanho e licença), então baixe cada um no site oficial e coloque na pasta indicada.

## Instaladores e runtimes (raiz de `bundle/`)

- `PawnIO_setup.exe`: driver PawnIO usado pelos sensores de hardware. Baixar do projeto PawnIO.
- `ndp48-x86-x64-allos-enu.exe`: Microsoft .NET Framework 4.8 (instalador offline). Baixar do site da Microsoft.

## `bundle/lhm/`

Bibliotecas do LibreHardwareMonitorLib (DLLs como `LibreHardwareMonitorLib.dll`, `HidSharp.dll`, `RAMSPDToolkit-NDD.dll` e dependências do .NET). Baixar a release do LibreHardwareMonitor e copiar as DLLs.

## `bundle/tools/`

Utilitários portáteis:

- `adwcleaner.exe`: AdwCleaner (Malwarebytes)
- `autoruns.exe`: Autoruns (Sysinternals)
- `procexp.exe`: Process Explorer (Sysinternals)
- `tcpview.exe`: TCPView (Sysinternals)
- `bcu.zip`: Bulk Crap Uninstaller
- `bluescreenview.zip`: BlueScreenView (NirSoft)
- `cpuz.zip`: CPU-Z
- `lhm-gui.zip`: LibreHardwareMonitor (versão GUI)
- `windirstat.zip`: WinDirStat

Baixe sempre pelo site oficial de cada projeto e confira a assinatura/hash antes de usar.
