# Diagnóstico PC

Programa para Windows que diagnostica o computador de ponta a ponta e gera um laudo: hardware, discos (SMART), temperaturas e tensões, bateria, estabilidade, drivers, segurança e programas. Um único `.exe`, sem instalação; a interface abre em janela própria.

## O que faz

- **Diagnóstico**: laudo com pontos de atenção (erros de disco, WHEA, telas azuis, superaquecimento, bateria desgastada), salvo, impresso ou copiado.
- **Limpeza**: temporários, caches, Windows Update e navegadores.
- **Testes**: memória, disco, estresse e consumo de energia.
- **Rede**: teste em camadas (placa, roteador, internet, DNS, HTTPS) e reset da pilha de rede.
- **Reparos e sistema**: SFC/DISM, licença do Windows e Office, BitLocker, análise de telas azuis, backup de drivers.
- **Ferramentas**: atalhos do Windows e utilitários de terceiros (Autoruns, Process Explorer, TCPView, AdwCleaner, WinDirStat, BCU, entre outros).

## Download

Baixe `DiagnosticoPC-<versão>-windows-x64.exe` na [página de releases](https://github.com/ricardomendes95/diagnostico-pc/releases/latest) e execute como administrador (Windows 10 ou 11, 64 bits).

Por questão de licença, as ferramentas de terceiros que não podem ser redistribuídas (Sysinternals, AdwCleaner, Bulk Crap Uninstaller) são baixadas do site oficial na primeira vez que você as abre, ficando em `%LOCALAPPDATA%\DiagnosticoPC\tools`. Sem internet, o programa avisa e as demais funções continuam funcionando. Veja `THIRD_PARTY_NOTICES.md`.

## Capturas

![Diagnóstico](docs/imagens/diagnostico.jpg)
![Limpeza](docs/imagens/limpeza.png)
![Sistema](docs/imagens/sistema.jpg)

## Compilar

Requer Go, Node (para o esbuild) e Python 3.

```bash
./scripts/fetch-bundle.sh   # baixa os componentes redistribuíveis para bundle/
./build.sh                  # gera dist/DiagnosticoPC.exe
```

## Licença

MIT para o código deste repositório. Componentes de terceiros mantêm as próprias licenças (`THIRD_PARTY_NOTICES.md`).
