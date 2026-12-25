# Plano de Implementação: Construção de Dados Geográficos (`geodata build`)

**Branch**: `018-geo-data-build` | **Data**: 2026-12-24 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação de funcionalidade de `/specs/018-geo-data-build/spec.md`

**Nota**: Este template é preenchido pelo comando `/speckit-plan`; sua definição descreve o fluxo de execução.

## Resumo

Acrescenta `geodata build <trajeto> --name <nome>`: o comando de
preparação, explicitamente invocado, que constrói e registra o mapa base
e a elevação da área em volta de um trajeto a partir de dados abertos —
imagem Sentinel-2 L2A descoberta via STAC Earth Search, vetores do
OpenStreetMap via Overpass desenhados pela própria ferramenta, relevo
Copernicus DEM GLO-30 — e registra os dois pelo mesmo fluxo interno do
`geodata register`, com a procedência anotada. É a única exceção ao
funcionamento offline, formalizada na emenda constitucional 1.4.0
(Princípios IV e V): nenhum outro comando acessa a rede, nenhum dado vem
embutido, nenhum tile pronto de provedor é usado. O processamento raster
é do GDAL instalado pelo usuário, detectado em execução atrás de uma
porta, exatamente como o `ffmpeg` da etapa 6 — quem não usa `build` não
precisa dele. Quatro portas novas (`SceneCatalog`, `VectorSource`,
`RasterProcessor`, `BaseMapComposer`), quatro adapters novos (`gdal`,
`earthsearch`, `overpass`, `basemapcomposer`), um método novo no
`GeoDataService` existente e um campo opcional (`Origin`) na fonte
registrada; todo o resto do sistema continua igual.

## Contexto Técnico

**Linguagem/Versão**: Go 1.26.4 (`go.mod`), sem mudança.

**Dependências Principais**: nenhuma dependência Go nova — reutiliza
`spf13/cobra` (CLI), `modernc.org/sqlite` (escrita do MBTiles, já usado
na leitura), `golang.org/x/image` (fonte `gofont/goregular` dos rótulos,
já embutida desde a etapa 11) e a biblioteca padrão (`net/http` para
STAC/Overpass). Dependência externa nova, só do `build`: **GDAL ≥ 3.0**
(`gdalwarp`, `gdaldem`) instalado pelo usuário, detectado em execução —
o mesmo estatuto do `ffmpeg`.

**Armazenamento**: os arquivos gerados em `~/.sobrevoo/data/`
(`<nome>.mbtiles`, `<nome>-elevation.tif`), o cache em
`~/.sobrevoo/cache/` e o registro em JSON de sempre
(`~/.sobrevoo/registry.json`), que ganha só o campo opcional `Origin` por
entrada — registros antigos continuam legíveis.

**Testes**: `go test ./... -cover`, `testify` + `uber-go/mock`, sem
mudança de ferramenta. Adapters HTTP com `httptest`; adapter `gdal` com
scripts falsos (padrão `fake_ffmpeg_test.go`); GDAL e rede reais só na
validação manual (`quickstart.md`).

**Plataforma-Alvo**: CLI de linha de comando, macOS/Linux/Windows — o
GDAL é instalável nos três (`brew`, `apt`, OSGeo4W/`winget`), e a dica de
instalação do erro cobre os três.

**Tipo de Projeto**: CLI de projeto único (`cmd/sobrevoo`), sem mudança
de estrutura.

**Metas de Desempenho**: nenhuma meta numérica nova — o `build` é
dominado por rede e pelo GDAL. Os limites que existem são de tamanho: a
área de construção tem teto de 100.000 km² (antes 25.000 km²), recusado no domínio antes de
qualquer download (FR-017); o canvas do mapa tem teto de 10000 px por
lado (a resolução de 1,5 m/px cai para caber) e o zoom máximo dos tiles
segue a resolução real do canvas, em vez de ampliar os mesmos pixels até
o 17 (FR-013); e a leitura remota dos COGs é por range requests com
cache, nunca a cena inteira.

**Restrições**: recusar cedo — pedido inválido, GDAL ausente, área
inválida, nome usado e cobertura existente são recusados antes de
qualquer download (SC-002); só fontes abertas, sem chave de API e sem
tiles prontos (FR-002); nenhum outro comando acessa a rede (FR-003);
publicação atômica de todo arquivo final; falha parcial registra o que
ficou pronto e diz isso (FR-011); interrupção encerra processos filhos e
nunca registra arquivo incompleto (FR-019).

**Escala/Escopo**: um trajeto por execução, área = caixa do trajeto +
margem (padrão 6 km); dezenas de MB de download no caso típico, muito
menos com o cache quente. Antimeridiano é limitação documentada
(recusado), não caso suportado.

## Verificação da Constituição

*PORTÃO: Deve passar antes da Fase 0 de pesquisa. Reverificar após o design da Fase 1.*

Verificado já com a emenda 1.4.0 (research item 13), que esta etapa
introduz junto: os Princípios IV e V ganham a exceção do comando de
preparação explicitamente invocado.

