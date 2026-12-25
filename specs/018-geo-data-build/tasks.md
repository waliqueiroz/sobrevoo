---
description: "Task list for feature implementation"
---

# Tarefas: Construção de Dados Geográficos (`geodata build`)

**Entrada**: Documentos de design de `/specs/018-geo-data-build/`

**Pré-requisitos**: `plan.md`, `spec.md`, `research.md`, `data-model.md`,
`contracts/geodata-build.md`, `quickstart.md`

**Testes**: incluídos. A constituição do projeto (Princípio VI — Testes
Automatizados no Núcleo; Princípio X — Given/When/Then, builders e
isolamento por camada) exige testify e uber-go/mock e proíbe testes
tabulares: cada cenário é um `t.Run("should ...")` com `// given`,
`// when`, `// then`. As tarefas de teste ficam antes da implementação
correspondente e devem falhar primeiro. Nenhum teste automatizado toca
rede, GDAL real ou disco fora de diretório temporário: adapters HTTP usam
`httptest`, o adapter `gdal` usa scripts falsos (padrão
`fake_ffmpeg_test.go`), e o GDAL/rede reais só entram no `quickstart.md`.

**Organização**: as tarefas são agrupadas por história de usuário
(P1–P3 de `spec.md`). Diferente das etapas de uma capacidade só, esta tem
uma **Fase Foundational** de verdade: as quatro portas, os tipos do
domínio, os sentinelas, a configuração e o esqueleto do comando são
compartilhados pelas três histórias, e nenhuma história fecha sem eles.

**Divisão do trabalho entre histórias**:

| História | O que entrega | Veículo |
|---|---|---|
| US1 (P1) | do trajeto ao mapa híbrido + elevação registrados, num comando, com as recusas cedo e a falha parcial registrada | `geodata build <trajeto> --name <nome>` (padrões) |
| US2 (P2) | estilos `satellite`/`map`, `--only`, `--labels`, `--margin`, `--max-cloud`, `--force` | as flags do mesmo comando |
| US3 (P3) | procedência em `geodata list`, avisos no resumo, cache reaproveitado, interrupção limpa | `Origin`, `Warnings`, `~/.sobrevoo/cache` |

Enquanto a US1 não existe, não há `geodata build`. Enquanto a US2 não
existe, o comando só constrói o padrão (híbrido, os dois tipos, sem
sobrescrever). Enquanto a US3 não existe, o comando constrói e registra,
mas sem procedência visível, sem avisos e baixando os vetores de novo a
cada execução.

## Formato: `[ID] [P?] [Story] Descrição`

- **[P]**: pode ser executado em paralelo (arquivos diferentes, sem
  dependência de tarefa incompleta). Tarefas que editam o mesmo arquivo
  NUNCA são marcadas `[P]` entre si, mesmo quando logicamente
  independentes.
- **[Story]**: a qual história de usuário esta tarefa pertence (US1 a
  US3). Tarefas de Setup, Foundational e Polish não têm esse rótulo.
- Toda tarefa inclui o caminho de arquivo exato a criar/editar.
- Comentários de código, identificadores, mensagens de commit, flags,
  saída e mensagens de erro em tempo de execução: **inglês**; artefatos do
  Spec Kit: português (constituição, "Idioma dos Artefatos").

## Convenções de Caminho

Mesmo projeto único em Go, mesma estrutura hexagonal de `plan.md`:
`cmd/sobrevoo/`, `internal/domain/`, `internal/application/`,
`internal/infra/outbound/{gdal,earthsearch,overpass,basemapcomposer,config}`,
`internal/infra/inbound/cli/`. Builders em `internal/domain/builddomain`.
Regras de estilo: sem `ports.go`; as quatro portas no arquivo do conceito
(`geo_data_build.go`), `//go:generate` acima de cada uma; receivers
curtos e consistentes com o tipo; nome exportado nunca repete o pacote
(`gdal.NewProcessor`, `earthsearch.NewCatalog`, `overpass.NewSource`,
`basemapcomposer.New`); receiver sem uso fica sem nome.

