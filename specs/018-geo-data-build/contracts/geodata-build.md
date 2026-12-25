# Contrato de CLI: `sobrevoo geodata build`

**Feature**: `018-geo-data-build` | **Data**: 2026-12-24

Comando novo, filho de `geodata`, que expõe `GeoDataService.Build`
(`data-model.md`). É o único comando do Sobrevoo que acessa a rede, e só
porque o usuário o invocou explicitamente (constituição 1.4.0,
Princípios IV e V). Os contratos existentes de
`register|list|remove|check|slice|clear|elevation` permanecem válidos —
com um acréscimo em `list`, documentado no fim deste arquivo.

```text
sobrevoo geodata build <track.gpx> --name <nome> [--style hybrid|satellite|map]
    [--only both|base-map|elevation] [--labels places|none]
    [--margin <km>] [--max-cloud <percent>] [--force]
```

Um argumento posicional: o arquivo do trajeto GPS, aberto pela CLI e
passado como `io.Reader` ao serviço — o mesmo padrão de `geodata check`.
Erro de flag (flag desconhecida, valor não numérico) é erro de uso
(código 2), pelo mesmo `SetFlagErrorFunc` dos outros comandos.
Interrupção (Ctrl+C/`SIGTERM`) usa o mesmo `interruptContext` de
`fly`/`render all`/`video`.

## Flags

| Flag | Formato | Padrão | Efeito |
|---|---|---|---|
| `--name <nome>` | texto, obrigatório | — | Nome do mapa base registrado; a elevação registra como `<nome>-elevation`. Também nomeia os arquivos gerados, então precisa ser utilizável como nome de arquivo (FR-017). |
| `--style` | `hybrid` \| `satellite` \| `map` | `hybrid` (configuração) | Estilo do mapa base (FR-006). |
| `--only` | `both` \| `base-map` \| `elevation` | `both` | O que construir e registrar (FR-007). |
| `--labels` | `places` \| `none` | `places` (configuração) | Nomes de lugares desenhados; sem efeito em `satellite` (FR-006). |
| `--margin <km>` | número ≥ 0 | `6` (configuração) | Margem em volta da caixa do trajeto limpo (FR-005). |
| `--max-cloud <percent>` | número 0–100 | `20` (configuração) | Teto de nuvem da busca de cena (FR-010). |
| `--force` | booleana | `false` | Sobrescreve arquivos e substitui entradas mesmo com nome usado ou área já coberta (FR-008, FR-009). |

## Arquivos gerados e entradas registradas

| O quê | Arquivo | Nome registrado |
|---|---|---|
| Mapa base | `~/.sobrevoo/data/<nome>.mbtiles` | `<nome>` |
| Elevação | `~/.sobrevoo/data/<nome>-elevation.tif` | `<nome>-elevation` |

Cache em `~/.sobrevoo/cache` (respostas da Overpass e cache de leitura
remota do GDAL) — acelerador, nunca registrado (FR-016). Remover a
entrada do registro nunca apaga o arquivo (FR-012).

## Saída (progresso, em `stderr`)

Uma linha por estágio, em inglês, conforme o trabalho avança — o resumo
final é que vai para `stdout`, para o comando continuar componível em
script:

```text
Checking the raster tool (GDAL 3.8.4)...
Cropping the elevation...
Registering ita-elevation...
Searching for a scene...
Downloading map features...
Warping satellite imagery...
Composing the base map...
Registering ita...
```

## Saída (sucesso, em `stdout`)

Resumo em inglês com a área, a cena usada, o que foi registrado e os
avisos (FR-015):

```text
Built geo data for area -13.7600,-40.1000 to -13.6400,-39.9800 (hybrid).
Scene: S2A_24LVA_20261130_0_L2A (2026-11-30, 4.2% cloud).
Registered base map "ita": /home/user/.sobrevoo/data/ita.mbtiles
Registered elevation "ita-elevation": /home/user/.sobrevoo/data/ita-elevation.tif
```

Com duas cenas complementares, a linha `Scene:` vira `Scenes:` e lista as
duas, cada uma com data e nuvem. Com `--only`, só a metade construída
aparece; no estilo `map`, não há linha de cena. Avisos vêm depois, um por
linha, prefixados com `Warning:` — e não mudam o código de saída:

