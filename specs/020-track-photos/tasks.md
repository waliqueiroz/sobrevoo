---
description: "Task list for feature implementation"
---

# Tarefas: Fotos no Trajeto

**Entrada**: Documentos de design de `/specs/020-track-photos/`

**Pré-requisitos**: `plan.md`, `spec.md`, `research.md`, `data-model.md`,
`contracts/cli.md`, `quickstart.md`

**Testes**: incluídos. A constituição do projeto (Princípio VI — Testes
Automatizados no Núcleo; Princípio X — Given/When/Then, builders e
isolamento por camada) exige testify e uber-go/mock e proíbe testes
tabulares: cada cenário é um `t.Run("should ...")` com `// given`,
`// when`, `// then`. As tarefas de teste ficam antes da implementação
correspondente e devem falhar primeiro. Nenhum teste automatizado toca
rede ou disco fora de diretório temporário: o adapter `photofile` usa
JPEG/PNG sintéticos gerados no próprio teste (EXIF montado byte a byte), e
fotos reais só entram no `quickstart.md`.

**Organização**: as tarefas são agrupadas por história de usuário
(P1–P3 de `spec.md`). Como na 018, há uma **Fase Foundational** de
verdade: `ActivityStart` no plano (formato 4), a porta `PhotoReader`, os
tipos e as regras do domínio, os sentinelas e a configuração são
compartilhados pelas três histórias, e nenhuma história fecha sem eles.

**Divisão do trabalho entre histórias**:

| História | O que entrega | Veículo |
|---|---|---|
| US1 (P1) | fotos no voo sem o voo parar: pinos permanentes, cartão centrado no instante da foto, fila de cartões | `--photos` em `fly`/`render frame`/`render all` (modo `overlay` padrão) |
| US2 (P2) | voo congelado em cada foto, vídeo alongado pelas pausas, duração ajustável, contagem conferida no `video` | `--photo-mode pause`, `--photo-duration`, `VideoRequest.FrameCount` |
| US3 (P3) | nenhuma foto no lugar errado: descartes com aviso, GPS, agrupamento com contador, recusas claras, sem fotos saída idêntica | avisos no resumo, `GroupPhotoPins`, impressão digital do conjunto |

Enquanto a US1 não existe, não há foto no vídeo. Enquanto a US2 não
existe, só o modo `overlay` funciona e `--photo-mode pause` é recusado
como ainda não suportado — nunca aceito em silêncio. Enquanto a US3 não
existe, o agrupamento e a impressão digital já estão na fundação, mas os
avisos de descarte ainda não chegam ao usuário.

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
`internal/infra/outbound/{photofile,jsonfile,config}`,
`internal/infra/inbound/cli/`. Builders em `internal/domain/builddomain`.
Regras de estilo: sem `ports.go`; a porta no arquivo do conceito
(`photo.go`), `//go:generate` acima dela; receivers curtos e
consistentes com o tipo; nome exportado nunca repete o pacote
(`photofile.NewReader`); receiver sem uso fica sem nome. Nenhuma
dependência nova no `go.mod`; `RenderVersion` não sobe.

---

## Phase 1: Setup (Shared Infrastructure)

**Propósito**: um ponto de partida próprio (branch), verde. Sem emenda
constitucional nesta etapa (research item 12).

- [x] T001 Confirmar o branch `020-track-photos` (a partir da `main` f254a3c) e `make build`, `make test`, `make lint` e `make generate` verdes antes de qualquer mudança (linha de base; `make generate` sem diff depois)

**Checkpoint**: repositório pronto para a Phase 2.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Propósito**: `ActivityStart` no plano e no arquivo (formato 4), porta,
tipos e regras do domínio, sentinelas, configuração e identidade do
conjunto — compartilhados pelas três histórias.

**⚠️ CRÍTICO**: nenhum trabalho de história de usuário pode começar até
esta fase estar completa.

### `ActivityStart` e formato do plano (FR-004)

