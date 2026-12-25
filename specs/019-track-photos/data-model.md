# Modelo de Dados: Fotos no Trajeto

Só o que muda ou se acrescenta em relação ao modelo já existente
(`specs/003-camera-path-planning/data-model.md`,
`specs/005-frame-rendering/data-model.md`,
`specs/006-video-assembly/data-model.md`). Racional de cada decisão em
`research.md`. As assinaturas abaixo são o contrato de código desta etapa:
nomes, tipos e parâmetros exatos.

## Porta nova — `internal/domain/photo.go`

Uma porta, com a diretiva `//go:generate` imediatamente acima (mock em
`mockdomain`, Princípio IX), declarada no topo do arquivo, antes dos tipos,
como `TrackParser` em `track.go`:

```go
//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/photo_reader.go -package mockdomain . PhotoReader
type PhotoReader interface {
    // Read expands paths — each a photo file or a directory of photos —
    // and reads every JPEG/PNG photo they name: image upright, EXIF time
    // and GPS when present, content fingerprint. A path that does not
    // exist, or an explicitly named file in an unsupported format, fails
    // the whole read (ErrPhotoPathInvalid); a photo that cannot be used
    // (no usable EXIF time, undecodable) is not an error — it comes back
    // marked, for PlacePhotos to discard with a warning.
    Read(paths []string) ([]Photo, error)
}
```

- `PhotoReader` — os arquivos de foto do usuário (adapter `photofile`,
  research itens 1–2). Devolve fotos cruas, não posicionadas: posicionar,
  descartar e agrupar são regras de domínio (`PlacePhotos`,
  `GroupPhotoPins`), testáveis sem disco.
- A imagem cruza a porta como `image.Image` (biblioteca padrão), já
  endireitada pela orientação EXIF pelo adapter. O domínio nunca lê
  arquivo nem parseia EXIF; o adapter nunca decide onde a foto entra.

## Tipos novos — `internal/domain/photo.go`

```go
type PhotoMode string // "overlay" | "pause"
const (
    PhotoModeOverlay PhotoMode = "overlay"
    PhotoModePause   PhotoMode = "pause"
)

// ParsePhotoMode reads the --photo-mode flag value; anything else wraps
// ErrInvalidPhotoConfig, listing the accepted modes.
func ParsePhotoMode(text string) (PhotoMode, error)

type PhotoConfig struct {
    // Paths are the --photos values, in the order given: files and/or
    // directories. Empty means no photos were asked for — the zero value
    // is a flight exactly as before this feature.
    Paths []string
    Mode  PhotoMode
    // Duration is how long the card stays (overlay) or the flight freezes
    // (pause). Zero means the mode's default, resolved by the caller from
    // configuration before validation.
    Duration time.Duration
}

func (o PhotoConfig) Requested() bool // len(Paths) > 0

// Validate refuses, wrapping ErrInvalidPhotoConfig, an unknown mode or a
// duration that is not positive and finite (FR-018). It is only called
// when photos were requested; the CLI refuses mode/duration flags without
// --photos as a usage error before this.
func (o PhotoConfig) Validate() error

// Photo is one photo file as the reader found it, before any rule
// decides whether and where it enters the flight.
type Photo struct {
    // Name is the file name the warnings and summaries show; Path is the
    // path as expanded (directory joined with the name), for messages.
    Name string
    Path string

    // TakenAt is the EXIF DateTimeOriginal as an absolute instant —
    // OffsetTimeOriginal when present, the machine's local time zone when
    // not (resolved by the adapter). Nil when the photo carries no usable
    // EXIF time: PlacePhotos discards it with a warning, never guesses.
    TakenAt *time.Time

    // Location is the EXIF GPS coordinate, when the photo carries one.
    Location *Coordinate

    // Image is the decoded photo, upright (EXIF orientation applied).
    // Nil when the file could not be decoded.
    Image image.Image

    // ContentID is the SHA-256, in lowercase hexadecimal, of the file's
    // bytes — what the frame set identity fingerprints (FR-017).
    ContentID string
}

// PlacedPhoto is one usable photo, positioned on the flight.
type PlacedPhoto struct {
    Name      string
    TakenAt   time.Time
    // Elapsed is TakenAt minus the plan's ActivityStart: where in the
    // activity the photo was taken.
    Elapsed   time.Duration
    // At is where its pin stands: the photo's GPS coordinate, or where
    // the activity marker was at Elapsed.
    At        Coordinate
    // FromGPS says At came from the photo, not from the marker.
    FromGPS   bool
    Image     image.Image
    ContentID string
}

// PhotoPin is pins merged by proximity (FR-009): photos whose points
// lie within PhotoPinRadiusMeters of the group's first photo.
type PhotoPin struct {
    At     Coordinate   // mean of the members' points
    Photos []int        // indexes into the resolved []PlacedPhoto, by time
}

// PlacePhotos positions the usable photos on plan and discards the rest
// with warnings (FR-006, FR-007): no usable time, outside the activity
// interval [ActivityStart, ActivityStart+total elapsed], or undecodable.
// The survivors come back sorted by TakenAt (file name breaks ties), each
// with Elapsed and At filled. It fails with ErrPhotosRequireClock when
// plan has no ActivityStart (FR-005) — checked before any photo is judged.
func PlacePhotos(plan CameraPlan, raw []Photo) (photos []PlacedPhoto, warnings []string, err error)

// GroupPhotoPins merges photos whose points lie within
// PhotoPinRadiusMeters of a group's first photo (leader clustering, so
// a row of photos never chains distant points into one pin — FR-009).
func GroupPhotoPins(photos []PlacedPhoto) []PhotoPin
```

