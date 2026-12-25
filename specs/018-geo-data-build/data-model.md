# Modelo de Dados: Construção de Dados Geográficos (`geodata build`)

Só o que muda ou se acrescenta em relação ao modelo já existente
(`specs/002-geo-data-registry/data-model.md`,
`specs/004-geo-data-slice/data-model.md`). Racional de cada decisão em
`research.md`. As assinaturas abaixo são o contrato de código desta
etapa: nomes, tipos e parâmetros exatos.

## Portas novas — `internal/domain/geo_data_build.go`

Quatro portas, cada uma com a sua diretiva `//go:generate` imediatamente
acima (mock em `mockdomain`, Princípio IX), declaradas no topo do
arquivo, antes dos tipos:

```go
//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/scene_catalog.go -package mockdomain . SceneCatalog
type SceneCatalog interface {
    FindScenes(ctx context.Context, area BoundingBox, maxCloudPercent float64) ([]Scene, error)
}

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/vector_source.go -package mockdomain . VectorSource
type VectorSource interface {
    Features(ctx context.Context, area BoundingBox) ([]VectorFeature, error)
}

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/raster_processor.go -package mockdomain . RasterProcessor
type RasterProcessor interface {
    Probe(ctx context.Context) (RasterToolInfo, error)
    WarpImagery(ctx context.Context, scenes []Scene, area BoundingBox, destination string) error
    Hillshade(ctx context.Context, elevationPath string, area BoundingBox, destination string) error
    CropElevation(ctx context.Context, area BoundingBox, destination string) error
}

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/base_map_composer.go -package mockdomain . BaseMapComposer
type BaseMapComposer interface {
    Compose(ctx context.Context, request ComposeRequest) error
}
```

- `SceneCatalog` — descoberta de cenas de satélite candidatas para a
  área (adapter `earthsearch`, research item 3). Devolve candidatas, não
  a escolhida: a escolha é `SelectScenes`, regra de domínio.
- `VectorSource` — vetores (ruas, água, lugares) da área (adapter
  `overpass`, research item 4).
- `RasterProcessor` — a ferramenta raster externa (adapter `gdal`,
  research item 1): `Probe` detecta e versiona; `WarpImagery` reprojeta
  1–2 cenas para o PNG do canvas; `Hillshade` sombreia um arquivo de
  elevação para o PNG do canvas; `CropElevation` recorta o DEM para o
  GeoTIFF final. `destination` é sempre o caminho final que o adapter
  publica atomicamente (research item 9) — intermediário ou final, quem
  decide é o serviço pelo caminho que passa.
- `BaseMapComposer` — desenho dos vetores sobre o PNG base e escrita do
  MBTiles final (adapter `basemapcomposer`, research itens 6–7), também
  com publicação atômica no destino.

## Tipos novos — `internal/domain/geo_data_build.go`