- [x] T002 [P] Testes de `CameraPlan` em `internal/domain/camera_plan_test.go`: `NewCameraPlan` guarda `ActivityStart`; `Validate` recusa relógio sem início e distância com início, nomeando o campo; `ID()` difere entre planos que só diferem no início e é igual para o mesmo início
- [x] T003 `CameraPlan.ActivityStart *time.Time`, parâmetro novo ao final de `NewCameraPlan`, `Validate` e `ID()` incluindo o instante, em `internal/domain/camera_plan.go`; ajustar os chamadores (`camera_planning.go`, `jsonfile/camera_plan_reader.go`, builder e testes) para compilar
- [x] T004 [P] Testes de planejamento em `internal/domain/camera_planning_test.go`: trajeto com relógio preenche `ActivityStart` com a hora do primeiro ponto da rota tratada (a origem de `ActivityElapsed`); trajeto sem horários utilizáveis deixa `nil`
- [x] T005 `PlanCamera` preenche `ActivityStart` em `internal/domain/camera_planning.go` (depende de T003)
- [x] T006 [P] Testes do arquivo de plano em `internal/infra/outbound/jsonfile/camera_plan_exporter_test.go` e `camera_plan_reader_test.go`: exporta `format_version` 4 com `summary.activity_start` (instante e `null`); lê de volta igual; arquivo versão 3 recusado com `ErrPlanFormatVersionUnsupported`; versão 4 sem o campo recusada como arquivo inválido
- [x] T007 `format_version` 3 → 4 e `summary.activity_start` em `internal/infra/outbound/jsonfile/camera_plan_file.go` e `camera_plan_reader.go` (depende de T003, T006)
- [x] T008 [P] Builder em `internal/domain/builddomain/camera_plan_builder.go`: `WithActivityStart`/`WithoutActivityStart`, defaults coerentes com a referência de tempo do builder

### Porta, tipos e regras do domínio (FR-005 a FR-009, FR-014, FR-015, FR-017, FR-018)

- [x] T009 Sentinelas novos em `internal/domain/errors.go`: `ErrInvalidPhotoOptions`, `ErrPhotosRequireClock`, `ErrPhotoPathInvalid` (data-model.md), comentários em inglês no padrão dos existentes
- [x] T010 [P] Testes de opções em `internal/domain/photo_test.go`: `ParsePhotoMode` aceita `overlay`/`pause` e recusa o resto com `ErrInvalidPhotoOptions` listando os modos; `PhotoConfig.Validate` recusa duração zero/negativa/não finita e modo desconhecido; `Requested` falso sem caminhos (FR-018)
- [x] T011 [P] Testes de `PlacePhotos` em `internal/domain/photo_test.go`: foto dentro do intervalo posiciona com `Elapsed` e ponto do marcador interpolado; extremos do intervalo entram; fora do intervalo, sem hora e não decodificável descartam com aviso nomeando o arquivo; GPS manda no ponto e não no instante; plano sem `ActivityStart` recusa com `ErrPhotosRequireClock` antes de julgar foto; ordem por hora com desempate por nome (FR-005 a FR-007)
- [x] T012 [P] Testes de `GroupPhotoPins` em `internal/domain/photo_test.go`: pontos a ~8 m agrupam com contador; pontos a mais de 25 m não agrupam; fileira de fotos não encadeia pontos distantes num grupo só (líder, research item 6); ponto do grupo é a média dos membros (FR-009)
- [x] T013 [P] Testes de `PhotoTimeline` modo `overlay` em `internal/domain/photo_test.go`: um quadro de saída por quadro do plano; alpha centrado no instante da foto com fade de 0,25 s; cartões que se sobreporiam fazem fila com duração inteira; cartão nos extremos deslocado para caber; fila além do fim cortada pelo último quadro; sem fotos, linha do tempo identidade (FR-011, FR-014, FR-015)
- [x] T014 [P] Testes de `PhotoTimeline` modo `pause` em `internal/domain/photo_test.go`: inserção de `round(duração × fps)` quadros depois do quadro do instante, repetindo esse quadro; fade+escala de 0,3 s nas pontas; fotos no mesmo instante inserem em sequência; nenhum quadro do plano removido nem reordenado; contagem total = plano + soma das pausas (FR-012, FR-015)
- [x] T015 [P] Testes de `PhotoSet.Fingerprint` em `internal/domain/photo_test.go`: vazia sem fotos; muda com conteúdo, instante resolvido, ponto, modo ou duração; igual para as mesmas fotos resolvidas (FR-017)
- [x] T016 Porta e tipos em `internal/domain/photo.go` conforme `data-model.md`: `PhotoReader` (com seu `//go:generate` acima), `PhotoMode` + `ParsePhotoMode`, `PhotoConfig` + `Validate`/`Requested`, `Photo`, `PlacedPhoto`, `PhotoPin`, `CardState`, `OutputFrame`, `PhotoTimeline`, constantes de desenho/regra (25 m, 72%, teto de altura, fades, pino de 36 px, âmbar) (depende de T009)
- [x] T017 Regras em `internal/domain/photo.go`: `PlacePhotos`, `GroupPhotoPins`, `PhotoTimeline`, `PhotoSet.Fingerprint` (depende de T010 a T016)
- [x] T018 `make generate` e conferir o mock novo em `internal/domain/mockdomain/photo_reader.go`, sem diff ao gerar de novo
- [x] T019 [P] Builders em `internal/domain/builddomain/`: `raw_photo_builder.go`, `track_photo_builder.go`, `photo_options_builder.go` (defaults sensatos, `WithCampo`/`WithoutCampo`, `Build()` — Princípio X), só os que os testes das histórias pedirem