`Coordinate` é o tipo já existente (`internal/domain/coordinate.go`); a
distância do agrupamento usa o haversine já existente
(`internal/domain/distance.go`). As constantes de desenho e de regra vivem
ao lado dos tipos, como as da sobreposição vivem em `render_tuning.go`:

```go
const (
    // PhotoPinRadiusMeters is how close two photo points must be to
    // share one pin (FR-009).
    PhotoPinRadiusMeters = 25.0

    // Card geometry and timing, from the validated prototypes (FR-011
    // to FR-013). Durations the user does not choose: the fades.
    PhotoCardWidthRatio      = 0.72  // of the frame width
    PhotoCardMaxHeightRatio  = 0.62  // of the frame height
    PhotoCardMinAspect       = 0.95  // width/height floor: portrait cover
    PhotoOverlayFade         = 250 * time.Millisecond
    PhotoPauseFade           = 300 * time.Millisecond
    PhotoPauseStartScale     = 0.92  // card scale at the fade's ends

    // Pin geometry (FR-008, FR-010): diameter at the reference width,
    // scaled by the frame width; the highlight grows it and turns amber.
    PhotoPinDiameterAt540    = 36.0
    PhotoPinHighlightScale   = 1.35
)
var PhotoPinHighlightColor = RGB{0xF5, 0xA6, 0x23} // amber
```

Os padrões de duração (1,6 s no `overlay`, 2 s no `pause`) **não** são
constantes de domínio: vivem na configuração (`PhotoDefaults`, abaixo),
como os padrões dos outros comandos, e chegam já resolvidos em
`PhotoConfig.Duration`.

## Linha do tempo de saída — `internal/domain/photo.go`

```go
// CardState is the photo card as one output frame shows it.
type CardState struct {
    Photo int     // index into the resolved []PlacedPhoto
    Alpha float64 // 0..1, fades included
    Scale float64 // 1 except during the pause fade+scale
}

// OutputFrame is one frame of the video as it comes out: which plan frame
// it draws, and the card over it, if any.
type OutputFrame struct {
    PlanIndex int
    Card      *CardState // nil: no card on this frame
}

// PhotoTimeline maps every output frame to a plan frame and a card state
// (FR-015). Overlay: one output frame per plan frame, cards centered on
// each photo's instant and queued when they would overlap (FR-014).
// Pause: the plan frames in order, with Duration of duplicated frames of
// the photo's instant inserted per photo (FR-012).
type PhotoTimeline struct {
    Frames []OutputFrame
}

// PhotoTimeline builds the timeline of plan with photos under options.
// options.Duration must already be resolved and validated; photos must
// already be resolved against plan. With no photos it is the identity:
// one output frame per plan frame, no cards.
func PhotoTimeline(plan CameraPlan, photos []PlacedPhoto, options PhotoConfig) PhotoTimeline

func (t PhotoTimeline) Len() int // output frame count
```

