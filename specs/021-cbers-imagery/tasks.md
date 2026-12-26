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
  distintas, idade da cena CBERS, com testes. (A caixa de cobertura da
  primeira versão saiu no review, T020.)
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
- [x] T010 Fallback declarado do detalhe (sem cena cobrindo,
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
  fallback ao vivo fora da extensão que o arquivo declara; recusas `--style map` e
  `--only elevation` com `cbers`.
- [x] T019 Commits lógicos, push agrupado e PR aberto para revisão do
  usuário (sem merge). PR #8.

## Fase 6: Review do PR #8 (2026-12-26)

- [x] T020 Caixa fixa da extensão do arquivo fora do domínio (Princípio
  IV): o catálogo decide, sem coordenada de região embutida; área fora da
  extensão cai no fallback de nenhuma cena, com o texto corrigido em
  spec, README, CLAUDE.md e ajuda da CLI.
- [x] T021 Miniaturas que falham contadas, nunca silenciosas: timeout
  próprio por miniatura, parada após três falhas seguidas e, sem nenhuma
  estimativa, erro de download para o fallback nomear o catálogo
  inacessível; testes de falha total, parada e timeout.
- [x] T022 Desempate por data só com nuvem estimada: empate de nuvem
  medida mantém a ordem de ID de sempre (FR-002), com teste dos dois
  lados.
- [x] T023 Falha ao ler a janela da cena CBERS escolhida nomeia
  `--imagery sentinel` no erro; fallback também na leitura fica para uma
  próxima etapa.

## Fase 7: Segunda rodada do review do PR #8 (2026-12-26)

- [x] T024 Timeout da miniatura não é interrupção: quando o timeout
  próprio da miniatura vence com o build vivo, a falha é de download
  contada (a próxima candidata é estimada e, sem estimativa, o fallback
  declarado vale), sem embrulhar a sentinela de interrupção; testes com
  segunda candidata utilizável e `NotErrorIs` de interrupção.