---

## Phase 1: Setup (Shared Infrastructure)

**Propósito**: um ponto de partida próprio (branch), verde, e a emenda
constitucional que autoriza a etapa.

- [X] T001 Confirmar o branch `018-geo-data-build` e `make build`, `make test`, `make lint` e `make generate` verdes antes de qualquer mudança (linha de base; `make generate` sem diff depois)
- [X] T002 Emenda constitucional 1.3.2 → 1.4.0 em `.specify/memory/constitution.md`: Princípios IV e V ganham a exceção do comando de preparação explicitamente invocado, Sync Impact Report atualizado, data 2026-12-24 (feita junto com os artefatos desta etapa — research item 13)

**Checkpoint**: repositório pronto para a Phase 2.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Propósito**: domínio, erros, configuração e esqueleto compartilhados
pelas três histórias.

**⚠️ CRÍTICO**: nenhum trabalho de história de usuário pode começar até
esta fase estar completa.

- [X] T003 [P] Testes de domínio em `internal/domain/geo_data_build_test.go`: `NewGeoDataBuildRequest` aceita o pedido padrão e recusa (com `ErrInvalidBuildRequest` e detalhe) nome vazio/com separador/`..`/começando com `.`, estilo/alvo/rótulos desconhecidos, margem negativa ou não finita, teto de nuvem fora de 0–100 (FR-017); `BaseMapName`/`ElevationName`; `BuildTarget.IncludesBaseMap/IncludesElevation`
- [X] T004 [P] Testes de `SelectScenes` em `internal/domain/geo_data_build_test.go`: menor nuvem que cobre vence; sem cobertura individual, o par complementar de menor nuvem; sem par que cubra, `nil`; lista vazia, `nil` (FR-010)
- [X] T005 [P] Testes de `BoundingBox.Expanded` em `internal/domain/bounding_box_test.go`: expansão simétrica pela margem (longitude pelo cosseno), recusa de caixa que cruza o antimeridiano e de margem que empurra para além do polo, com `ErrInvalidBuildRequest` (FR-005)
- [X] T006 Sentinelas novos em `internal/domain/errors.go`: `ErrInvalidBuildRequest`, `ErrRasterToolUnavailable`, `ErrGeoDataDownloadFailed`, `ErrNoSceneFound`, `ErrGeoDataAlreadyCovered`, `ErrGeoDataBuildInterrupted`, `ErrGeoDataBuildFailed` (data-model.md), comentários em inglês no padrão dos existentes
- [X] T007 Tipos e portas em `internal/domain/geo_data_build.go` conforme `data-model.md`: `SceneCatalog`, `VectorSource`, `RasterProcessor`, `BaseMapComposer` (cada uma com seu `//go:generate` acima), `BuildStyle`, `BuildTarget`, `LabelMode`, `GeoDataBuildRequest` + `NewGeoDataBuildRequest`, `Scene` + `SelectScenes`, `FeatureKind`, `VectorFeature`, `RasterToolInfo`, `ComposeRequest`, `BuildStage`, `GeoDataBuildProgress`, `GeoDataBuildSummary`, constantes dos limiares de aviso (nuvem > 10%, vias < 20)
- [X] T008 `BoundingBox.Expanded` em `internal/domain/bounding_box.go` (depende de T006, T007)
- [X] T009 `make generate` e conferir os mocks novos em `internal/domain/mockdomain/` (`scene_catalog.go`, `vector_source.go`, `raster_processor.go`, `base_map_composer.go`), sem diff ao gerar de novo
- [X] T010 [P] Builders em `internal/domain/builddomain/`: `geo_data_build_request_builder.go`, `scene_builder.go`, `vector_feature_builder.go` (defaults sensatos, `WithCampo`/`WithoutCampo`, `Build()` — Princípio X), só os que os testes das histórias pedirem
- [X] T011 [P] Testes de configuração em `internal/infra/outbound/config/config_test.go`: `DataDirectory`/`CacheDirectory` sob `~/.sobrevoo`, `BuildDefaults` = híbrido/places/6 km/20%
- [X] T012 Configuração em `internal/infra/outbound/config/config.go`: `BuildDefaults` (tipos próprios, sem importar o domínio), `Config.DataDirectory`, `Config.CacheDirectory`, `Config.BuildDefaults`, resolvidos em `Load()` sem tocar disco
- [X] T013 [P] Testes de mapeamento em `cmd/sobrevoo/config_mapping_test.go`: `BuildDefaults` da configuração viram os padrões de flag do comando, sem o pacote `config` importar o domínio
- [X] T014 Mapeamento em `cmd/sobrevoo/config_mapping.go` e fiação inicial em `cmd/sobrevoo/main.go`: diretórios e padrões chegam ao serviço e ao comando (os adapters concretos entram nas histórias)