Regras que a construção obedece (research item 4):

- O instante de uma foto no voo é o quadro fracionário do plano cujo
  `ActivityElapsed` é o `Elapsed` dela, interpolado só sobre a fase de
  acompanhamento (`PhaseFollowing`) — abertura e fechamento têm
  `ActivityElapsed` parado nos extremos e não são instante de foto
  nenhum. Foto no primeiro/último instante cai no primeiro/último quadro
  de acompanhamento.
- `overlay`: a janela do cartão é `[centro − D/2, centro + D/2]` em tempo
  de vídeo, deslocada para caber em `[0, duração]` quando couber; em fila,
  o início é o fim da janela anterior, com a duração inteira, mesmo que o
  fim passe do vídeo (o cartão é cortado pelo último quadro). O alpha de
  um quadro é o da curva de fade no centro dele, com fade efetivo
  `min(PhotoOverlayFade, D/2)`.
- `pause`: a inserção acontece logo depois do quadro do plano mais
  próximo do instante da foto; são `round(D × fps)` quadros inseridos
  repetindo esse quadro, com alpha/escala da curva fade+escala (fade
  efetivo `min(PhotoPauseFade, D/2)`, escala de `PhotoPauseStartScale` a
  1 na entrada e de volta na saída). Fotos no mesmo instante inserem em
  sequência, em ordem de hora. Nenhum quadro do plano é removido nem
  reordenado.
- A impressão digital do conjunto (FR-017) é função do domínio sobre as
  fotos resolvidas e as opções:

```go
// Fingerprint is the canonical text of the resolved photos and options
// that takes part in the frame set identity: mode, duration, and per
// photo its content, resolved instant and point. Empty when there are no
// photos, so a set without photos keeps today's identity bit for bit.
func PhotoSet.Fingerprint(photos []PlacedPhoto, options PhotoConfig) string
```

## `CameraPlan.ActivityStart` — `internal/domain/camera_plan.go`

```go
type CameraPlan struct {
    // ... campos existentes, sem mudança ...

    // ActivityStart is the absolute instant of the activity's first
    // point — the same point every frame's ActivityElapsed is measured
    // from — so a photo's EXIF time can be placed on the flight
    // (019-track-photos FR-004). Nil when TimeReference is
    // TimeReferenceDistance: no clock, no start, no photos.
    ActivityStart *time.Time
}
```

- `NewCameraPlan` ganha `activityStart *time.Time` como último parâmetro;
  todos os chamadores (planejamento, leitor de plano, builder de teste)
  passam o valor explicitamente.
- `PlanCamera` preenche `ActivityStart` com a hora do primeiro ponto da
  rota tratada — a origem da qual `Route.TimeAt` mede `ActivityElapsed` —
  quando a referência é relógio, e `nil` quando é distância.
- `Validate` recusa, com `ErrPlanFileInvalid` nomeando o campo, relógio
  sem `ActivityStart` e distância com `ActivityStart`: os dois nunca
  coexistem.
- `ID()` inclui `ActivityStart` (instante em nanossegundos Unix, com um
  marcador de ausência): dois planos que diferem só nele são planos
  diferentes, e um `fly --keep` nunca mistura plano, recorte ou quadros de
  um com o outro — o mesmo tratamento que a velocidade ganhou na 014.

Arquivo de plano (`internal/infra/outbound/jsonfile`): `format_version`
3 → 4, e o resumo ganha o campo, sempre presente:

```json
"summary": {
  "...": "...",
  "time_reference": "clock",
  "activity_start": "2026-12-25T13:00:34Z"
}
```

`activity_start` é RFC 3339 com nanossegundos quando houver
(`time.RFC3339Nano`), ou `null` quando a referência é distância. Um plano
`format_version` 3 é recusado pelo caminho que já existe —
`ErrPlanFormatVersionUnsupported`, código 18, "generate the plan again" —
sem código novo. O leitor exige o campo presente na versão 4 (ausente é
`ErrPlanFileInvalid`, como os demais campos obrigatórios do resumo).

