# Plano de Implementação: Fotos no Trajeto

**Branch**: `020-track-photos` | **Data**: 2026-12-25 | **Especificação**: [spec.md](./spec.md)

**Entrada**: Especificação de funcionalidade de `/specs/020-track-photos/spec.md`

**Nota**: Este template é preenchido pelo comando `/speckit-plan`; sua definição descreve o fluxo de execução.

## Resumo

Acrescenta fotos do passeio ao vídeo, estilo Relive: `--photos
<dir-ou-arquivo>` (repetível) em `fly`, `render frame` e `render all`
(o `video` não tem flags de foto: a contagem do conjunto vai na marca
dos quadros), `--photo-mode
overlay|pause` (padrão `overlay`: cartão de ~1,6 s sobre o voo em
movimento; `pause`: voo congelado ~2 s por foto) e `--photo-duration`. A
foto é posicionada pela hora EXIF cruzada com o relógio do trajeto — o
plano de câmera ganha `ActivityStart`, o instante absoluto do primeiro
ponto, e o arquivo de plano sobe de versão 3 → 4, com plano antigo recusado
pedindo regeneração (precedente da 014) — e pelo GPS da foto quando houver.
Pinos de câmera permanentes marcam os pontos no traçado (agrupados a menos
de ~25 m, âmbar e maior enquanto o cartão está na tela, sem linha ligando
pino a cartão). Uma porta nova (`PhotoReader`), um adapter novo
(`photofile`: expansão de pastas, EXIF lido à mão, decode JPEG/PNG da
biblioteca padrão, orientação aplicada), uma linha do tempo de saída no
domínio (`PhotoTimeline`: quadro de saída → quadro do plano + estado do
cartão; o `pause` insere quadros duplicados do instante da foto) e
`FrameMark.FrameCount` (a contagem do conjunto na marca de cada quadro). Sem `--photos`, os pixels são idênticos aos de
hoje e `RenderVersion` não sobe; com fotos, a identidade do conjunto de
quadros inclui a impressão digital das fotos e da configuração. Nenhuma
dependência nova, nenhuma rede, nenhuma emenda constitucional.

## Contexto Técnico

**Linguagem/Versão**: Go 1.26.4 (`go.mod`), sem mudança.

**Dependências Principais**: nenhuma dependência nova — só a biblioteca
padrão: `image/jpeg` e `image/png` para decodificar, `image` como tipo da
foto já endireitada que cruza a porta, `crypto/sha256` para a impressão
digital do conteúdo (já usado nas identidades), `time` para os instantes.
O EXIF é parseado à mão sobre os segmentos APP1 do JPEG (e o bloco `eXIf`
do PNG, pelo mesmo parser TIFF). HEIC fica fora: sem decoder na biblioteca
padrão, e uma dependência pesada não se justifica (research item 1).

**Armazenamento**: nenhum arquivo novo. O arquivo de plano ganha
`summary.activity_start` e sobe para `format_version` 4; o conjunto de
quadros continua no diretório de sempre, com a identidade estendida quando
há fotos. As fotos são lidas do lugar onde o usuário as apontou e nunca
copiadas nem guardadas pela ferramenta.

**Testes**: `go test ./... -cover`, `testify` + `uber-go/mock`, sem mudança
de ferramenta. O adapter `photofile` é testado com JPEG/PNG sintéticos
gerados no próprio teste (EXIF montado byte a byte); o domínio, com fotos
sintéticas em memória; a validação com fotos reais é manual
(`quickstart.md`, caso de Itaquara).

**Plataforma-Alvo**: CLI de linha de comando, macOS/Linux/Windows, sem
mudança — nenhum binário externo novo, nenhuma rede.

**Tipo de Projeto**: CLI de projeto único (`cmd/sobrevoo`), sem mudança de
estrutura.

**Metas de Desempenho**: nenhuma meta numérica nova. O custo novo é
decodificar cada foto uma vez por execução e amostrar o cartão nos quadros
em que ele está na tela (amostragem bilinear determinística, desenhada em
série depois do terreno, como a sobreposição de tela já é). Os pinos são
desenhados por quadro a partir da projeção e do depth buffer existentes.
Foto de celular em resolução cheia fica em memória decodificada durante o
desenho — é o custo aceito de não reduzir qualidade; nenhuma cópia
reduzida é guardada.

