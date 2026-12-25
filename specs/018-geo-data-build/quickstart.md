# Quickstart: validação manual da Construção de Dados Geográficos

**Feature**: `018-geo-data-build` | **Data**: 2026-12-24

Checklist manual, com o binário real, o GDAL real e a rede real, para
conferir as três histórias: construir o híbrido + elevação num comando
(História 1), estilos e `--only` (História 2), procedência, avisos e
cache (História 3). Não há teste automatizado de ponta a ponta; ver
`plan.md`. Contrato: [`contracts/geodata-build.md`](./contracts/geodata-build.md).
Os valores marcados **(anotar)** são conferidos na execução.

Esta é a única validação do projeto que precisa de rede — e só nos itens
do `build`. Os demais comandos são conferidos offline de propósito
(item 8).

## Pré-requisitos

- **GDAL ≥ 3.0** instalado (`gdalwarp` e `gdaldem` no `PATH`):
  macOS `brew install gdal`; Debian/Ubuntu `apt install gdal-bin`;
  Windows OSGeo4W ou `winget install OSGeo.GDAL`. Confira com
  `gdalwarp --version`.
- Rede disponível para os itens 2–7 (STAC Earth Search, Overpass,
  bucket do Copernicus DEM — nenhum pede chave de API).

```sh
make build
BIN=$PWD/bin/sobrevoo
SVHOME=$(mktemp -d)
sv() { HOME=$SVHOME $BIN "$@"; }
TRACK=specs/003-camera-path-planning/amostras/pedalada.gpx

gdalwarp --version   # esperado: GDAL 3.x
sv geodata list      # esperado: registro vazio ("No geo data registered.")
```

O `HOME` isolado garante que registro, dados e cache desta validação não
tocam os do usuário: tudo nasce em `$SVHOME/.sobrevoo/`.

## 1. Sem GDAL, recusa acionável e nada baixado (História 1, cenário 3)

```sh
# PATH sem o GDAL (ajuste o diretório conforme a instalação):
PATH=/usr/bin:/bin HOME=$SVHOME $BIN geodata build $TRACK --name pedalada; echo "código: $?"
# esperado: 60, mensagem nomeando o binário que falta e a dica de instalação

ls $SVHOME/.sobrevoo/ 2>/dev/null   # esperado: nenhum dado/cache criado pela recusa
sv geodata list                     # esperado: continua vazio; outros comandos não precisam de GDAL
```

**(anotar)**: a mensagem cita `gdalwarp`/`gdaldem` e como instalar, e a
recusa é imediata (antes de qualquer download — SC-002).

## 2. Construir o padrão: híbrido + elevação (História 1, cenários 1–2)

```sh
sv geodata build $TRACK --name pedalada; echo "código: $?"
# esperado: 0; progresso por estágio em stderr; resumo em stdout com área,
# cena (id, data, nuvem) e os dois arquivos registrados

sv geodata list
# esperado: "pedalada (base map): ..." e "pedalada-elevation (elevation): ...",
# cada um com a procedência entre colchetes

ls -lh $SVHOME/.sobrevoo/data/
# esperado: pedalada.mbtiles e pedalada-elevation.tif

sv geodata check $TRACK
# esperado: cobertura completa de mapa base e de elevação, sem passo manual
```

**(anotar)**: id/data/nuvem da cena escolhida; a área do resumo é a caixa
do trajeto + 6 km de margem; `check` relata cobertura completa (SC-001).

## 3. Recusas sem `--force`: nome usado e área já coberta (História 1, cenários 4–5)

```sh
sv geodata build $TRACK --name pedalada; echo "código: $?"
# esperado: 8 (nome já usado), recusa imediata, sem download

sv geodata build $TRACK --name outro-nome; echo "código: $?"
# esperado: 63 (área já coberta), nomeando a fonte e o tipo já cobertos
# — inclusive a elevação: a extensão registrada dela é exata, sem o
# deslocamento de meio pixel do DEM PixelIsPoint

# arquivo de destino já existente, sem entrada no registro:
sv geodata remove pedalada
sv geodata build $TRACK --name pedalada --only base-map; echo "código: $?"
# esperado: 63, nomeando o arquivo pedalada.mbtiles que já existe;
# sem --force ele não é sobrescrito em silêncio

# área acima do teto de 100.000 km²:
sv geodata build $TRACK --name enorme --margin 200; echo "código: $?"
# esperado: 59 (pedido inválido), dizendo o tamanho da área e o teto,
# antes de qualquer download

sv geodata build $TRACK --name pedalada --force; echo "código: $?"
# esperado: 0; arquivos sobrescritos e entradas substituídas
```

**(anotar)**: as duas recusas são imediatas (nenhum estágio de download
no progresso); com `--force`, a construção roda e a procedência em
`geodata list` é a nova.

## 4. Estilos e `--only` (História 2)