**Checkpoint**: fundação pronta — as histórias podem começar.

---

## Phase 3: User Story 1 — Do trajeto ao mapa pronto, num comando (Priority: P1) 🎯 MVP

**Objetivo**: `sobrevoo geodata build <trajeto> --name <nome>` constrói e
registra o mapa híbrido e a elevação da área do trajeto, com progresso,
resumo, recusas antes de qualquer download e falha parcial registrada.

**Teste Independente**: `quickstart.md` itens 1–3 (registro vazio →
`build` → `geodata list` com as duas entradas → `geodata check` com
cobertura completa; sem GDAL, recusa acionável sem baixar nada).

### Testes para a História de Usuário 1 ⚠️

> **NOTA: Escreva esses testes PRIMEIRO, garanta que eles FALHEM antes da implementação**

- [X] T015 [P] [US1] Testes de `GeoDataService.Build` em `internal/application/geo_data_service_test.go` (quatro portas mockadas): ordem `Probe` → limpar trajeto → área → recusas → elevação → registrar → cena/vetores → warp → compose → registrar; progresso por estágio; resumo com área, cena e os dois registros (FR-001, FR-011, FR-015)
- [X] T016 [P] [US1] Testes das recusas cedo em `internal/application/geo_data_service_test.go`: GDAL ausente recusa antes de limpar o trajeto; nome já usado (qualquer um dos dois nomes) e cobertura existente disponível recusam antes de qualquer porta de rede ser chamada — os mocks de `SceneCatalog`/`VectorSource` sem nenhuma chamada esperada provam o "antes de baixar" (FR-004, FR-008, FR-009, SC-002)
- [X] T017 [P] [US1] Testes de falha parcial em `internal/application/geo_data_service_test.go`: elevação registrada e cena nenhuma cobre → `ErrNoSceneFound` nomeando a elevação registrada; falha no compose → idem; nada incompleto registrado (FR-010, FR-011, SC-005)
- [X] T018 [P] [US1] Testes do adapter `gdal` em `internal/infra/outbound/gdal/processor_test.go` com scripts falsos (`fake_gdal_test.go`, padrão `fake_ffmpeg_test.go`): `Probe` acha e versiona, recusa ausente e versão < 3.0 com dica de instalação; `WarpImagery`/`CropElevation` montam a linha de comando exata (`/vsicurl/`, `-te`, `-ts`, `-dstnodata -9999`, `COMPRESS=DEFLATE`, env de cache) e publicam atomicamente; saída não-zero vira `ErrGeoDataBuildFailed` com o rabo do `stderr`; contexto cancelado vira `ErrGeoDataBuildInterrupted`
- [X] T019 [P] [US1] Testes do adapter `earthsearch` em `internal/infra/outbound/earthsearch/catalog_test.go` com `httptest`: corpo da busca STAC (coleção, bbox, datetime de 12 meses, teto de nuvem, ordenação), parse de id/data/nuvem/asset `visual`/footprint, erro HTTP vira `ErrGeoDataDownloadFailed`
- [X] T020 [P] [US1] Testes do adapter `overpass` em `internal/infra/outbound/overpass/source_test.go` com `httptest`: consulta com os quatro conjuntos e `User-Agent`, parse para `road`/`water`/`place` com classe e nome, erro HTTP vira `ErrGeoDataDownloadFailed` (cache e nova tentativa são US3)
- [X] T021 [P] [US1] Testes do adapter `basemapcomposer` em `internal/infra/outbound/basemapcomposer/composer_test.go`: PNG base sintético pequeno + features → MBTiles lido de volta (sqlite) confere tiles z11–17, linhas TMS, metadata completa (`name`/`format`/`bounds` = extensão dos tiles z17/`minzoom`/`maxzoom`/`attribution`/`center`), publicação atômica; desenho híbrido (casca + preenchimento por classe, água, rótulos com halo)
- [X] T022 [P] [US1] Testes da CLI em `internal/infra/inbound/cli/geodata_build_test.go` (serviço mockado): flags padrão viram o pedido padrão, `--name` ausente é pedido inválido, progresso em `stderr` e resumo em `stdout` no formato do contrato, erro de flag é erro de uso
- [X] T023 [P] [US1] Testes de código de saída em `internal/infra/inbound/cli/exit_code_test.go`: 59–65 mapeiam os sete sentinelas novos; nome já usado continua 8