**Restrições**: sem `--photos`, pixels idênticos e `RenderVersion`
intacta (FR-017); foto sem hora utilizável ou fora do intervalo é aviso e
descarte, nunca posição inventada (FR-006); fotos exigem relógio, recusado
antes de desenhar (FR-005); plano antigo recusado pedindo regeneração
(FR-004); offline, sem dependência nova, sem emenda (FR-019); nenhuma
redução de qualidade em nenhum caso.

**Escala/Escopo**: um trajeto e as fotos de um passeio por execução —
dezenas de fotos, não uma biblioteca inteira. Pasta é lida só no primeiro
nível, sem recursão.

## Verificação da Constituição

*PORTÃO: Deve passar antes da Fase 0 de pesquisa. Reverificar após o design da Fase 1.*

Nenhuma emenda é necessária: as fotos são arquivos locais do usuário, lidos
offline com a biblioteca padrão. A exceção de rede dos Princípios IV/V
(emenda 1.4.0) continua sendo só o `geodata build` da etapa 018.

| Princípio | Verificação |
|---|---|
| I. Arquitetura Hexagonal | O núcleo ganha só tipos e regras (`internal/domain/photo.go`: opções, foto posicionada, agrupamento, `PhotoTimeline`, desenho do cartão e dos pinos em `frame_photo.go`) e orquestração nos serviços existentes. Ler arquivo, expandir pasta e parsear EXIF vivem no adapter novo `internal/infra/outbound/photofile`; nenhum filesystem cruza a fronteira. A imagem que cruza a porta é `image.Image`, tipo puro da biblioteca padrão, já endireitada pelo adapter. |
| II. Portas para Toda Dependência Externa | A única dependência externa nova — os arquivos de foto do usuário — é a porta `PhotoReader`, declarada no domínio ao lado da entidade que produz (`photo.go`), como `TrackParser` em `track.go`. Decode e EXIF são biblioteca padrão e código próprio dentro do adapter; nenhuma função pura da biblioteca padrão ganhou porta à toa. |
| III. Entrypoints Descartáveis | A CLI só traduz flags em `PhotoConfig`, avisos em linhas `Warning:` e sentinelas em códigos de saída — nenhuma regra de posicionamento, fila ou agrupamento nela; uma futura GUI chamaria os mesmos serviços com as mesmas opções. As flags de foto são compartilhadas pelos quatro comandos por um helper da CLI, como aparência e sobreposição já são. |
| IV. Neutralidade Geográfica | Nenhum dado de região nenhuma vem embutido; hora, GPS e imagem vêm dos arquivos do próprio usuário, e o comportamento é idêntico para qualquer trajeto e qualquer foto, em qualquer lugar do mundo. O único ponto que depende do ambiente é documentado: sem `OffsetTimeOriginal`, a hora de parede da foto é lida no fuso local da máquina (spec, Clarifications) — não é dado geográfico embutido, é a leitura da hora que a foto carrega. |
| V. Funcionamento Offline | Nenhum comando acessa a rede por causa das fotos; nenhum serviço, chave ou conta é envolvido. A exceção do comando de preparação da 018 não é tocada nem estendida. |
| VI. Testes Automatizados no Núcleo | Domínio e application testados com `PhotoReader` mockado (`mockdomain`), sem disco: posicionamento, agrupamento, fila, linha do tempo e desenho com fotos sintéticas em memória. O adapter é testado isolado com arquivos sintéticos em diretório temporário; a CLI, com os serviços mockados (`mockapplication`). |
| VII. Erros Sentinela no Domínio | Três sentinelas novos em `errors.go` (`ErrInvalidPhotoOptions`, `ErrPhotosRequireClock`, `ErrPhotoPathInvalid`), códigos de saída 67–69, na sequência dos códigos existentes (até 66, da etapa 019). Foto inutilizável não é erro: é aviso no resumo. O adapter traduz I/O e formato para esses sentinelas; o núcleo nunca vê erro de infra. |
| VIII. Configuração Injetada | Os padrões de foto (modo, duração do `overlay`, duração do `pause`) vivem em `config` como `PhotoDefaults`, mapeados pelo composition root e injetados na CLI como os demais padrões; as constantes de desenho (72%, fades, pino de 36 px, agrupamento de 25 m) são constantes de domínio vindas dos protótipos, como as da sobreposição. O núcleo nunca lê ambiente, arquivo ou flag — nem o fuso local, que é resolvido dentro do adapter ao ler a foto. |
| IX. Portas/Service Layer/Regra de Negócio | Nenhum serviço novo: `FrameService` e `VideoService` ganham a porta `PhotoReader` ao final do construtor, e `FlightService` só repassa as opções e a contagem de quadros. Regra de negócio no domínio (validação das opções, `PlacePhotos`, `GroupPhotoPins`, `PhotoTimeline`, desenho); os serviços só orquestram ler → resolver → desenhar/juntar. Porta nomeada pelo papel, no arquivo do conceito, `//go:generate` acima dela, mock em `mockdomain`. Adapter nomeado pela tecnologia (`photofile`, como `pngfile`/`jsonfile`), construtor curto sem repetir o pacote (`photofile.NewReader`). |
| X. Testes: Given/When/Then, Builders, Isolamento | Sem mudança de convenção: cada cenário é um `t.Run("should ...")` com `// given`/`// when`/`// then`, sem tabulares; builders em `builddomain` para os tipos novos repetitivos (`Photo`, `PlacedPhoto`, `PhotoConfig`) se os testes pedirem; cada camada testada isolada, e a verificação com fotos reais é manual (`quickstart.md`). |