```go
type BuildStyle string // "hybrid" | "satellite" | "map"
const (
    BuildStyleHybrid    BuildStyle = "hybrid"
    BuildStyleSatellite BuildStyle = "satellite"
    BuildStyleMap       BuildStyle = "map"
)

type BuildTarget string // "both" | "base-map" | "elevation"
const (
    BuildTargetBoth      BuildTarget = "both"
    BuildTargetBaseMap   BuildTarget = "base-map"
    BuildTargetElevation BuildTarget = "elevation"
)
func (t BuildTarget) IncludesBaseMap() bool
func (t BuildTarget) IncludesElevation() bool

type LabelMode string // "places" | "none"
const (
    LabelModePlaces LabelMode = "places"
    LabelModeNone   LabelMode = "none"
)

type GeoDataBuildRequest struct {
    Name            string
    Style           BuildStyle
    Target          BuildTarget
    Labels          LabelMode
    MarginMeters    float64
    MaxCloudPercent float64
    Force           bool
}

// NewGeoDataBuildRequest validates the whole request (FR-017): name
// usable as a registry name and as a file name, known style/target/labels,
// finite non-negative margin, cloud ceiling within 0–100. Every refusal
// wraps ErrInvalidBuildRequest with the detail of what is wrong.
func NewGeoDataBuildRequest(name string, style BuildStyle, target BuildTarget, labels LabelMode, marginMeters, maxCloudPercent float64, force bool) (GeoDataBuildRequest, error)

func (r GeoDataBuildRequest) BaseMapName() string   // = Name
func (r GeoDataBuildRequest) ElevationName() string // = Name + "-elevation"

type SatelliteScene struct {
    ID                string
    Date              time.Time
    CloudCoverPercent float64
    ImageURL          string
    Footprint         BoundingBox        // caixa envolvente: só pré-filtro
    Outline           []FootprintPolygon // geometria real da faixa da cena
}

type FootprintPolygon struct {
    Outer []Coordinate
    Holes [][]Coordinate
}

// SelectScenes picks, by ascending cloud cover, the one scene whose
// outline covers area, or the complementary pair whose outlines together
// do, or nil when no one or two scenes, nor a mosaic of up to 25, cover it (FR-010). Coverage is
// judged on the outline (a grid of points over the area, point-in-polygon
// on each), never on the bounding box alone; a scene with no outline is
// judged by its box. The pair comes least cloudy first, and where the two
// overlap the less cloudy image is what shows (the raster adapter hands
// them to gdalwarp in reverse, since it paints its inputs in order).
func SelectScenes(scenes []SatelliteScene, area BoundingBox) []SatelliteScene

type FeatureKind string // "road" | "water" | "place"
const (
    FeatureKindRoad  FeatureKind = "road"
    FeatureKindWater FeatureKind = "water"
    FeatureKindPlace FeatureKind = "place"
)

type VectorFeature struct {
    Kind   FeatureKind
    Class  string // highway / waterway / natural / place value
    Name   string // place name; empty for roads and water
    Points []Coordinate
    Closed bool // polygon ring (water areas)
}

type RasterToolInfo struct {
    Name    string // "GDAL"
    Version string // as reported by gdalwarp --version
}

type ComposeRequest struct {
    BaseImagePath string // canvas PNG: warped imagery or hillshade
    Area          BoundingBox
    Style         BuildStyle
    Labels        LabelMode
    Features      []VectorFeature // empty for satellite
    Destination   string          // final .mbtiles path, published atomically
    Name          string          // MBTiles metadata name
    Attribution   string          // MBTiles metadata attribution
}

type BuildStage string
const (
    BuildStageChecking          BuildStage = "checking"
    BuildStageSearchingScene    BuildStage = "searching for a scene"
    BuildStageDownloadingFeatures BuildStage = "downloading map features"
    BuildStageWarpingImagery    BuildStage = "warping satellite imagery"
    BuildStageComposingBaseMap  BuildStage = "composing the base map"
    BuildStageCroppingElevation BuildStage = "cropping the elevation"
    BuildStageRegistering       BuildStage = "registering"
)

type GeoDataBuildProgress struct {
    Stage  BuildStage
    Detail string
}

type GeoDataBuildSummary struct {
    Area         BoundingBox
    Style        BuildStyle
    Scenes       []Scene // empty for map style / elevation only
    BaseMap      GeoDataSource
    HasBaseMap   bool
    Elevation    GeoDataSource
    HasElevation bool
    Warnings     []string
}
```

`Coordinate` é o tipo já existente (`internal/domain/coordinate.go`).
Os limiares de aviso (FR-015) são constantes de domínio ao lado dos
tipos: nuvem acima de 10% e menos de 20 vias geram `Warnings` no resumo —
nunca erro.

## `BoundingBox.Expanded` — `internal/domain/bounding_box.go`

```go
// Expanded returns b grown by marginMeters on every side (FR-005). It
// refuses, with ErrInvalidBuildRequest, a box that crosses the
// antimeridian or that the margin would push past a pole — areas this
// feature does not build (documented limitation).
func (b BoundingBox) Expanded(marginMeters float64) (BoundingBox, error)
```

A expansão em longitude usa o cosseno da latitude mais próxima do
equador dentro da caixa (a maior expansão, para a margem valer na borda
mais larga), no mesmo espírito de `BoundingBox.Extent`.

## `GeoDataSource.Origin` — `internal/domain/geo_data_source.go`

Um campo novo, opcional, e um construtor ao lado do existente:

```go
type GeoDataSource struct {
    // ... campos existentes, sem mudança ...
    // Origin is where a built source came from (018-geo-data-build
    // FR-014): the provenance text "geodata list" shows. Empty for a
    // source the user registered by hand.
    Origin string `json:",omitempty"`
}

// NewGeoDataSourceWithOrigin is NewGeoDataSource carrying the provenance
// of a source "geodata build" produced.
func NewGeoDataSourceWithOrigin(name, path string, inspected InspectedGeoData, origin string) GeoDataSource
```

O registro em JSON serializa a struct direto (chaves PascalCase, como
hoje); a tag `json:",omitempty"` mantém a chave `Origin` e a omite
quando vazia, então registros antigos continuam legíveis e registros de
fontes manuais não ganham campo novo (FR-014, FR-020).

## `GeoDataService.Build` — `internal/application/geo_data_service.go`

Um método novo na interface existente (serviço por recurso, Princípio
IX) e parâmetros novos ao final do construtor:

```go
// Build prepares and registers the base map and/or elevation around a
// track (018-geo-data-build FR-001), reporting each stage through
// progress. It is the only operation that touches the network, and only
// because the user explicitly invoked it (Constitution 1.4.0).
Build(ctx context.Context, reader io.Reader, request domain.GeoDataBuildRequest, progress func(domain.GeoDataBuildProgress)) (domain.GeoDataBuildSummary, error)
```