### Implementação da História de Usuário 1

- [X] T024 [US1] `Origin` e `NewGeoDataSourceWithOrigin` em `internal/domain/geo_data_source.go` (+ teste em `geo_data_source_test.go`): tag `json:",omitempty"`, registros antigos legíveis (FR-014)
- [X] T025 [US1] `GeoDataService.Build` em `internal/application/geo_data_service.go`: método novo na interface, construtor com os 6 parâmetros novos ao final, `Register` refatorado para `register(name, path, origin, replace)`, orquestração na ordem do `data-model.md` (elevação primeiro, registrar ao concluir, procedência e atribuição montadas aqui), contexto cancelado vira `ErrGeoDataBuildInterrupted`; `make generate` para o mock do serviço
- [X] T026 [P] [US1] Adapter `gdal` em `internal/infra/outbound/gdal/processor.go`: `Processor`, `NewProcessor(cacheDirectory)`, `Probe` (`LookPath` em `gdalwarp`/`gdaldem`, versão ≥ 3.0, dica de instalação por sistema), `WarpImagery` (canvas Web Mercator 1,5 m/px, teto 10000 px/lado, PNG), `CropElevation` (URLs DEM por célula de 1°, EPSG:4326, nodata -9999, DEFLATE), env de cache `/vsicurl/`, publicação atômica temp+rename no diretório do destino, criação do diretório de destino
- [X] T027 [P] [US1] Adapter `earthsearch` em `internal/infra/outbound/earthsearch/catalog.go`: `Catalog`, `NewCatalog()`, `POST /v1/search` conforme research item 3, erros como `ErrGeoDataDownloadFailed`
- [X] T028 [P] [US1] Adapter `overpass` em `internal/infra/outbound/overpass/source.go`: `Source`, `NewSource(cacheDirectory)`, consulta e parse conforme research item 4, erros como `ErrGeoDataDownloadFailed`
- [X] T029 [P] [US1] Adapter `basemapcomposer` em `internal/infra/outbound/basemapcomposer/composer.go`: `Composer`, `New()`, desenho híbrido sobre o PNG base (projeção lon/lat→pixel mercator, estilos do protótipo), corte de tiles z11–17 por redução, escrita do MBTiles com metadata completa, publicação atômica
- [X] T030 [US1] Comando em `internal/infra/inbound/cli/geodata_build.go`: `NewGeoDataBuildCommand`, flags do contrato com padrões da configuração, `SetFlagErrorFunc`, `interruptContext`, progresso em `stderr`, resumo em `stdout`; comentário do grupo em `internal/infra/inbound/cli/geodata.go`
- [X] T031 [US1] Códigos 59–65 em `internal/infra/inbound/cli/exit_code.go`
- [X] T032 [US1] Fiação em `cmd/sobrevoo/main.go`: os quatro adapters concretos, `dataDirectory`/`cacheDirectory` da configuração, registro do comando `geodata build` no grupo