### Pedidos, identidade e configuração (FR-016 a FR-018)

- [x] T020 [P] Testes de identidade em `internal/domain/frame_set_test.go`: `NewFrameMark` sem impressão digital produz exatamente o `FrameSetID` de hoje (valor conhecido fixado no teste); com impressão, o conjunto difere de qualquer outro modo/duração/fotos (FR-017)
- [x] T021 `Photos PhotoConfig` em `SingleFrameRequest`/`FrameSetRequest` (`internal/domain/frame_set.go`), `FlightRequest` (`internal/domain/flight.go`) e `VideoRequest` + `FrameCount` (`internal/domain/video.go`); `NewFrameMark` com a impressão digital opcional (hash intacto sem fotos); `Warnings []string` em `RenderSummary` (`internal/domain/render_summary.go`) e `VideoSummary` (`internal/domain/video.go`) (depende de T016, T020)
- [x] T022 [P] Testes de verificação em `internal/domain/frame_verification_test.go`: `Verify(plan, count)` espera a contagem dada; zero espera os quadros do plano; contagem divergente recusa com os sentinelas de hoje (FR-016)
- [x] T023 `FrameDirectory.Verify(plan, frameCount)` em `internal/domain/frame_verification.go`, ajustando os chamadores (depende de T022)
- [x] T024 [P] Testes de configuração em `internal/infra/outbound/config/config_test.go`: `PhotoDefaults` = `overlay`/1,6 s/2 s
- [x] T025 `PhotoDefaults` em `internal/infra/outbound/config/config.go` (tipos próprios, sem importar o domínio), resolvido em `Load()` sem tocar disco
- [x] T026 [P] Testes de mapeamento em `cmd/sobrevoo/config_mapping_test.go`: `PhotoDefaults` da configuração viram os padrões de flag, sem o pacote `config` importar o domínio
- [x] T027 Mapeamento em `cmd/sobrevoo/config_mapping.go` (depende de T025, T026)
- [x] T028 [P] Testes de códigos de saída em `internal/infra/inbound/cli/exit_code_test.go`: `ErrInvalidPhotoOptions` → 67, `ErrPhotosRequireClock` → 68, `ErrPhotoPathInvalid` → 69
- [x] T029 Códigos 67–69 em `internal/infra/inbound/cli/exit_code.go` (depende de T009, T028)