| Princípio | Verificação |
|---|---|
| I. Arquitetura Hexagonal | O núcleo ganha só tipos, validação, seleção de cena e expansão de área (`internal/domain/geo_data_build.go`, `bounding_box.go`) e orquestração (`GeoDataService.Build`) — nenhum HTTP, nenhum processo externo, nenhum filesystem cruza a fronteira. GDAL, STAC, Overpass e desenho vivem em adapters novos de `internal/infra/outbound`. |
| II. Portas para Toda Dependência Externa | Toda dependência nova é porta declarada no domínio: rede de catálogo (`SceneCatalog`), rede de vetores (`VectorSource`), processo externo GDAL (`RasterProcessor`, como `VideoEncoder` para o `ffmpeg`), desenho/escrita do MBTiles (`BaseMapComposer`). O diretório temporário reusa a porta `Workspace` já existente; o diretório de dados é parâmetro injetado, não I/O do núcleo. |
| III. Entrypoints Descartáveis | A CLI só traduz flags em `GeoDataBuildRequest`, progresso/resumo em texto e sentinelas em códigos de saída — nenhuma regra de negócio nela; uma futura GUI chamaria o mesmo `GeoDataService.Build`. |
| IV. Neutralidade Geográfica | **Com a emenda 1.4.0**: nenhum dado de região nenhuma vem embutido; o comportamento é idêntico para qualquer trajeto, em qualquer lugar do mundo. A exceção é só o comando de preparação explicitamente invocado, que baixa dados abertos da área do trajeto do usuário para arquivos locais registrados. |
| V. Funcionamento Offline | **Com a emenda 1.4.0**: todo o processamento (parsing, plano, recorte, desenho, vídeo) continua offline e sem chave de API. A única exceção é o `geodata build`, explicitamente invocado, baixando dados abertos para arquivos locais; nenhum outro comando acessa a rede, e quem não usa `build` não precisa de rede nem de GDAL. |
| VI. Testes Automatizados no Núcleo | Domínio e application testados com as quatro portas mockadas (`mockdomain`), sem disco, rede ou processo externo; adapters testados isolados (`httptest`, scripts falsos de GDAL, PNG sintético); CLI com o serviço mockado (`mockapplication`). |
| VII. Erros Sentinela no Domínio | Sete sentinelas novos em `errors.go` (`ErrInvalidBuildRequest`, `ErrRasterToolUnavailable`, `ErrGeoDataDownloadFailed`, `ErrNoSceneFound`, `ErrGeoDataAlreadyCovered`, `ErrGeoDataBuildInterrupted`, `ErrGeoDataBuildFailed`), códigos de saída 59–65; `ErrDataSourceNameAlreadyUsed` reaproveitado. Adapters traduzem HTTP/processo para esses sentinelas; o núcleo nunca vê erro de infra. |
| VIII. Configuração Injetada | Padrões do `build` (estilo, rótulos, margem, teto de nuvem) e diretórios (`DataDirectory`, `CacheDirectory`) vivem em `config` com tipos próprios, mapeados pelo composition root e injetados como parâmetros — o núcleo nunca lê ambiente, arquivo ou flag. |
| IX. Portas/Service Layer/Regra de Negócio | Nenhum serviço novo: `GeoDataService` ganha um método (`Build`) e parâmetros ao final do construtor; o registro interno é compartilhado com `Register`. Regra de negócio no domínio (validação do pedido, `SelectScenes`, `BoundingBox.Expanded`, nomes derivados, limiares de aviso); o serviço só orquestra a ordem. Portas nomeadas pelo papel, no arquivo do conceito (`geo_data_build.go`), `//go:generate` acima de cada uma, mocks em `mockdomain`. Adapters nomeados pela tecnologia/serviço (`gdal`, `earthsearch`, `overpass`, `basemapcomposer`), construtor curto sem repetir o pacote (`gdal.NewProcessor`, `earthsearch.NewCatalog`, `overpass.NewSource`, `basemapcomposer.New`). |
| X. Testes: Given/When/Then, Builders, Isolamento | Sem mudança de convenção: cada cenário é um `t.Run("should ...")` com `// given`/`// when`/`// then`, sem tabulares; builders em `builddomain` para os tipos novos repetitivos (`GeoDataBuildRequest`, `Scene`, `VectorFeature`); cada camada testada isolada, e a verificação de ponta a ponta é manual (`quickstart.md`). |

Nenhuma violação; nada a registrar em Rastreamento de Complexidade. A
exceção dos Princípios IV/V não é violação: é a emenda 1.4.0, aprovada
com esta etapa e registrada no Sync Impact Report da constituição.

## Estrutura do Projeto

### Documentação (desta funcionalidade)

```text
specs/018-geo-data-build/
├── plan.md              # Este arquivo (saída do comando /speckit-plan)
├── research.md          # Saída da Fase 0 (comando /speckit-plan)
├── data-model.md        # Saída da Fase 1 (comando /speckit-plan)
├── quickstart.md        # Saída da Fase 1 (comando /speckit-plan)
├── contracts/           # Saída da Fase 1 (comando /speckit-plan)
│   └── geodata-build.md
└── tasks.md             # Saída da Fase 2 (comando /speckit-tasks — NÃO criado pelo /speckit-plan)
```