**Checkpoint**: US1 completa e testável — trajeto → `build` → cobertura completa.

---

## Phase 4: User Story 2 — Escolher o estilo e construir só o que falta (Priority: P2)

**Objetivo**: estilos `satellite` e `map`, `--only`, `--labels`,
`--margin`, `--max-cloud` e `--force` — exatamente o que foi pedido,
nada a mais baixado nem registrado.

**Teste Independente**: `quickstart.md` item 4 (cada estilo e cada
`--only` sobre o mesmo trajeto, conferindo registro e resumo).

### Testes para a História de Usuário 2 ⚠️

- [X] T033 [P] [US2] Testes de `Build` em `internal/application/geo_data_service_test.go`: `satellite` não chama `VectorSource` e compõe sem features; `map` não chama `SceneCatalog` e sombreia; `--only elevation` não chama cena nem vetor; `--only base-map` não registra elevação; `map` + `--only base-map` recorta o DEM só para o temporário; `--labels none` chega ao `ComposeRequest`; margem e teto de nuvem chegam à área e ao catálogo (FR-005, FR-006, FR-007, FR-010)
- [X] T034 [P] [US2] Testes de `--force` em `internal/application/geo_data_service_test.go`: com nome usado e cobertura existente, `--force` constrói e substitui as entradas (registro com `replace`); sem `--force`, as mesmas condições recusam (já coberto em T016 — aqui o contraste)
- [X] T035 [P] [US2] Testes do `Hillshade` em `internal/infra/outbound/gdal/processor_test.go`: `gdaldem hillshade` + `gdalwarp` para o PNG do canvas, linha de comando exata, publicação no destino temporário
- [X] T036 [P] [US2] Testes do estilo `map` e de `satellite` em `internal/infra/outbound/basemapcomposer/composer_test.go`: tom do sombreado + estradas opacas estilo mapa de ruas; `satellite` sem desenho nenhum; `--labels none` sem rótulos nos estilos com desenho
- [X] T037 [P] [US2] Testes da CLI em `internal/infra/inbound/cli/geodata_build_test.go`: cada flag chega ao pedido; valor desconhecido de `--style`/`--only`/`--labels` é pedido inválido (59), não erro de uso

### Implementação da História de Usuário 2

- [X] T038 [US2] Ramificações de estilo/alvo em `GeoDataService.Build` (`internal/application/geo_data_service.go`): cena só fora de `map`, vetor só fora de `satellite`, DEM temporário para `map` sem elevação pedida, `--force` pulando as recusas de nome/cobertura e registrando com substituição, atribuição por estilo (research item 2)
- [X] T039 [P] [US2] `Hillshade` em `internal/infra/outbound/gdal/processor.go`
- [X] T040 [P] [US2] Estilos `map`/`satellite` e `--labels none` em `internal/infra/outbound/basemapcomposer/composer.go`
- [X] T041 [US2] Flags `--style`/`--only`/`--labels`/`--margin`/`--max-cloud`/`--force` ligadas por inteiro em `internal/infra/inbound/cli/geodata_build.go` (se a US1 já as declarou, aqui elas passam a valer de ponta a ponta)

**Checkpoint**: US1 e US2 funcionam independentemente.

---