Nenhuma violação; nada a registrar em Rastreamento de Complexidade.

## Estrutura do Projeto

### Documentação (desta funcionalidade)

```text
specs/020-track-photos/
├── plan.md              # Este arquivo (saída do comando /speckit-plan)
├── research.md          # Saída da Fase 0 (comando /speckit-plan)
├── data-model.md        # Saída da Fase 1 (comando /speckit-plan)
├── quickstart.md        # Saída da Fase 1 (comando /speckit-plan)
├── contracts/           # Saída da Fase 1 (comando /speckit-plan)
│   └── cli.md
└── tasks.md             # Saída da Fase 2 (comando /speckit-tasks — NÃO criado pelo /speckit-plan)
```

### Código-Fonte (raiz do repositório)

Projeto único já existente (hexagonal), sem mudança de layout — arquivos
novos e extensões pontuais dentro da árvore já estabelecida:

```text
internal/domain/
├── photo.go               # NOVO: porta PhotoReader, PhotoMode,
│                                #  PhotoConfig + validação, Photo,
│                                #  PlacedPhoto, PhotoPin, PlacePhotos
│                                #  (posicionar/descartar com avisos),
│                                #  GroupPhotoPins (25 m), PhotoTimeline +
│                                #  PhotoTimeline (overlay/pause, fila),
│                                #  impressão digital do conjunto
├── photo_test.go          # NOVO: posicionamento, descartes,
│                                #  agrupamento, fila, linha do tempo
├── frame_photo.go       # NOVO: desenho do pino (círculo, câmera,
│                                #  ponta, contador, âmbar) e do cartão
│                                #  (cover, borda, sombra, cantos, fade/
│                                #  escala, faixa em gradiente)
├── frame_photo_test.go  # NOVO: pixels do cartão/pino em quadros
│                                #  sintéticos
├── camera_plan.go               # +CameraPlan.ActivityStart (*time.Time),
│                                #  NewCameraPlan +parâmetro, Validate,
│                                #  ID inclui ActivityStart
├── camera_planning.go           # PlanCamera preenche ActivityStart quando
│                                #  a referência é relógio
├── frame_scene.go               # Scene ganha as fotos resolvidas; novo
│                                #  RenderPhotoFrame (quadro de saída);
│                                #  Render atual intacto sem fotos
├── frame_screen_overlay.go      # perfil de elevação desvanece na
│                                #  proporção do cartão (alpha injetado)
├── frame_set.go                 # SingleFrameRequest/FrameSetRequest
│                                #  +Photos; NewFrameMark estendido: sem
│                                #  fotos, hash idêntico ao de hoje; com
│                                #  fotos, inclui a impressão digital
├── frame_verification.go        # Verify espera a contagem de saída
│                                #  (parâmetro), não só len(plan.Frames)
├── flight.go                    # FlightRequest +Photos
├── video.go                     # VideoRequest +FrameCount, +Photos
├── render_summary.go            # +Warnings []string
└── errors.go                    # +3 sentinelas (data-model.md)

internal/domain/mockdomain/
└── photo_reader.go              # NOVO, gerado (make generate)

internal/domain/builddomain/
└── raw_photo_builder.go, track_photo_builder.go,
    photo_options_builder.go     # NOVOS, se os testes pedirem (Princípio X)
    camera_plan_builder.go       # +WithActivityStart/WithoutActivityStart

internal/application/
├── frame_service.go             # construtor +photoReader; DrawFrame/
│                                #  DrawFrames resolvem as fotos, desenham
│                                #  pela linha do tempo, avisos no resumo
├── frame_service_test.go        # +cenários com fotos (porta mockada)
├── video_service.go             # construtor +photoReader; contagem de
│                                #  FrameCount ou das fotos; avisos
├── video_service_test.go        # +cenários de contagem
└── flight_service.go            # repassa Photos ao FrameService e
                                 #  FrameCount (do resumo do desenho) ao
                                 #  VideoService
    flight_service_test.go       # +cenários de repasse

internal/infra/outbound/
├── photofile/                   # NOVO (tecnologia): PhotoReader
│   ├── reader.go                #  Reader, NewReader: expande pastas,
│   │                            #  dedupe, ordem, hash do conteúdo
│   ├── exif.go                  #  parser EXIF à mão (JPEG APP1, PNG eXIf,
│   │                            #  TIFF nos dois endians, GPS, orientação)
│   ├── reader_test.go           #  JPEG/PNG sintéticos em diretório temp.
│   └── exif_test.go             #  EXIF montado byte a byte
├── jsonfile/camera_plan_file.go # format_version 3 → 4,
│                                #  summary.activity_start
├── jsonfile/camera_plan_reader.go # lê activity_start; v3 recusado como
│                                #  versão não suportada (código 18)
└── config/config.go             # +PhotoDefaults (modo, durações)
    config_test.go               # +padrões de foto

internal/infra/inbound/cli/
├── photos.go                    # NOVO: flags --photos/--photo-mode/
│                                #  --photo-duration compartilhadas,
│                                #  tradução para PhotoConfig, avisos
├── photos_test.go               # NOVO: tradução e recusas de uso
├── fly.go, render_frame.go,
│   render_all.go, video.go     # +flags de foto; --number de saída no
│                                #  render frame; avisos em stderr
├── fly_test.go, render_frame_test.go,
│   render_all_test.go, video_test.go # +cenários com fotos (mockados)
├── exit_code.go                 # +códigos 67–69
└── exit_code_test.go            # +mapeamentos novos

cmd/sobrevoo/
├── main.go                      # conecta photofile.NewReader nos serviços
└── config_mapping.go            # mapeia PhotoDefaults p/ a CLI
    config_mapping_test.go       # +mapeamento novo

README.md                        # +fotos no trajeto, modos, HEIC fora,
                                 #  códigos de saída 67–69 (Polish)
CLAUDE.md                        # +etapa 20 no resumo e nas seções de
                                 #  arquitetura (Polish)
```

**Decisão de Estrutura**: nenhuma pasta nova de alto nível — tudo estende
`internal/domain`, `internal/application`, `internal/infra/{outbound,
inbound/cli}` e `cmd/sobrevoo` já existentes. O pacote novo de adapter
segue a regra de nomes do Princípio IX para tecnologia (`photofile`, como
`pngfile`, `jsonfile` e `zipfile` já seguem); nenhum pacote por algoritmo,
nenhum `ports.go`, nenhum serviço novo.
