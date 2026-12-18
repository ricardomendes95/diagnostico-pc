#!/usr/bin/env bash
# Baixa de fontes oficiais, conferindo o SHA-256, os componentes de terceiros que PODEM ser
# redistribuídos e que vão embutidos no executável (pasta bundle/, fora do git).
# As demais ferramentas (Sysinternals, CPU-Z, AdwCleaner, BCU, .NET, PawnIO) são baixadas em
# tempo de execução pelo próprio programa; ver THIRD_PARTY_NOTICES.md.
set -euo pipefail
cd "$(dirname "$0")/.."

LHM_URL="https://github.com/LibreHardwareMonitor/LibreHardwareMonitor/releases/download/v0.9.6/LibreHardwareMonitor.zip"
LHM_SHA="086d9f1b5a99e643edc2cfaaac16051685b551e4c5ac0b32a57c58c0e529c001"
WDS_URL="https://github.com/windirstat/windirstat/releases/download/release/v2.9.3/WinDirStat.zip"
WDS_SHA="c980fee14389eb3a160415b0a07361900f3630f232501884863fec40f369a4a4"
BSV_URL="https://www.nirsoft.net/utils/bluescreenview.zip"
BSV_SHA="15ba3b0ca0a1ff21e89715da52ecc5918177b97ce40903d299fd591909e7b3ab"

mkdir -p bundle/lhm bundle/tools

fetch() { # url sha destino
  local url="$1" sha="$2" dst="$3"
  curl -fsSL --retry 3 -A "Mozilla/5.0" -o "$dst" "$url"
  echo "$sha  $dst" | sha256sum -c - >/dev/null || { echo "SHA-256 diferente em $url" >&2; rm -f "$dst"; exit 1; }
  echo "ok  $dst"
}

fetch "$LHM_URL" "$LHM_SHA" bundle/tools/lhm-gui.zip
fetch "$WDS_URL" "$WDS_SHA" bundle/tools/windirstat.zip
fetch "$BSV_URL" "$BSV_SHA" bundle/tools/bluescreenview.zip

# DLLs do LibreHardwareMonitorLib (sem a interface gráfica nem os recursos de idiomas)
python3 -I - <<'PY'
import zipfile
skip = {'Aga.Controls.dll', 'OxyPlot.dll', 'OxyPlot.WindowsForms.dll', 'Microsoft.Win32.TaskScheduler.dll'}
z = zipfile.ZipFile('bundle/tools/lhm-gui.zip')
n = 0
for i in z.infolist():
    if '/' in i.filename or not i.filename.endswith('.dll') or i.filename in skip:
        continue
    open('bundle/lhm/' + i.filename, 'wb').write(z.read(i))
    n += 1
print('ok  bundle/lhm (%d DLLs)' % n)
PY