## Phase 5: User Story 3 — Procedência, avisos e reaproveitamento (Priority: P3)

**Objetivo**: procedência visível em `geodata list`, avisos de nuvem e
de vias esparsas no resumo, cache reaproveitado e interrupção limpa.

**Teste Independente**: `quickstart.md` itens 5–7 (procedência na
listagem, aviso sem falha, segunda construção vindo do cache, Ctrl+C sem
registro incompleto).

### Testes para a História de Usuário 3 ⚠️

- [X] T042 [P] [US3] Testes de avisos em `internal/application/geo_data_service_test.go`: cena acima de 10% de nuvem gera aviso e sucesso; menos de 20 vias gera aviso e sucesso; sem vetor (satellite) não há aviso de vias; sem cena (map) não há aviso de nuvem (FR-015)
- [X] T043 [P] [US3] Testes de procedência em `internal/application/geo_data_service_test.go` e `internal/infra/inbound/cli/geodata_list_test.go`: entradas construídas carregam `Origin` (cena/data/estilo; DEM), `geodata list` mostra o sufixo ` [origin]`, entrada manual listada como hoje (FR-014)
- [X] T044 [P] [US3] Testes de cache e nova tentativa em `internal/infra/outbound/overpass/source_test.go`: segunda chamada da mesma área não bate no `httptest` (vem do cache por hash da caixa arredondada); cache ilegível é miss, não erro; `429`/`504` tenta uma vez de novo e depois desiste com `ErrGeoDataDownloadFailed` (FR-016)
- [X] T045 [P] [US3] Testes de interrupção em `internal/application/geo_data_service_test.go` e nos adapters: contexto cancelado em cada etapa vira `ErrGeoDataBuildInterrupted` (64), processo filho encerrado, nada incompleto registrado, o já registrado permanece (FR-019)

### Implementação da História de Usuário 3

- [X] T046 [US3] Avisos no resumo em `GeoDataService.Build` (`internal/application/geo_data_service.go`) e linhas `Warning:` no resumo da CLI (`internal/infra/inbound/cli/geodata_build.go`)
- [X] T047 [P] [US3] Sufixo de procedência em `internal/infra/inbound/cli/geodata_list.go`
- [X] T048 [P] [US3] Cache JSON por `sha256` da caixa arredondada a 4 casas e nova tentativa única em `429`/`504` em `internal/infra/outbound/overpass/source.go`; diretório de cache criado no primeiro uso
- [X] T049 [US3] Conferir o caminho de interrupção de ponta a ponta (CLI `interruptContext` → serviço → adapters) e ajustar o que os testes de T045 apontarem

**Checkpoint**: as três histórias completas e independentes.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Propósito**: documentação e verificação final.

- [X] T050 [P] README em `README.md`: seção do `geodata build` (uso, estilos, `--only`, `--force`), pré-requisito GDAL com instalação por sistema, a exceção offline (único comando que acessa a rede, só dados abertos, sem tiles prontos), atribuições das fontes e códigos de saída 59–65 na tabela
- [X] T051 [P] `CLAUDE.md`: etapa 18 no resumo do projeto e nas seções de arquitetura (portas e adapters novos, `Origin`, exceção offline dos Princípios IV/V, requisito GDAL), no padrão das etapas anteriores
- [ ] T052 Rodar `quickstart.md` por inteiro com o GDAL real e rede real, anotando os valores marcados **(anotar)**; corrigir o que a validação revelar (é ela que prova o que os testes com mocks e scripts falsos não provam)
- [X] T053 Verificação final: `gofmt`, `make lint` (`go vet ./...`), `make test` verdes e `make generate` sem diff

## Phase 7: Correções do review do PR (2026-12-25)

**Propósito**: os dez comentários de review do PR #3, todos pertinentes,
cada um com teste no padrão da casa e spec atualizada onde o
comportamento muda.