### Código-Fonte (raiz do repositório)

Projeto único já existente (hexagonal), sem mudança de layout — arquivos
novos e extensões pontuais dentro da árvore já estabelecida:

```text
internal/domain/
├── geo_data_build.go            # NOVO: 4 portas (SceneCatalog, VectorSource,
│                                #  RasterProcessor, BaseMapComposer), BuildStyle/
│                                #  BuildTarget/LabelMode, GeoDataBuildRequest +
│                                #  NewGeoDataBuildRequest, Scene + SelectScenes,
│                                #  FeatureKind/VectorFeature, RasterToolInfo,
│                                #  ComposeRequest, BuildStage/Progress/Summary
├── geo_data_build_test.go       # NOVO: validação do pedido, SelectScenes, nomes
├── bounding_box.go              # +BoundingBox.Expanded (antimeridiano/polos recusados)
├── bounding_box_test.go         # +cenários de Expanded
├── geo_data_source.go           # +GeoDataSource.Origin, +NewGeoDataSourceWithOrigin
├── geo_data_source_test.go      # +procedência no construtor
└── errors.go                    # +7 sentinelas (data-model.md)

internal/domain/mockdomain/
└── scene_catalog.go, vector_source.go, raster_processor.go,
    base_map_composer.go         # NOVOS, gerados (make generate)

internal/domain/builddomain/
└── geo_data_build_request_builder.go, scene_builder.go,
    vector_feature_builder.go    # NOVOS, se os testes pedirem (Princípio X)

internal/application/
├── geo_data_service.go          # +Build; construtor +6 parâmetros ao final;
│                                #  Register refatorado p/ register(name,path,origin,replace)
└── geo_data_service_test.go     # +cenários de Build com as 4 portas mockadas

internal/application/mockapplication/
└── geo_data_service.go          # regenerado (assinatura do serviço muda)

internal/infra/outbound/
├── gdal/                        # NOVO (tecnologia): RasterProcessor via GDAL externo
│   ├── processor.go             #  Processor, NewProcessor(cacheDirectory)
│   ├── processor_test.go        #  scripts falsos (padrão fake_ffmpeg_test.go)
│   └── fake_gdal_test.go        #  gdalwarp/gdaldem de mentira p/ os testes
├── earthsearch/                 # NOVO (serviço): SceneCatalog via STAC
│   ├── catalog.go               #  Catalog, NewCatalog()
│   └── catalog_test.go          #  httptest
├── overpass/                    # NOVO (serviço): VectorSource via Overpass + cache
│   ├── source.go                #  Source, NewSource(cacheDirectory)
│   └── source_test.go           #  httptest + cache em diretório temporário
├── basemapcomposer/             # NOVO: BaseMapComposer (desenho + MBTiles)
│   ├── composer.go              #  Composer, New()
│   └── composer_test.go         #  PNG sintético → MBTiles lido de volta
└── config/config.go             # +DataDirectory, +CacheDirectory, +BuildDefaults
    config_test.go               # +padrões e diretórios

internal/infra/inbound/cli/
├── geodata_build.go             # NOVO: NewGeoDataBuildCommand (flags, progresso,
│                                #  resumo, interruptContext, SetFlagErrorFunc)
├── geodata_build_test.go        # NOVO: serviço mockado
├── geodata.go                   # comentário: build entra no grupo
├── geodata_list.go              # +sufixo " [origin]" quando Origin != ""
├── geodata_list_test.go         # +cenário com procedência
├── exit_code.go                 # +códigos 59–65
└── exit_code_test.go            # +mapeamentos novos

cmd/sobrevoo/
├── main.go                      # conecta os 4 adapters novos; registra geodata build
└── config_mapping.go            # mapeia BuildDefaults/diretórios p/ o domínio/CLI
    config_mapping_test.go       # +mapeamento novo

.specify/memory/constitution.md  # emenda 1.3.2 → 1.4.0 (Princípios IV/V, Sync
                                 #  Impact Report, 2026-12-24) — feita com os artefatos
README.md                        # +geodata build, pré-requisito GDAL, exceção offline,
                                 #  códigos de saída 59–65 (Polish)
CLAUDE.md                        # +etapa 18 no resumo e nas seções de arquitetura (Polish)
```

**Decisão de Estrutura**: nenhuma pasta nova de alto nível — tudo estende
`internal/domain`, `internal/application`, `internal/infra/{outbound,
inbound/cli}` e `cmd/sobrevoo` já existentes. Os quatro pacotes novos de
adapter seguem a regra de nomes do Princípio IX para tecnologia/serviço
externo (`gdal`, `earthsearch`, `overpass`, `basemapcomposer`), como
`videoencoder`/`jsonfile` já seguem; nenhum pacote por algoritmo, nenhum
`ports.go`.