**Checkpoint**: fundação pronta — as histórias podem começar. O plano já
carrega `ActivityStart` e o arquivo antigo já é recusado pedindo
regeneração, mesmo sem nenhuma flag de foto existir ainda.

---

## Phase 3: User Story 1 — Ver as fotos do passeio sobre o voo, sem o voo parar (Priority: P1) 🎯 MVP

**Objetivo**: `fly`/`render frame`/`render all` com `--photos` desenham
pinos permanentes no traçado e cartões centrados no instante de cada foto,
em fila quando se atropelam, sem mudar duração nem contagem de quadros.

**Teste Independente**: `quickstart.md` itens 1–2 e 4 (sem fotos idêntico;
com fotos, 3 pinos — um com contador 2 — e 4 cartões em fila no caso
real; etapas separadas concordam com o `fly`).

### Testes para a História de Usuário 1 ⚠️

- [x] T030 [P] [US1] Testes do adapter em `internal/infra/outbound/photofile/photo_reader_test.go`: pasta contribui só com JPEG/PNG do primeiro nível (resto ignorado); arquivo contribui consigo; caminho inexistente e HEIC explícito recusam com `ErrPhotoPathInvalid`; mesma foto duas vezes entra uma; JPEG corrompido volta marcado sem imagem; `ContentID` é o SHA-256 dos bytes (FR-001, FR-002, FR-006)
- [x] T031 [P] [US1] Testes de EXIF em `internal/infra/outbound/photofile/exif_test.go`: `DateTimeOriginal` + `OffsetTimeOriginal` viram o instante absoluto certo; sem offset, fuso local; GPS com hemisférios vira coordenada; orientação 1–8 endireita; EXIF torto (offset fora do arquivo, racional zerado, endian trocado) degrada para dado ausente, nunca erro nem invenção; PNG com `eXIf` lido pelo mesmo parser, PNG sem EXIF sem hora (FR-002, FR-003)
- [x] T032 [P] [US1] Testes de desenho em `internal/domain/frame_photo_test.go`: cartão com 72% da largura, teto de altura, vertical em *cover* quase quadrado, horizontal inteira encolhendo para caber, borda/cantos/sombra, alpha do fade; pino de 36 px em 540 escalando com a largura, ponta no ponto, contador do grupo, âmbar maior com cartão na tela; pino fora do quadro/atrás da câmera/atrás do terreno não desenha; perfil de elevação desvanecido na proporção do cartão; sem fotos, quadro byte a byte igual ao de hoje (FR-008, FR-010, FR-013, FR-017)
- [x] T033 [P] [US1] Testes de serviço em `internal/application/frame_service_test.go` (porta mockada): com fotos, desenha pela linha do tempo e o resumo pede a contagem de saída; `DrawFrame` numera quadros de saída e recusa fora do intervalo nomeando-o; plano sem relógio recusa antes de ler foto; sem fotos, a porta nunca é chamada e o desenho é o de hoje (FR-005, FR-015)
- [x] T034 [P] [US1] Testes de CLI em `internal/infra/inbound/cli/photo_test.go`, `fly_test.go`, `render_frame_test.go`, `render_all_test.go` (serviços mockados): flags traduzidas para `PhotoConfig` com os padrões da configuração; `--photos` repetível acumula; `--photo-mode`/`--photo-duration` sem `--photos` é erro de uso (código 2) (FR-001, FR-018)

### Implementação da História de Usuário 1