```go
func NewGeoDataService(
    repository domain.GeoDataRepository,
    inspector domain.GeoDataInspector,
    fileChecker domain.FileChecker,
    trackService TrackService,
    elevationReader domain.ElevationReader,
    sceneCatalog domain.SceneCatalog,
    vectorSource domain.VectorSource,
    rasterProcessor domain.RasterProcessor,
    baseMapComposer domain.BaseMapComposer,
    workspace domain.Workspace,
    dataDirectory string,
) GeoDataService
```

Orquestração de `Build`, nesta ordem (research itens 9–10):

1. `rasterProcessor.Probe(ctx)` — GDAL ausente/velho recusa antes de
   tudo (FR-004).
2. `trackService.Clean(reader)` e área = caixa do trajeto limpo
   expandida pela margem (`BoundingBox.Expanded`, FR-005).
3. Sem `--force`: nome já usado (os dois nomes) →
   `ErrDataSourceNameAlreadyUsed`; cobertura existente disponível
   (`partitionAvailableSources` + `ContainsBox`) de algum tipo pedido →
   `ErrGeoDataAlreadyCovered` (FR-008, FR-009).
4. Diretório temporário via `workspace.NewTemporary()` (removido ao
   final, sempre).
5. Elevação, se pedida: `CropElevation` para
   `dataDirectory/<nome>-elevation.tif`, registrar com procedência
   (FR-011). No estilo `map` sem elevação pedida, `CropElevation` para o
   temporário, só para o sombreado (FR-007).
6. Mapa base, se pedido: cena(s) via `sceneCatalog` + `SelectScenes`
   (estilo ≠ `map`; nenhuma cobre → `ErrNoSceneFound`), vetores via
   `vectorSource` (estilo ≠ `satellite`), PNG do canvas via
   `WarpImagery`/`Hillshade` no temporário, `Compose` para
   `dataDirectory/<nome>.mbtiles`, registrar com procedência.
7. Avisos (nuvem > 10%, vias < 20 quando houve vetor) e resumo.

O registro interno é refatorado: `Register` público e o `Build`
compartilham `register(name, path, origin string, replace bool)
(domain.GeoDataSource, error)` — mesma inspeção de conteúdo; `replace`
só é verdadeiro sob `--force`, e é o que permite substituir a entrada
existente em vez de recusar o nome. Contexto cancelado em qualquer etapa
vira `ErrGeoDataBuildInterrupted`; falha depois de uma metade registrada
devolve o erro nomeando o que ficou registrado (FR-011, SC-005).

## Sentinelas de erro novas — `internal/domain/errors.go`

| Nome | Quando | Código de saída |
|---|---|---|
| `ErrInvalidBuildRequest` | Pedido inválido (FR-017) ou área não construível — antimeridiano, polos (FR-005); a mensagem traz o detalhe. | 59 |
| `ErrRasterToolUnavailable` | GDAL ausente ou abaixo da versão mínima (FR-004); a mensagem traz a dica de instalação. | 60 |
| `ErrGeoDataDownloadFailed` | Serviço de dados abertos falhou — STAC, Overpass ou leitura remota do GDAL (FR-018); a mensagem nomeia o serviço. | 61 |
| `ErrNoSceneFound` | Nenhuma cena (nem duas complementares) cobre a área abaixo do teto de nuvem (FR-010). | 62 |
| `ErrGeoDataAlreadyCovered` | Sem `--force`, já há cobertura registrada e disponível da área para um tipo pedido (FR-009). | 63 |
| `ErrGeoDataBuildInterrupted` | O usuário interrompeu o `build` (FR-019). | 64 |
| `ErrGeoDataBuildFailed` | A construção falhou — processo do GDAL, desenho, escrita (FR-018); a mensagem traz o rabo do `stderr` quando há. | 65 |

`ErrDataSourceNameAlreadyUsed` (já existente, código 8) é reaproveitado
para o nome já usado sem `--force` (FR-008) — mesma condição de negócio
que `geodata register` já usa esse sentinela para.

## Configuração — `internal/infra/outbound/config`

Tipos próprios do pacote `config` (que não importa o domínio; quem mapeia
é o composition root, como já acontece com aparência e sobreposição):

```go
// BuildDefaults are what "geodata build" uses when the user chooses
// nothing: the hybrid style, place labels, a 6 km margin and a 20% cloud
// ceiling (018-geo-data-build).
type BuildDefaults struct {
    Style           string  // "hybrid"
    Labels          string  // "places"
    MarginKm        float64 // 6
    MaxCloudPercent float64 // 20
}
```

`Config` ganha `DataDirectory` (`~/.sobrevoo/data`), `CacheDirectory`
(`~/.sobrevoo/cache`) e `BuildDefaults`, resolvidos em `Load()` a partir
do mesmo `~/.sobrevoo` do registro. Os diretórios são criados pelos
adapters que escrevem neles, no primeiro uso — `Load()` não toca disco,
como hoje.
