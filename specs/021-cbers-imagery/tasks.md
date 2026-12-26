# Tarefas: Imagem CBERS-4A no `geodata build` (etapa 021)

**Entrada**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/geodata-build.md](contracts/geodata-build.md)

## Fase 1: Domínio

- [x] T001 `ImagerySource` (`sentinel`/`cbers`), campo `Imagery` no pedido
  com validação no construtor (fonte desconhecida; `cbers` com estilo
  `map`; `cbers` sem mapa base) e testes.
- [x] T002 `SatelliteScene.Imagery` e `CloudCoverEstimated`; desempate de
  nuvem igual pela cena mais recente em `SelectScenes`, com teste.
- [x] T003 Atribuição e procedência derivadas das cenas realmente usadas
  (CBERS CC BY 4.0; nota de fallback na procedência), com testes.
- [x] T004 Avisos de domínio: fallback com motivo, costura de fontes
  distintas, idade da cena CBERS; caixa de cobertura do arquivo e o teste
  de interseção com a área, com testes.
- [x] T005 `ComposeRequest.Imagery` e `GeoDataBuildSummary.Imagery`.

## Fase 2: Catálogos

- [x] T006 Pacote compartilhado `stac`: leitura de feature, geometria,
  pegada e anéis; `earthsearch` passa a usá-lo sem mudar comportamento
  (suíte existente verde).
- [x] T007 Adapter `inpe` da porta `SceneCatalog`: busca no STAC do INPE
  sem janela de doze meses, mais recentes primeiro, retry uma vez em
  429/5xx, só POST ao próprio endpoint para paginar, erros como
  `ErrGeoDataDownloadFailed` e interrupção nomeada.
- [x] T008 Estimativa de nuvem pela miniatura (janela da área, pixels
  brilhantes e pouco saturados, nodata fora do denominador), filtro por
  `--max-cloud` sobre a estimativa, candidata sem miniatura descartada,
  teto de candidatas estimadas; testes com `httptest` e miniaturas
  sintéticas.

## Fase 3: Aplicação e composição

- [x] T009 `GeoDataBuildDependencies.CbersSceneCatalog`; detalhe pelo
  catálogo do pedido, entorno sempre Sentinel-2; testes com mocks.
- [x] T010 Fallback declarado do detalhe (fora da cobertura, sem cena,
  nuvem acima do limite, catálogo inacessível/ausente) com aviso e
  procedência verdadeira; interrupção nunca vira fallback; testes.
- [x] T011 Correção de cor CBERS no `basemapcomposer` (percentis 2–98% por
  canal + saturação 1,6×, constantes nomeadas), só para a fonte CBERS,
  antes das feições; testes de pixel.
- [x] T012 Timeout/retry do GDAL mais folgados para cenas CBERS, sem
  afrouxar as demais fontes; teste da linha de ambiente.

## Fase 4: CLI, configuração e documentação

- [x] T013 `config.BuildDefaults.Imagery` (padrão `sentinel`), mapeamento
  no composition root, fiação do catálogo do INPE; testes.
- [x] T014 Flag `--imagery` no `geodata build` e resumo com fonte pedida,
  nuvem estimada e avisos novos; testes de CLI com serviço mockado.
- [x] T015 README (opção, padrão, cobertura, arquivo esparso, nuvem
  estimada, correção, artefatos, fallback, entorno) e CLAUDE.md (etapa 21).

## Fase 5: Validação

- [x] T016 Suíte completa verde: `go test ./... -count=1`, vet, gofmt,
  `-race` nos pacotes tocados.
- [x] T017 Build ao vivo `--imagery cbers` do GPX real de Itaquara em HOME
  isolado: cena escolhida, correção, procedência/atribuição, quadro de
  conferência comparado à prévia aprovada.
- [x] T018 Build ao vivo padrão (Sentinel-2) provando que nada mudou;
  fallback ao vivo fora da América do Sul; recusas `--style map` e
  `--only elevation` com `cbers`.
- [ ] T019 Commits lógicos, push agrupado e PR aberto para revisão do
  usuário (sem merge).