- [x] T035 [US1] Parser EXIF à mão em `internal/infra/outbound/photofile/exif.go`: APP1 do JPEG e `eXIf` do PNG, TIFF nos dois endians, `Orientation`, `DateTimeOriginal`, `OffsetTimeOriginal`, GPS; degradação para dado ausente (research item 1) (depende de T031)
- [x] T036 [US1] Adapter em `internal/infra/outbound/photofile/photo_reader.go`: `Reader`, `NewReader`, expansão de pastas/arquivos, dedupe, decode JPEG/PNG da stdlib, orientação aplicada, fuso local sem offset, `ContentID` (depende de T030, T035)
- [x] T037 [US1] Desenho em `internal/domain/frame_photo.go`: pino (círculo, pictograma, ponta, contador, âmbar) com projeção e oclusão pelo depth buffer existente; cartão (cover, borda, sombra, cantos, amostragem bilinear determinística, faixa em gradiente) (depende de T032)
- [x] T038 [US1] `NewSceneWithPhotos` e `Scene.RenderOutput` em `internal/domain/frame_scene.go`, ordem traçado → pinos → marcador → sobreposição → gradiente → cartão; `Render` atual intacto; alpha do perfil em `internal/domain/frame_screen_overlay.go` (depende de T037)
- [x] T039 [US1] `FrameService` com `photoReader` ao final do construtor em `internal/application/frame_service.go`: validar → recusar sem relógio → ler → resolver → agrupar → linha do tempo → identidade com impressão digital → desenhar quadros de saída; sem fotos, caminho de hoje sem tocar a porta (depende de T033, T038)
- [x] T040 [US1] Flags compartilhadas em `internal/infra/inbound/cli/photo.go` e fiação em `fly.go`, `render_frame.go`, `render_all.go`; `FlightService` repassa `Photos` em `internal/application/flight_service.go`; `photofile.NewReader` conectado em `cmd/sobrevoo/main.go`; `make generate` para os mocks de serviço afetados (depende de T034, T036, T039)
- [x] T041 [US1] Validar `quickstart.md` itens 1–2 com o caso real de Itaquara (3 pinos, contador 2, 4 cartões em fila, mesma duração) e registrar o resultado

**Checkpoint**: US1 funcional e demonstrável — o vídeo estilo Relive no
modo padrão. `--photo-mode pause` ainda é recusado como não suportado.

---

## Phase 4: User Story 2 — Pausar o voo em cada foto (Priority: P2)

**Objetivo**: `--photo-mode pause` congela o voo em cada foto e alonga o
vídeo pela soma das pausas; `--photo-duration` ajusta os dois modos; o
comando `video` reconhece a sequência alongada pelas mesmas flags.

**Teste Independente**: `quickstart.md` itens 3–4 (duração = sem fotos +
soma das pausas; etapas separadas com as flags concordam, sem as flags a
sequência alongada é recusada).

### Testes para a História de Usuário 2 ⚠️

- [x] T042 [P] [US2] Testes de serviço em `internal/application/video_service_test.go` (porta mockada): contagem de `FrameCount` positivo; contagem recalculada das fotos com os mesmos avisos; os dois discordando recusa com `ErrInvalidPhotoOptions`; zero e sem fotos espera os quadros do plano; resumo mostra a contagem de saída (FR-016)
- [x] T043 [P] [US2] Testes de serviço em `internal/application/flight_service_test.go`: `Fly` repassa `Photos` ao desenho e `FrameCount` da contagem desenhada ao vídeo, sem reler fotos; sem fotos, repassa zero (FR-016)
- [x] T044 [P] [US2] Testes de CLI em `internal/infra/inbound/cli/video_test.go` e `photos_test.go` (serviços mockados): flags de foto no `video` traduzidas como nos outros comandos; duração padrão muda com o modo (1,6 s/2 s) e `--photo-duration` sobrescreve nos dois (FR-012, FR-018)

### Implementação da História de Usuário 2

- [x] T045 [US2] `VideoService` com `photoReader` ao final do construtor em `internal/application/video_service.go`: resolver a contagem esperada (fotos → `FrameCount` → plano), `Verify(plan, count)`, `EncodeJob` e resumo com a contagem de saída (depende de T042)
- [x] T046 [US2] Flags de foto em `internal/infra/inbound/cli/video.go`; duração padrão por modo em `photos.go`; remover a recusa temporária do modo `pause` da US1 (depende de T044, T045)
- [x] T047 [US2] Validar `quickstart.md` itens 3–4 (pausas de 2 s e 3 s, overlay de 2,5 s, etapas separadas, recusa sem flags) e registrar o resultado

