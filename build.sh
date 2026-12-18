#!/usr/bin/env bash
# Gera dist/DiagnosticoPC.exe. O JavaScript da interface é convertido para navegadores antigos
# (Edge legado e Chrome antigos do Windows 10) com o esbuild.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p web/dist dist
python3 - <<'PY'
import re, subprocess
src = open('web/index.html', encoding='utf-8').read()
m = re.search(r'<script>([\s\S]*)</script>', src)
js = subprocess.run(['npx', '--yes', 'esbuild@0.24.2', '--loader=js', '--target=es2017,edge18,chrome61,firefox60', '--charset=utf8'],
                    input=m.group(1), capture_output=True, text=True, check=True).stdout
open('web/dist/index.html', 'w', encoding='utf-8').write(src[:m.start(1)] + js + src[m.end(1):])
PY
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/DiagnosticoPC.exe .
echo "dist/DiagnosticoPC.exe"