## Desenho — `internal/domain/frame_scene.go`, `frame_photo.go`

A `Scene` passa a carregar, opcionalmente, as fotos resolvidas, os grupos
e a linha do tempo; sem fotos, é exatamente a de hoje:

```go
// NewScene is unchanged. WithPhotos returns the scene drawing the
// resolved photos of timeline over the same terrain: pins on every frame,
// the card of each output frame. A scene without photos renders today's
// pixels bit for bit (FR-017).
func (s *Scene) WithPhotos(photos []PlacedPhoto, groups []PhotoPin, timeline PhotoTimeline) *Scene

// RenderPhotoFrame draws output frame index of timeline: the plan frame
// it maps to, the pins, and its card. Render (plan frame, no card) is
// unchanged and is what a flight without photos uses.
func (s *Scene) RenderPhotoFrame(ctx context.Context, plan CameraPlan, index int, resolution Resolution) (FrameImage, FrameStats, error)
```

Ordem de desenho dentro do quadro: terreno (depth buffer como hoje) →
traçado → pinos (projeção e oclusão pelo mesmo `overlay.visible` do
traçado/marcador; fora do quadro ou atrás da câmera não desenha) →
marcador → sobreposição de tela (perfil de elevação com alpha reduzido na
proporção do cartão) → faixa escura em gradiente → cartão. O pino de um
grupo mostra o contador com a fonte vetorial já embutida; o destaque âmbar
vale para o grupo de qualquer foto cujo cartão esteja na tela naquele
quadro de saída. Amostragem da foto no cartão: bilinear, aritmética fixa,
em série — o mesmo quadro sai byte a byte igual em qualquer máquina,
qualquer que seja o número de goroutines do terreno.

## Pedidos e resumos estendidos

```go
// frame_set.go
type SingleFrameRequest struct {
    // Number is the output frame number when photos are requested, the
    // plan frame number otherwise — the same thing without photos.
    Number int
    // ... campos existentes ...
    Photos PhotoConfig
}

type FrameSetRequest struct {
    // ... campos existentes ...
    Photos PhotoConfig
}

// flight.go
type FlightRequest struct {
    // ... campos existentes ...
    Photos PhotoConfig
}

// video.go
type VideoRequest struct {
    Directory string
    Output    string
    Quality   VideoQuality
    Overwrite bool

    // FrameCount is how many frames the sequence must hold: the output
    // count of a pause-mode flight. Zero means the plan's frames.
    FrameCount int

    // Photos, when requested, recomputes FrameCount from the photos
    // themselves (the standalone "video" command) and carries the
    // discard warnings. FrameCount and Photos may both be set only when
    // they agree; disagreeing is ErrInvalidPhotoConfig.
    Photos PhotoConfig
}
```

- `NewFrameMark` ganha a impressão digital das fotos como parâmetro
  adicional: vazia (sem fotos), o hash é **exatamente** o de hoje — nenhum
  campo a mais entra na conta —, então conjuntos antigos continuam
  reconhecidos e reaproveitáveis; com fotos, a impressão entra no hash e
  separa o conjunto de qualquer outro (FR-017). `RenderVersion` não sobe:
  os pixels sem fotos não mudam, e com fotos quem separa os conjuntos é a
  impressão digital.
- `FrameDirectory.Plan(id, frameCount, overwrite)` já recebe a contagem:
  passa a receber a contagem de saída da linha do tempo. Quadros de um
  conjunto anterior além da contagem nova seguem a regra de hoje
  (removidos só com `--overwrite`, só os que a ferramenta desenhou).
- `FrameDirectory.Verify(plan)` passa a esperar a contagem de saída:
  `Verify(plan, frameCount)` com `frameCount` zero significando os quadros
  do plano, a mesma convenção de `VideoRequest.FrameCount`.
- `RenderSummary` e `VideoSummary` ganham `Warnings []string` (avisos de
  descarte de foto, um por foto, em inglês, como os do `geodata build`).
  `FlightSummary` não ganha campo: os avisos do `fly` são os do
  `RenderSummary` que ele já carrega, mostrados uma vez só.