**Checkpoint**: US1 + US2 funcionais — os dois modos validados no
protótipo, com a contagem conferida de ponta a ponta.

---

## Phase 5: User Story 3 — Nunca posicionar uma foto no lugar errado (Priority: P3)

**Objetivo**: descartes com aviso nomeando o arquivo, GPS respeitado,
agrupamento visível, recusas claras antes de desenhar, e a garantia de que
sem fotos nada mudou — chegando ao usuário, não só existindo no domínio.

**Teste Independente**: `quickstart.md` itens 5–7 (HEIC/caminho/modo/
duração/sem relógio recusados com os códigos certos; só descartadas sai
sem fotos com sucesso; interrupção retoma; offline igual).

### Testes para a História de Usuário 3 ⚠️

- [x] T048 [P] [US3] Testes de avisos em `internal/application/frame_service_test.go` e `video_service_test.go`: descartes viram `Warnings` no resumo, um por foto, nomeando arquivo e motivo; todas descartadas desenha/junta sem fotos com sucesso; avisos não duplicam entre desenho e vídeo no `fly` (FR-006)
- [x] T049 [P] [US3] Testes de CLI em `internal/infra/inbound/cli/fly_test.go`, `render_all_test.go`, `video_test.go` (serviços mockados): avisos impressos em `stderr` com prefixo `Warning:`, uma vez por execução, código de saída 0; resumos de sucesso sem linha nova (contracts/cli.md)
- [x] T050 [P] [US3] Testes de conjunto em `internal/application/frame_service_test.go`: diretório com conjunto de outras fotos/modo/duração recusa sem `--overwrite` e redesenha com; conjunto sem fotos de antes continua reaproveitável sem `--photos` (FR-017)

### Implementação da História de Usuário 3

- [x] T051 [US3] Avisos do resumo impressos em `internal/infra/inbound/cli/photo.go` e chamados por `fly.go`, `render_frame.go`, `render_all.go`, `video.go` — uma vez por execução, em `stderr` (depende de T048, T049)
- [x] T052 [US3] Conferir de ponta a ponta, com teste ou validação registrada, que nenhum caminho sem `--photos` chama a porta, muda pixel ou invalida conjunto antigo: busca por chamadas novas fora do ramo de fotos e `RenderVersion` intacta em `internal/domain/render_tuning.go` (FR-017, FR-020)
- [x] T053 [US3] Validar `quickstart.md` itens 5–7 (recusas e códigos 67/68/69/2/18/37, GPS fora do traçado, interrupção e retomada, offline) e registrar o resultado

**Checkpoint**: as três histórias funcionais — fotos entram nos dois
modos, e nenhuma foto entra no lugar errado em silêncio.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Propósito**: documentação e verificação final da etapa inteira.

- [x] T054 [P] README.md: fotos no trajeto (`--photos`, modos, duração, descartes com aviso, HEIC fora e conversão, plano antigo pedindo regeneração), códigos de saída 67–69
- [x] T055 [P] CLAUDE.md: etapa 20 no resumo e nas seções de arquitetura (porta `PhotoReader`, adapter `photofile`, `ActivityStart`/formato 4, linha do tempo de saída, `RenderVersion` intacta)
- [x] T056 `quickstart.md` inteiro executado com o caso real de Itaquara e o resultado registrado; qualquer divergência vira correção ou limitação documentada na spec, nunca silêncio
- [x] T057 Verificação final: `make build`, `make test`, `make lint` e `make generate` verdes (generate sem diff), `go.mod` sem dependência nova, e revisão de que nenhum arquivo fora do escopo da etapa foi alterado

---

## Phase 7: Correções do review do PR #7 (2026-12-25)

**Propósito**: os três comentários do review do PR já rebaseado sobre a
main pós-etapa 019.