- [X] T054 Elevação meio pixel deslocada: `-nomd` no `CropElevation` de `internal/infra/outbound/gdal/processor.go`, para a extensão registrada ser exata e a recusa FR-009 disparar; limitação do inspetor com `RasterPixelIsPoint` registrada nas Suposições da spec (outro PR)
- [X] T055 Footprint da cena é a geometria, não a caixa: `Outline []FootprintPolygon` em `domain.SatelliteScene`, cobertura por grade de pontos + point-in-polygon em `SelectScenes` (caixa como pré-filtro, vale para uma cena e para o par), decodificação `Polygon`/`MultiPolygon` em `internal/infra/outbound/earthsearch/catalog.go`
- [X] T056 Mosaico: a cena menos nublada pinta por cima — `SelectScenes` continua devolvendo da menos para a mais nublada (resumo e procedência nessa ordem) e o adapter `gdal` entrega as entradas ao `gdalwarp` em ordem inversa; contrato anotado na porta `RasterProcessor.WarpImagery`
- [X] T057 Limite de área e de tiles: teto de 25.000 km² validado no domínio antes de qualquer download (`ErrInvalidBuildRequest`, FR-017) e zoom máximo dos tiles pela resolução real do canvas no `basemapcomposer` (o recorte limita a escolha aos níveis oferecidos, FR-013)
- [X] T058 Earth Search sem retry: uma nova tentativa em 429/5xx após espera curta, respeitando o contexto, no padrão do Overpass (`httptest`)
- [X] T059 Água como relação: `relation[natural=water]` na query do Overpass, anéis externos costurados dos segmentos membros em `featuresOf`, cache versionado (`overpass-v2-`); ilhas (anéis internos) não recortadas, limitação na spec
- [X] T060 Cópia desnecessária do canvas: o `*image.RGBA` decodificado é usado direto quando ancorado na origem, copiado só nos outros casos
- [X] T061 Arquivo de destino existente sobrescrito em silêncio: existência dos destinos checada no `Build` antes de qualquer download e recusada sem `--force` (FR-009)
- [X] T062 Resumo de `--only elevation` sem linha de estilo (só há estilo quando houve mapa base)
- [X] T063 Pirâmide de tiles amostra com `math.Floor` (nível igual ou mais fino, nunca mais grosso)

Correções do teste ao vivo (T052), depois do merge:

- [X] T064 Elevação curta na borda: o `gdalwarp` arredonda o número de células de `-te`/`-tr`; `elevationExtent` em `internal/infra/outbound/gdal/processor.go` cresce as bordas leste e sul até a célula inteira seguinte, e os tiles do DEM são procurados por essa extensão (teste com a área real do build ao vivo)
- [X] T065 Área do `fly` padrão: `domain.BuildArea` soma à caixa com margem a área de interesse do plano de câmera com os padrões do `fly`; o `GeoDataService.Build` gera esse plano (o trajeto é lido uma vez e servido à limpeza e ao plano) e pede os vetores só para a área da margem
- [X] T066 Teto de área de 25.000 para 100.000 km² (`maxBuildAreaSquareKilometers`), mensagem de recusa e docs
- [X] T067 Mosaico de até 25 cenas: `SelectScenes` tenta uma, depois o par, depois um mosaico guloso (a cena que mais cobre do que falta, a menos nublada no empate), devolvido da menos para a mais nublada; a busca do Earth Search pede até 500 cenas

Revisão do PR 4 (o piso de qualidade perto do trajeto é o de antes; tamanho de arquivo não é objeção):