```text
Warning: the best scene covering the area has 14.8% cloud cover; the base map may look washed out. Re-run with --force and a lower --max-cloud to try for a clearer scene.
Warning: only 7 roads are mapped in this area on OpenStreetMap; streets may look sparse.
```

**Código de saída**: `0`.

## Saída (erro)

A mensagem vai para `stderr`, prefixada com `error: `, como nos outros
comandos. Toda recusa da tabela abaixo — exceto download, cena e falha de
construção — acontece **antes de qualquer download** (SC-002). Quando uma
metade já ficou registrada e a outra falhou, a mensagem diz o que ficou
(FR-011):

```text
error: no Sentinel-2 scene below 20% cloud covers the area; re-run with a higher --max-cloud (the elevation "ita-elevation" was registered and is ready to use)
```

| Cenário | Erro sentinela do domínio | Código de saída |
|---|---|---|
| Pedido inválido: `--name` ausente/vazio/inutilizável como arquivo, `--style`/`--only`/`--labels` desconhecidos, `--margin` negativa, `--max-cloud` fora de 0–100 (FR-017) | `domain.ErrInvalidBuildRequest` | `59` |
| Área não construível: trajeto cruza o antimeridiano, ou a margem empurra a área para além dos polos (FR-005) | `domain.ErrInvalidBuildRequest` | `59` |
| GDAL ausente ou abaixo da versão mínima 3.0 (FR-004); a mensagem nomeia o binário que falta e a dica de instalação (`brew install gdal` / `apt install gdal-bin` / OSGeo4W) | `domain.ErrRasterToolUnavailable` | `60` |
| Serviço de dados abertos falhou: STAC, Overpass (após a nova tentativa) ou leitura remota do GDAL (FR-018); a mensagem nomeia o serviço | `domain.ErrGeoDataDownloadFailed` | `61` |
| Nenhuma cena — nem duas complementares — cobre a área abaixo do teto de nuvem (FR-010) | `domain.ErrNoSceneFound` | `62` |
| Sem `--force`, já há cobertura registrada e disponível da área para um tipo pedido (FR-009); a mensagem nomeia fonte e tipo | `domain.ErrGeoDataAlreadyCovered` | `63` |
| Interrompido pelo usuário (Ctrl+C/`SIGTERM`) (FR-019) | `domain.ErrGeoDataBuildInterrupted` | `64` |
| Falha de construção: processo do GDAL, desenho ou escrita (FR-018); a mensagem traz o rabo do `stderr` do processo quando há | `domain.ErrGeoDataBuildFailed` | `65` |
| Sem `--force`, nome já usado no registro — qualquer um dos dois nomes (FR-008) | `domain.ErrDataSourceNameAlreadyUsed` (existente) | `8` |
| Flag desconhecida ou valor malformado | erro de uso da CLI | `2` |
| Trajeto ilegível/ausente e demais erros já existentes do tratamento de trajeto | sentinelas existentes | códigos existentes |

## Códigos de saída novos

| Código | Erro sentinela | Quando |
|---|---|---|
| `59` | `ErrInvalidBuildRequest` | Pedido inválido ou área não construível. |
| `60` | `ErrRasterToolUnavailable` | GDAL ausente ou velho demais. |
| `61` | `ErrGeoDataDownloadFailed` | Download de dado aberto falhou. |
| `62` | `ErrNoSceneFound` | Nenhuma cena cobre a área. |
| `63` | `ErrGeoDataAlreadyCovered` | Área já coberta, sem `--force`. |
| `64` | `ErrGeoDataBuildInterrupted` | Interrompido pelo usuário. |
| `65` | `ErrGeoDataBuildFailed` | Construção falhou. |

Nenhum código existente muda de significado.

## Acréscimo em `geodata list`: procedência

Uma entrada com procedência (construída pelo `build`, FR-014) ganha o
sufixo ` [<procedência>]` na sua linha; entradas sem procedência são
listadas exatamente como hoje:

```text
ita (base map): -13.7650,-40.1050 to -13.6350,-39.9750 [built by geodata build: Sentinel-2 S2A_24LVA_20261130_0_L2A 2026-11-30 + OpenStreetMap (hybrid)]
ita-elevation (elevation): -13.7600,-40.1000 to -13.6400,-39.9800 [built by geodata build: Copernicus DEM GLO-30]
mapa-manual (base map): -23.7000,-46.8000 to -23.4000,-46.3000
```
