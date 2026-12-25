# Tarefas: Recorte da Geofabrik e limpeza do cache e dos dados

- [X] T001 Domínio: `VectorSource.Features` com `progress`; `TransferProgress` (`Fraction`, `BytesPerSecond`, `Remaining`, `Resumed`) e os estágios novos em `geo_data_build.go`, com testes
- [X] T002 Domínio: `CacheRepository`, `CacheEntry`, `CacheKind`, `CacheListing`/`NewCacheListing` em `cache.go`, com testes
- [X] T003 Domínio: `FileRemover` em `file_remover.go`; `SourceRemoval` e `GeoDataSource.FileDeletion` em `geo_data_source.go`, com testes; `ErrCacheClearNotConfirmed`
- [X] T004 Aplicação: `CacheService` (`List`, `Clear`) com testes
- [X] T005 Aplicação: `GeoDataService.Remove(name, deleteFile)` e `Clear(confirmed, deleteFiles)` devolvendo `[]SourceRemoval`; `FileRemover` em `GeoDataBuildDependencies`; progresso do `VectorSource` repassado; testes
- [X] T006 Adapter `geofabrik`: índice em cache, escolha da menor região, download retomável com MD5, leitura do PBF em uma passada, anéis de água; testes com `httptest` e PBF de fixture
- [X] T007 Adapters `cachedir` e `fileremover`, com testes; `overpass` removido
- [X] T008 CLI: `cache list`/`cache clear`, `--delete-files`, progresso de transferência no `geodata build` (terminal e log), código 66; testes
- [X] T009 Composition root, README e CLAUDE.md
- [X] T011 Divisa entre regiões: ler o menor conjunto de regiões vizinhas que cobre a área, juntando as feições sem repetir, e avisar o tamanho antes de baixar um país inteiro; testes
- [ ] T010 Quickstart ao vivo com a Geofabrik (ver o PR)