- [x] T058 Cartão que a fila deixa com menos que os fades e um quadro em opacidade total no fim do voo não conta como exibido: `overlayCardStarts` exige o mínimo visível (`2*fade+1`, ou o cartão inteiro se mais curto) e abaixo disso a foto fica de fora com o mesmo aviso, fora da contagem e sem pino (FR-014); testes do cartão de 1 quadro e da fronteira exata do mínimo, sem quebrar o cartão único do fim puxado para caber inteiro
- [x] T059 `--photo-time-shift` só desloca a hora de parede local: `Photo.TimeSource` (offset/GPS/local) registrado na leitura EXIF, regra movida do serviço de aplicação para `domain.PlacePhotos` (Princípio IX), ajuda da flag, contrato CLI, spec (FR-003), README e CLAUDE.md atualizados; testes dos três casos em conjunto misto e da origem registrada pelo leitor
- [x] T060 Referências obsoletas ao branch renumerado trocadas para `020-track-photos` (spec, plan, quickstart, T001) e "etapa 19" das fotos para etapa 20 (plan, T055); as menções à etapa 019 do PR #5 ficam
- [x] T061 Descrição do PR #7 atualizada: flags de foto fora do `video`, spec em `specs/020-track-photos/`, 66 do cache (etapa 019 já mergeada) e 67–69 das fotos; validação completa (`go test ./... -count=1`, vet, gofmt, `-race` nos pacotes tocados) e caso real de Itaquara conferido

---

## Dependências e Ordem de Execução

### Dependências entre Fases

- **Setup (Phase 1)**: sem dependências.
- **Foundational (Phase 2)**: depende do Setup — **bloqueia todas as
  histórias**. Dentro dela, `ActivityStart` (T002–T008) e o domínio de
  fotos (T009–T019) são trilhas independentes; pedidos/identidade/
  configuração (T020–T029) dependem dos tipos de T016.
- **US1 (Phase 3)**: depende da Foundational.
- **US2 (Phase 4)**: depende da US1 (o modo `pause` reusa posicionamento,
  cartão, pinos e linha do tempo do `overlay`).
- **US3 (Phase 5)**: depende da US1; os avisos do `video` (T048) dependem
  também da US2.
- **Polish (Phase 6)**: depende das três histórias.

### Dentro de Cada História

- Testes escritos e falhando antes da implementação correspondente.
- Domínio antes de aplicação; aplicação antes de CLI; `exit_code.go`
  depois do sentinela que ele mapeia.
- `make generate` imediatamente depois de qualquer tarefa que muda uma
  interface (T018, T040).

### Oportunidades de Paralelização

- Na Foundational, as trilhas `ActivityStart` e domínio de fotos andam em
  paralelo; dentro de cada uma, os testes marcados [P] são arquivos
  diferentes.
- Dentro da US1, os testes T030–T034 são paralelos entre si; o adapter
  (T035–T036) e o desenho (T037–T038) são pacotes diferentes — paralelos
  depois que a fundação existe. Serviço (T039) e CLI/fiação (T040) fecham
  a história.
- US2 e US3 editam em grande parte os mesmos arquivos da US1
  (`frame_service.go`, `photos.go`, comandos): dentro de cada uma, os
  testes são paralelos; a implementação é sequencial por arquivo.

---

## Estratégia de Implementação

### MVP Primeiro (Somente História de Usuário 1)

1. Completar Phase 1: Setup.
2. Completar Phase 2: Foundational (CRÍTICO — bloqueia todas as histórias).
3. Completar Phase 3: História de Usuário 1 (modo `overlay`).
4. **PARAR E VALIDAR**: `quickstart.md` itens 1–2 e 4.
5. Implantar/demonstrar se estiver pronta.

### Entrega Incremental

1. Setup → Foundational → US1 (MVP) → validar → demonstrar.
2. US2 (modo `pause`, duração, contagem no `video`) → validar.
3. US3 (avisos ao usuário, recusas, garantia sem fotos) → validar.
4. Polish (README, CLAUDE.md, quickstart inteiro, verificação final).

Cada história agrega valor sem quebrar as anteriores: a US2 só acrescenta
o segundo modo e a contagem ao que a US1 desenha, e a US3 só faz os
descartes e as recusas chegarem ao usuário com a clareza que a fundação já
decidiu.