## Serviços — `internal/application`

Nenhum serviço novo; dois construtores ganham a porta ao final, e as
assinaturas dos métodos não mudam (as opções viajam nos pedidos):

```go
func NewFrameService(
    decoder domain.TileDecoder,
    repository domain.FrameRepository,
    exporter domain.FrameExporter,
    renderTuning domain.RenderTuning,
    sliceTuning domain.SliceTuning,
    photoReader domain.PhotoReader,
) FrameService

func NewVideoService(
    repository domain.FrameRepository,
    encoder domain.VideoEncoder,
    exporter domain.VideoExporter,
    photoReader domain.PhotoReader,
) VideoService
```

Orquestração de `DrawFrame`/`DrawFrames` com fotos pedidas, nesta ordem —
tudo que pode recusar, recusa antes de desenhar qualquer quadro:

1. `request.Photos.Validate()` e plano sem `ActivityStart` →
   `ErrPhotosRequireClock` (FR-005), antes de ler foto nenhuma.
2. `photoReader.Read(paths)` → `domain.PlacePhotos` → avisos no resumo;
   `domain.GroupPhotoPins`; `domain.PhotoTimeline`.
3. Identidade do conjunto com a impressão digital; trabalho do diretório
   sobre a contagem de saída; desenho por `RenderPhotoFrame`.
   `DrawFrame` valida `Number` contra a contagem de saída
   (`ErrFrameOutOfRange` nomeando o intervalo de saída).

Sem fotos pedidas, nenhum dos passos novos roda: nem a porta é chamada.

Orquestração de `VideoService.Assemble`: contagem esperada =
`request.FrameCount`, ou a da linha do tempo recalculada das fotos
(ler → resolver → `PhotoTimeline`, com os mesmos avisos e a mesma
recusa sem relógio), ou os quadros do plano; `Verify(plan, count)` e o
`EncodeJob` usam essa contagem, e o resumo a mostra. `FlightService.Fly`
repassa `request.Photos` ao `FrameSetRequest` e
`FrameCount: renderSummary.Requested` ao `VideoRequest` — a contagem que o
desenho já calculou, sem reler foto nenhuma e sem duplicar aviso.

## Sentinelas de erro novas — `internal/domain/errors.go`

| Nome | Quando | Código de saída |
|---|---|---|
| `ErrInvalidPhotoConfig` | Modo desconhecido, duração não positiva/não finita, ou `FrameCount` discordando das fotos no pedido de vídeo (FR-018); a mensagem traz o detalhe e lista os modos aceitos. | 66 |
| `ErrPhotosRequireClock` | `--photos` sobre plano sem `ActivityStart` — trajeto sem relógio utilizável (FR-005). | 67 |
| `ErrPhotoPathInvalid` | Caminho `--photos` inexistente, ou arquivo apontado explicitamente em formato não suportado — HEIC inclusive (FR-002, FR-006); a mensagem nomeia o caminho e, no formato, sugere converter para JPEG. | 68 |

Foto inutilizável (sem hora, fora do intervalo, corrompida) não tem
sentinela: é aviso no resumo e descarte, com sucesso (FR-006). Plano
antigo reusa `ErrPlanFormatVersionUnsupported` (código 18); quadro de
saída fora do intervalo reusa `ErrFrameOutOfRange` (código 33); sequência
com contagem errada reusa os sentinelas de verificação de hoje.

## Configuração — `internal/infra/outbound/config`

Tipos próprios do pacote `config` (que não importa o domínio; quem mapeia
é o composition root, como já acontece com aparência e sobreposição):

```go
// PhotoDefaults are what track photos use when the user chooses nothing:
// the overlay mode, a 1.6 s card on it and a 2 s pause (019-track-photos).
type PhotoDefaults struct {
    Mode                   string  // "overlay"
    OverlayDurationSeconds float64 // 1.6
    PauseDurationSeconds   float64 // 2.0
}
```

`Config` ganha `PhotoDefaults`, resolvido em `Load()` com os valores dos
protótipos. `--photo-duration` sobrescreve a duração do modo escolhido por
execução; sem a flag, vale a do modo na configuração.