- [X] T068 Dois mapas base em vez de um canvas só: o mapa de detalhe (`<nome>`) cobre a caixa do trajeto com a margem, com as próprias cenas, o próprio canvas e as feições — a mesma resolução e o mesmo zoom de um build só dessa área —, e o mapa de entorno (`<nome>-surroundings`) cobre a área inteira do `fly` padrão, sem feições; o recorte já escolhe por região o menor dos dois (`SelectSource`), então o voo perto do trajeto lê o detalhe. A elevação cobre a área inteira na resolução nativa. Recusa de nome usado também para o entorno (`EnsureSurroundingsNameFree`), destino existente, falha parcial nomeando o que ficou registrado
- [X] T069 Grade de cobertura de ~250 m de passo (entre 128 e 1024 intervalos por lado, ~310 m no teto), em bitsets, testada só dentro da caixa de cada cena; busca de pares só entre as 50 menos nubladas; benchmark de 500 cenas sem par (~0,9 s) e teste de cunha diagonal de ~1 km num canto de área de 3°×3°
- [X] T070 Busca do Earth Search paginada: segue o link `next` só no próprio endpoint, até 20 páginas de 500, em vez de cortar nas 500 menos nubladas
- [X] T071 Procedência e avisos de mosaico: mais de duas cenas viram "mosaic of N scenes, data a data"; um aviso só para as cenas com mais de 10% de nuvem; aviso quando o mosaico mistura cenas com mais de 90 dias de distância; progresso do warp nomeia o mosaico
- [X] T072 Área no começo do build (estágio "planning the area", com km² e lados); `GeoDataBuildDependencies` no lugar dos parâmetros posicionais do `NewGeoDataService`; trajeto lido com teto de 256 MiB
- [X] T073 Teste do `elevationExtent` nos hemisférios norte e leste

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Setup (Phase 1)**: sem dependências — pode começar imediatamente.
- **Foundational (Phase 2)**: depende do Setup — BLOQUEIA todas as histórias.
- **Histórias (Phase 3+)**: todas dependem da Foundational; na ordem de
  prioridade (P1 → P2 → P3), porque US2 e US3 estendem o comando que a
  US1 cria — diferente de etapas com trilhas independentes, aqui as três
  histórias são o mesmo comando em camadas.
- **Polish (Phase 6)**: depende das três histórias.

### Dentro de Cada História

- Testes escritos e falhando antes da implementação correspondente.
- Domínio antes de aplicação; aplicação antes de CLI; `exit_code.go`
  depois do sentinela que ele mapeia.
- `make generate` imediatamente depois de qualquer tarefa que muda uma
  interface (T007, T025).

### Oportunidades de Paralelização

- Na Foundational, T003/T004/T005/T010/T011/T013 são arquivos diferentes
  e podem andar em paralelo; T006 → T007 → T008 → T009 é uma cadeia.
- Dentro da US1, os testes T015–T023 são paralelos entre si, e os
  adapters T026–T029 são pacotes diferentes — paralelos depois que o
  domínio (Phase 2) existe. T025 (serviço) e T030–T032 (CLI/fiação)
  fecham a história.
- US2 e US3 editam em grande parte os mesmos arquivos da US1
  (`geo_data_service.go`, `geodata_build.go`): dentro de cada uma, os
  testes são paralelos; a implementação é sequencial por arquivo.

---

## Estratégia de Implementação

### MVP Primeiro (Somente História de Usuário 1)

1. Completar Phase 1: Setup.
2. Completar Phase 2: Foundational (CRÍTICO — bloqueia todas as histórias).
3. Completar Phase 3: História de Usuário 1 (`geodata build` padrão).
4. **PARAR E VALIDAR**: `quickstart.md` itens 1–3.
5. Implantar/demonstrar se estiver pronta.

### Entrega Incremental

1. Setup → Foundational → US1 (MVP) → validar → demonstrar.
2. US2 (estilos, `--only`, `--force`) → validar.
3. US3 (procedência, avisos, cache) → validar.
4. Polish (README, CLAUDE.md, quickstart inteiro, verificação final).

Cada história agrega valor sem quebrar as anteriores: a US2 só acrescenta
opções ao comando da US1, e a US3 só acrescenta procedência, avisos e
cache ao que já constrói.
