# Plano de Implementação: Recorte da Geofabrik e limpeza do cache e dos dados

**Branch**: `019-osm-extract-and-cleanup` | **Data**: 2026-12-25 | **Especificação**: [spec.md](spec.md)

## Resumo

Trocar o adapter `overpass` de `VectorSource` por um adapter `geofabrik`, que escolhe a região pelo índice da Geofabrik, baixa o `.osm.pbf` para o cache (retomável, com MD5) e filtra a área localmente; levar o progresso das transferências até o CLI; e acrescentar `cache list`/`cache clear` e `--delete-files`.

## Contexto Técnico

**Linguagem/Versão**: Go 1.26 (módulo); testado com 1.27.

**Dependências Principais**: `github.com/qedus/osmpbf` v1.2.0 (leitor de PBF em Go puro, só `google.golang.org/protobuf` como dependência). O `github.com/paulmach/osm` foi descartado: o `osmpbf` dele usa `DataDog/czlib` com cgo e `pkg-config: zlib`, o que quebraria o `go install` em máquinas sem zlib de desenvolvimento ou sem `pkg-config` (macOS, por exemplo).

**Armazenamento**: `~/.sobrevoo/cache/geofabrik/` (`index-v1.json`, `<id>.osm.pbf`, `<id>.osm.pbf.part`).

**Testes**: testify + gomock; o adapter `geofabrik` usa `httptest` e um PBF de fixture escrito pelos próprios testes com os tipos `OSMPBF` do leitor.

**Restrições**: o recorte do Nordeste tem centenas de MB; a leitura é uma passada só, guardando apenas os nós da área crescida de 2 km.

## Verificação da Constituição

| Princípio | Situação |
|---|---|
| I. Núcleo isolado | Domínio e aplicação continuam sem importar `internal/infra`. A escolha da região, o download e a leitura do PBF ficam no adapter, como a consulta e a leitura da resposta ficavam no `overpass`. |
| II. Portas | `VectorSource.Features` ganha um `progress`; portas novas `CacheRepository` (`cache.go`) e `FileRemover` (`file_remover.go`), cada uma no arquivo do seu conceito, com `//go:generate` acima. |
| III. Entrypoints descartáveis | A CLI só formata; a regra de quais arquivos apagar é `GeoDataSource.FileDeletion` no domínio, e a ordenação/totais do cache são `NewCacheListing`/`CacheListing`. |
| IV. Neutralidade geográfica | Nenhum dado embutido; a região é escolhida pelo índice para qualquer lugar do mundo. |
| V. Offline | Continua só o `geodata build` acessando a rede; `cache` e `--delete-files` são locais. Dado bruto aberto (OSM/ODbL), nunca tiles prontos. |
| VI. Testes no núcleo | `CacheService` e as mudanças de `GeoDataService` testados com mocks. |
| VII. Erros sentinela | `ErrCacheClearNotConfirmed` (66); falhas da Geofabrik continuam `ErrGeoDataDownloadFailed` (61), interrupção `ErrGeoDataBuildInterrupted` (64). |
| VIII. Configuração injetada | Diretórios vêm de `config` pelo composition root; prazos do cache são constantes do adapter. |
| IX. Organização | `CacheService` é um serviço por recurso; adapters `cachedir.New`, `fileremover.NewOS`, `geofabrik.NewSource`. `FileRemover` entra em `GeoDataBuildDependencies`, ao lado de `DataDirectory`, porque só apaga o que o `build` escreveu. |
| X. Testes | given/when/then, sem tabelas, camadas isoladas. |

Sem desvios; nada em Complexity Tracking.

## Estrutura

```text
internal/domain/cache.go, file_remover.go, geo_data_source.go (SourceRemoval, FileDeletion), geo_data_build.go (TransferProgress, estágios)
internal/application/cache_service.go, geo_data_service.go (Remove/Clear com arquivos, progresso repassado)
internal/infra/outbound/geofabrik/ (source, index, download, read, rings)
internal/infra/outbound/cachedir/, fileremover/
internal/infra/outbound/overpass/ (removido)
internal/infra/inbound/cli/cache.go, geodata_remove.go, geodata_clear.go, geodata_build.go (progresso)
cmd/sobrevoo/main.go
```