```sh
sv geodata build $TRACK --name so-satelite --style satellite --only base-map --force
# esperado: só o mapa registrado; resumo sem aviso de vias (nada desenhado)

sv geodata build $TRACK --name so-ruas --style map --only base-map --force
# esperado: só o mapa registrado; nenhuma linha de cena no resumo;
# nenhum arquivo de elevação novo em $SVHOME/.sobrevoo/data/

sv geodata build $TRACK --name so-relevo --only elevation --force
# esperado: só "so-relevo-elevation" registrado; nenhum download de cena/vetor;
# o resumo não traz linha de estilo (não houve mapa base)

sv geodata build $TRACK --name sem-rotulos --labels none --only base-map --force
# esperado: mapa híbrido sem nomes de lugares

sv geodata list   # esperado: exatamente as entradas pedidas, nada a mais
ls $SVHOME/.sobrevoo/data/
```

**(anotar)**: cada `--only` registrou só a metade pedida (SC-004); o
estilo `map` não procurou cena; confira visualmente um tile de cada
estilo (ou rode `fly` curto com `--base-map so-ruas` e com
`--base-map so-satelite`) — satélite limpo, ruas sobre sombreado, híbrido
com ruas e nomes por cima da foto.

## 5. Procedência e atribuição (História 3, cenário 1)

```sh
sv geodata list
# esperado: entradas construídas com "[built by geodata build: ...]";
# nenhuma entrada manual nesta validação — registre uma à mão e confira
# que ela continua sem colchetes:
sv geodata register $SVHOME/.sobrevoo/data/pedalada.mbtiles --name manual
sv geodata list   # "manual" sem procedência; as construídas, com

# atribuição no metadata do MBTiles (se houver sqlite3 à mão):
sqlite3 $SVHOME/.sobrevoo/data/pedalada.mbtiles \
  "select value from metadata where name='attribution';"
# esperado: "Contains modified Copernicus Sentinel data <ano> · © OpenStreetMap contributors"
# (ou equivalente composto pelo estilo)
```

**(anotar)**: a procedência nomeia cena, data e estilo; a atribuição do
estilo `map` cita OpenStreetMap + Copernicus DEM, e a do `satellite`, só
Sentinel (research item 2).

## 6. Avisos sem falha e cache reaproveitado (História 3, cenários 2–4)

```sh
# teto de nuvem alto força aceitar cena nublada, se houver uma cobrindo:
sv geodata build $TRACK --name nublado --max-cloud 90 --only base-map --force
# esperado: sucesso (0); se a cena escolhida passar de 10% de nuvem,
# uma linha "Warning: ..." nomeando a nuvem — sem falhar o comando

ls $SVHOME/.sobrevoo/cache/
# esperado: a resposta da Overpass guardada por hash da área (+ cache do GDAL)

time sv geodata build $TRACK --name pedalada --force
# esperado: bem mais rápido que o item 2 — vetores vêm do cache local
```

**(anotar)**: tempo da primeira construção (item 2) vs. esta; aviso de
nuvem presente quando a cena passa de 10% (se a melhor cena estiver
limpa, anote a nuvem dela e considere o cenário coberto pelo teste
automatizado T042). Área com menos de 20 vias é difícil de forçar com o
trajeto de exemplo — o aviso de vias esparsas é coberto por T042; se
quiser vê-lo ao vivo, use um trajeto rural/remoto qualquer.

## 7. Interrupção e falha parcial (História 1, cenário 7; História 3, cenário 5)

```sh
# interromper no meio (Ctrl+C durante um estágio de download/construção):
sv geodata build $TRACK --name interrompido --margin 30 --force
# Ctrl+C; depois:
echo "código: $?"        # esperado: 64
sv geodata list          # esperado: nada incompleto registrado sob "interrompido*"
ls $SVHOME/.sobrevoo/data/   # nenhum arquivo parcial com esse nome

# falha parcial: teto de nuvem impossível recusa o mapa, mantém a elevação
sv geodata build $TRACK --name sem-cena --max-cloud 0 --force; echo "código: $?"
# esperado: 62, mensagem dizendo que a elevação ficou registrada
sv geodata list   # esperado: "sem-cena-elevation" presente, "sem-cena" ausente
```

**(anotar)**: a mensagem do erro de cena nomeia a elevação registrada
(SC-005); rodar de novo com `--only base-map` e teto normal completa o
par sem reconstruir a elevação.

## 8. Todo o resto continua offline e sem GDAL (FR-003, FR-020, SC-009)

```sh
# sem rede (desligue o Wi-Fi ou rode num ambiente isolado) e sem GDAL no PATH:
PATH=/usr/bin:/bin HOME=$SVHOME $BIN geodata check $TRACK
PATH=/usr/bin:/bin HOME=$SVHOME $BIN inspect $TRACK
# esperado: os dois funcionam exatamente como antes desta etapa
```

**(anotar)**: nenhum comando além do `build` procurou rede ou GDAL.

## Limpeza

```sh
rm -rf $SVHOME
```
