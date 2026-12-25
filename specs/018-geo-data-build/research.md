# Pesquisa: Construção de Dados Geográficos (`geodata build`)

**Feature**: `018-geo-data-build` | **Data**: 2026-12-24

As decisões fechadas desta etapa (fontes abertas, GDAL externo, estilos,
ordem elevação-antes-do-mapa, falha parcial registrada, emenda
constitucional) foram tomadas com o usuário em 2026-12-24 e estão nas
Clarifications da `spec.md`; o que segue é o desenho técnico que as
implementa sem duplicar nem contornar nenhuma regra existente
(Princípio IX). Um protótipo em Python, fora do repositório, já provou o
pipeline inteiro sobre um trajeto real (Sentinel-2 + OpenStreetMap +
Copernicus DEM → MBTiles híbrido e GeoTIFF de elevação aceitos pelo
registro): os estilos de desenho e os parâmetros abaixo vêm dele.

## 1. GDAL como ferramenta externa, no padrão do `ffmpeg`

**Decisão**: o processamento raster (reprojetar/recortar a imagem de
satélite e o DEM, gerar o relevo sombreado) é feito pelo GDAL instalado
pelo usuário, atrás da porta `RasterProcessor` (`internal/domain/
geo_data_build.go`), implementada pelo adapter de tecnologia `gdal`
(`internal/infra/outbound/gdal`) — exatamente o padrão do `ffmpeg` atrás
de `VideoEncoder` (etapa 6). Os binários exigidos são **`gdalwarp`** e
**`gdaldem`** (são os únicos invocados: `gdalwarp` reprojeta/recorta
imagem e elevação; `gdaldem hillshade` sombreia o relevo do estilo
`map`). `Probe` localiza os dois com `exec.LookPath`, roda
`gdalwarp --version`, parseia a versão e exige **≥ 3.0**; ausente ou
velho demais devolve `ErrRasterToolUnavailable` com dica de instalação
por sistema (`brew install gdal` no macOS, `apt install gdal-bin` no
Debian/Ubuntu, OSGeo4W/`winget` no Windows). O `Probe` é a **primeira**
coisa que `GeoDataService.Build` faz — antes de ler o trajeto e antes de
qualquer download (FR-004, SC-002): recusar por falta de GDAL nunca custa
rede. Quem não usa `build` não precisa de GDAL; nenhum outro comando o
procura.

**Justificativa**: reprojeção com reamostragem, leitura de COG remoto por
range requests (`/vsicurl/`, item 3) e hillshade são exatamente o que o
GDAL faz bem e o que seria mais custoso e arriscado reimplementar. O
precedente do `ffmpeg` já resolveu, neste projeto, como depender de uma
ferramenta externa sem embuti-la: porta no domínio, `Probe` com erro
acionável, testes do adapter com binário falso (item 9) e o binário real
só na validação manual (`quickstart.md`).

**Alternativas consideradas**: embutir/baixar o GDAL pela ferramenta —
rejeitado: binário grande, por plataforma, e a ferramenta nunca baixa
executável (mesma regra do `ffmpeg`). Exigir também `gdal_translate` —
rejeitado: nenhum passo do pipeline o invoca; exigir binário não usado
só cria recusa falsa em instalações parciais.

## 2. Fontes abertas, licenças e atribuição

**Decisão**: três fontes, todas abertas, sem chave de API:

| Dado | Fonte | Licença / termos | Atribuição carregada |
|---|---|---|---|
| Imagem de satélite | Sentinel-2 L2A, produto TCI (true-colour), via STAC Earth Search | Copernicus: uso livre com atribuição | `Contains modified Copernicus Sentinel data <ano>` |
| Vetores (ruas, água, lugares) | OpenStreetMap, via Overpass API | ODbL; a Overpass é um serviço público de consulta, com política de uso justo | `© OpenStreetMap contributors` |
| Relevo | Copernicus DEM GLO-30 | Copernicus: uso livre com atribuição | `Copernicus DEM GLO-30 © ESA/Copernicus/DLR/Airbus` |

A atribuição do mapa base vai no metadata `attribution` do MBTiles,
composta pelo estilo: `hybrid` leva Sentinel + OpenStreetMap;
`satellite`, só Sentinel; `map`, OpenStreetMap + DEM (o sombreado vem do
relevo). A da elevação vai na procedência (`Origin`) da entrada
registrada, junto com a fonte. A procedência completa de cada entrada
(FR-014) é texto montado pelo serviço, por exemplo
`built by geodata build: Sentinel-2 S2A_... 2026-11-30 + OpenStreetMap (hybrid)`
para o mapa e `built by geodata build: Copernicus DEM GLO-30` para a
elevação — o ano da atribuição Sentinel é o ano da cena usada.

**Justificativa**: são as fontes que o protótipo já validou e as únicas
que cumprem FR-002/FR-003 ao mesmo tempo: abertas, sem credencial,
baixáveis na forma bruta e compostas localmente. A atribuição não é
opcional — é condição de licença das três —, então ela nasce com o
arquivo, não depende de o usuário lembrar.

## 3. Cena Sentinel-2 via STAC, lida pelo GDAL via `/vsicurl/`

**Decisão**: o adapter `earthsearch` (`internal/infra/outbound/
earthsearch`) implementa `SceneCatalog.FindScenes` com um `POST` ao
catálogo STAC público Earth Search (`earth-search.aws.element84.com`,
`/v1/search`): coleção `sentinel-2-l2a`, `bbox` da área, `datetime` dos
últimos 12 meses, filtro `eo:cloud_cover < maxCloudPercent`, ordenado por
nuvem crescente, `limit` 50. De cada item saem `id`,
`properties.datetime`, `eo:cloud_cover`, o `href` do asset `visual` (o
TCI, COG em EPSG:326xx) e o `bbox` como footprint. Erro de HTTP/rede vira
`ErrGeoDataDownloadFailed` nomeando o serviço. A escolha é regra pura de
domínio, `SelectScenes(scenes, area)`: ordena por nuvem; devolve a
primeira cujo footprint contém a área (`BoundingBox.ContainsBox`); não
havendo, o par de menor nuvem cuja união cobre a área (duas cenas
complementares, mosaico no `gdalwarp`); não havendo, `nil` — e o serviço
recusa com `ErrNoSceneFound` sugerindo `--max-cloud` maior (FR-010).

A imagem em si **não** é baixada pelo Go: o adapter `gdal` passa
`/vsicurl/<url>` como entrada do `gdalwarp`, e o GDAL lê só os blocos do
COG que a área precisa, por range requests, com cache em disco
(`CPL_VSIL_CURL_CACHE_SIZE`, diretório de cache da ferramenta). O mesmo
vale para os tiles do DEM (item 5).

**Justificativa**: o TCI é o produto pronto para exibição (8 bits, cor
verdadeira) — nenhum processamento de bandas é necessário. Ler o COG
remoto pelo GDAL evita baixar a cena inteira (centenas de MB) para usar
um recorte de poucos quilômetros, e evita escrever um leitor de COG no
Go (item 11). O STAC é a forma padrão e sem credencial de descobrir a
cena; a seleção por nuvem/cobertura é regra de negócio, então vive no
domínio e é testável sem rede.

## 4. Vetores do OpenStreetMap via Overpass, desenhados pela ferramenta

**Decisão**: o adapter `overpass` (`internal/infra/outbound/overpass`)
implementa `VectorSource.Features` com uma consulta Overpass
(`overpass-api.de`) sobre a área:

```text
[out:json][timeout:120];
(way[highway](<bbox>); way[waterway](<bbox>); way[natural=water](<bbox>);
 node[place](<bbox>););
out geom;
```

com `User-Agent: sobrevoo/geodata-build` (a política de uso da Overpass
pede identificação). Os elementos viram `VectorFeature` de domínio:
`road` (classe = valor de `highway`), `water` (classe = `waterway` ou
`natural`) e `place` (classe = valor de `place`, com `Name`). Em `429`/
`504` há **uma** nova tentativa após espera curta; persistindo, ou em
qualquer outro erro de HTTP/rede, `ErrGeoDataDownloadFailed` nomeando o
serviço. A resposta JSON é guardada em cache (item 8) antes do parse, e
o parse é o mesmo caminho com ou sem cache.

**Justificativa**: a Overpass devolve o vetor bruto da área — é o oposto
de baixar tile pronto (item 12): quem desenha é a ferramenta
(`basemapcomposer`, item 7), no estilo dela, sobre a imagem ou o
sombreado dela. Uma consulta só, com os quatro conjuntos, é o uso justo
que o serviço espera de uma ferramenta pessoal; o cache (item 8) evita
repetir a consulta a cada tentativa.

## 5. Elevação Copernicus DEM GLO-30, recortada para o formato do registro

**Decisão**: `RasterProcessor.CropElevation` monta, para cada célula de
1° que intersecta a área, a URL pública do tile correspondente no bucket
`copernicus-dem-30m.s3.eu-central-1.amazonaws.com`
(`Copernicus_DSM_COG_10_<lat>_<lon>_DEM`, ex.:
`Copernicus_DSM_COG_10_S14_00_W040_00_DEM`) e roda um único `gdalwarp`
com todas as entradas `/vsicurl/`: `-t_srs EPSG:4326`, `-te` na área
exata, `-r bilinear`, `-dstnodata -9999`, `-co COMPRESS=DEFLATE`,
`-of GTiff`, `float32`. O resultado é exatamente o que o inspetor do
registro já exige de um GeoTIFF de elevação: modelo geográfico
(`GTModelType=2`), `ModelPixelScale` + `ModelTiepoint` com `I=J=K=0` —
o `gdalwarp` escreve assim por construção, e o registro pelo fluxo
interno (FR-011) confere na prática: se o arquivo não passasse na
inspeção, ele não seria registrado. Onde não há dado (oceano), fica o
nodata `-9999`, que o leitor de elevação já trata como "sem valor".

**Justificativa**: o GLO-30 é o relevo aberto global de melhor resolução
sem credencial, e o nome do tile por célula de 1° é determinístico — não
é preciso catálogo para achá-lo, só a área. Recortar já em EPSG:4326, na
área exata, faz o arquivo final ser pequeno e a caixa detectada pelo
inspetor ser a área pedida.

## 6. Canvas do mapa base e tiles do MBTiles

**Decisão**: o mapa base é composto num canvas único em Web Mercator
(EPSG:3857) cuja extensão é a área: o `gdalwarp` (imagem) ou o
`gdaldem` + `gdalwarp` (sombreado) produzem um PNG temporário nessa
extensão, a **1,5 m/px**, com **teto de 10000 px por lado** — área maior
que isso reduz a resolução para caber, nunca estoura memória nem corta a
área (Casos Extremos). Sobre esse PNG o `basemapcomposer` desenha os
vetores (item 7) e corta tiles PNG de 256 px nos **zooms 11–17** — os
níveis que o recorte da etapa 4 já lê —, gravando-os num MBTiles (schema
do fixture que o leitor já usa, linhas TMS) com metadata completa:
`name`, `format=png`, `bounds`, `minzoom=11`, `maxzoom=17`,
`attribution` (item 2) e `center`. Os `bounds` declarados são a
**extensão exata dos tiles do zoom máximo** (17), não a área pedida: é a
extensão que o arquivo de fato contém, e é ela que o inspetor lê como
caixa da fonte — ligeiramente maior que a área, o que só ajuda a
cobertura. Zooms abaixo do máximo saem por redução (média simples) do
canvas, sem redesenhar vetor por zoom.

**Justificativa**: um canvas só, na resolução do zoom máximo, é o que o
protótipo validou e o desenho mais simples que produz tiles coerentes
entre zooms (a rua não muda de lugar ao aproximar). 1,5 m/px acompanha a
resolução nativa do Sentinel-2 (10 m) com folga para o desenho vetorial
ficar nítido no zoom 17; o teto de 10000 px limita o canvas a ~400 MB em
RGBA no pior caso, e áreas típicas de passeio ficam muito abaixo disso.

## 7. Desenho dos vetores: `basemapcomposer`

**Decisão**: o adapter `basemapcomposer` (`internal/infra/outbound/
basemapcomposer`) implementa `BaseMapComposer.Compose`: decodifica o PNG
base (imagem reprojetada ou sombreado), projeta cada `VectorFeature` de
lon/lat para pixel do canvas (Web Mercator, mesma extensão do item 6) e
desenha, nesta ordem: água, estradas, rótulos. Os estilos vêm do
protótipo: no `hybrid`, estrada é uma casca escura translúcida com
preenchimento por classe (largura e cor por `highway`: motorway/trunk
mais largas e claras, residential/track mais finas), para a rua ler sobre
a foto sem escondê-la; no `map`, o sombreado ganha um tom claro e as
estradas são opacas, em estilo de mapa de ruas; água é azul translúcido
nos dois. Rótulos de lugares (`--labels places`) usam a fonte embutida
`gofont/goregular` via `golang.org/x/image/font/opentype` — a mesma fonte
que a etapa 11 já embutiu, nenhuma dependência nova — com halo, tamanho
por classe do lugar (cidade maior que povoado). Depois do desenho, o
mesmo adapter corta os tiles e escreve o MBTiles (item 6), publicando
atomicamente (item 9).

**Justificativa**: desenhar é apresentação, não regra de negócio — vive
no adapter, atrás de uma porta, com o pedido inteiro descrito por um DTO
de domínio (`ComposeRequest`). Reusar a fonte já embutida evita
depender de fonte do sistema (o mapa sairia diferente em cada máquina) e
não acrescenta dependência. Os estilos do protótipo já foram julgados
sobre imagem real; esta etapa os porta, não os reinventa.

## 8. Cache local

**Decisão**: `~/.sobrevoo/cache` guarda (a) a resposta JSON da Overpass,
nomeada pelo `sha256` da caixa da área arredondada a 4 casas decimais —
mesma área, mesmo arquivo, sem nova consulta (FR-016, SC-008); e (b) o
cache de leitura remota do GDAL, apontado para o mesmo diretório via
variáveis de ambiente dos processos filhos (`GDAL_DISABLE_READDIR_ON_OPEN
=EMPTY_DIR`, `CPL_VSIL_CURL_ALLOWED_EXTENSIONS=.tif`,
`CPL_VSIL_CURL_CACHE_SIZE`, `GDAL_CACHEMAX`), de modo que repetir um
`gdalwarp` sobre a mesma cena/DEM reaproveita os blocos já baixados. O
cache nunca é fonte de verdade: arquivo de cache ilegível ou ausente é
só um miss — baixa de novo. Nada no cache é registrado nem aparece em
`geodata list`.

**Justificativa**: reconstruir depois de um erro, trocar o estilo ou
aumentar a margem um pouco são os usos reais de repetição, e todos
repetem os mesmos downloads. Cache por hash da área é o desenho mais
simples que acerta esses casos sem inventar invalidação: área diferente
é arquivo diferente, e dado do OpenStreetMap velho no cache é aceitável
para uma ferramenta pessoal (apagar o cache força baixar de novo).

## 9. Publicação atômica, falha parcial e interrupção

**Decisão**: quem escreve arquivo final publica atomicamente: o adapter
`gdal` (`CropElevation`) e o `basemapcomposer` (`Compose`) escrevem num
temporário **no mesmo diretório do destino** e fazem `rename` por cima —
com `--force`, o arquivo antigo só some quando o novo está inteiro
(FR-009); sem `--force`, o destino nem existe ainda. Intermediários (PNG
do warp/sombreado, DEM temporário do estilo `map` sem elevação) vivem
num diretório temporário da porta `Workspace` já existente, removido ao
final, aconteça o que acontecer. Os adapters criam o diretório de
destino/cache se ainda não existir (`~/.sobrevoo/data`, `~/.sobrevoo/
cache` nascem no primeiro `build`).

A ordem é **elevação primeiro, mapa depois** (FR-011): a elevação é
rápida, e o estilo `map` precisa do DEM para sombrear — quando a
elevação foi pedida, o sombreado usa o arquivo final já publicado; com
`--only base-map` no estilo `map`, o DEM é recortado para o workspace,
usado e descartado (FR-007). Cada arquivo é registrado (fluxo interno do
`Register`, com procedência e, sob `--force`, substituição) assim que
publicado. Falha depois disso devolve o erro da etapa que falhou, com a
mensagem dizendo o que ficou registrado (SC-005); o resumo parcial viaja
no erro, não num sucesso fingido. Contexto cancelado (Ctrl+C) em
qualquer ponto — processo filho, HTTP, desenho — vira
`ErrGeoDataBuildInterrupted`, e processo filho é encerrado junto
(`exec.CommandContext`), como o `ffmpeg` já é (FR-019).

Erro de processo do GDAL (saída não-zero) vira `ErrGeoDataBuildFailed`
com o rabo do `stderr` na mensagem — o bastante para diagnosticar sem
inundar o terminal.

**Justificativa**: registrar ao concluir cada metade transforma a falha
parcial de perda total em progresso aproveitável — a elevação registrada
já serve para o próximo `build --only base-map`. Publicação atômica nos
adapters (e não na application) é o que a fronteira hexagonal pede: a
application não importa infra nem conhece `rename`; ela só diz o destino
final, e o adapter garante que o destino nunca aparece pela metade.

## 10. Recusas cedo: nome, cobertura, pedido inválido

**Decisão**: a ordem das recusas é fixa e toda ela precede qualquer
download (SC-002): (1) pedido inválido, na construção do
`GeoDataBuildRequest` pela CLI (`NewGeoDataBuildRequest` valida nome,
estilo, alvo, rótulos, margem e teto de nuvem — FR-017); (2) GDAL
ausente/velho (`Probe`, item 1); (3) trajeto ilegível ou área inválida
(antimeridiano, polos — `BoundingBox.Expanded`); (4) sem `--force`, nome
já usado — qualquer um dos dois nomes que seriam registrados
(`ErrDataSourceNameAlreadyUsed`, o sentinela que o registro já tem); (5)
sem `--force`, cobertura existente: alguma fonte registrada **e
disponível em disco** (`FileChecker`, como a seleção automática já
exige) cuja caixa contém a área inteira (`ContainsBox`), para algum dos
tipos pedidos → `ErrGeoDataAlreadyCovered` nomeando fonte e tipo
(FR-009). Só então começa download. Com `--force`, (4) e (5) são
puladas e as entradas/arquivos são substituídos (item 9).

O nome é validado também como nome de arquivo (ele vira
`<nome>.mbtiles`/`<nome>-elevation.tif` em `~/.sobrevoo/data`): vazio,
com separador de caminho, `..` ou começando com `.` é pedido inválido —
nunca um caminho para fora do diretório de dados.

**Justificativa**: cada recusa é mais barata que a seguinte e nenhuma
delas precisa de rede; a ordem garante que o usuário corrija uma coisa de
cada vez, na ordem em que ele pode agir (o pedido, a instalação, o
trajeto, o registro). Cobertura por `ContainsBox` sobre a área inteira —
e não cobertura ponto a ponto como a seleção automática — é a pergunta
certa aqui: "já tenho algo que cobre tudo o que eu construiria?".

## 11. Alternativa considerada: tudo em Go puro, sem GDAL

**Decisão registrada**: não foi a rota. Tecnicamente seria viável: o TCI
do Sentinel-2 é um GeoTIFF com compressão DEFLATE e predictor, que o
leitor de GeoTIFF em Go puro do projeto (etapa 4) quase lê — faltariam
leitura remota por range requests, reprojeção UTM→Web Mercator com
reamostragem bilinear, mosaico de duas cenas, hillshade e a escrita do
GeoTIFF de elevação. Tudo isso é implementável, mas é um segundo
processador raster para manter, com os cantos que o GDAL já resolveu
(nodata, bordas de tile, datums). O usuário preferiu explicitamente o
GDAL externo, no padrão já estabelecido do `ffmpeg`: dependência
documentada, detectada em execução, erro acionável — e quem não usa
`build` nem percebe que ela existe.

**Justificativa do registro**: para a decisão não ser reaberta como
"por que não fizeram em Go?" a cada leitura futura — foi considerada,
era viável, e a escolha foi do usuário, pelo custo de manutenção.

## 12. Tiles prontos de provedores: proibidos

**Decisão**: nenhum tile pronto é baixado — nem do Google, nem da Esri,
nem do servidor de tiles do OpenStreetMap (`tile.openstreetmap.org`), nem
de qualquer outro. Os termos desses serviços proíbem ou restringem
justamente o uso em massa/offline que um mapa base registrado faria, e o
servidor de tiles do OSM é um serviço de cortesia para navegação, não
uma fonte de dados para baixar área. O mapa base do Sobrevoo é sempre
composto localmente a partir do dado bruto aberto (itens 3, 4 e 7).

**Justificativa**: além dos termos, tile pronto traria o estilo, os
rótulos e as decisões de outro produto para dentro do vídeo do usuário —
o contrário do que as etapas 8, 9 e 15 fizeram com a aparência dos
quadros. Compor localmente é o que mantém o mapa do usuário sendo do
usuário.

## 13. Emenda constitucional 1.4.0 (Princípios IV e V)

**Decisão**: os Princípios IV (Neutralidade Geográfica) e V
(Funcionamento Offline) ganham, nesta etapa, a exceção do comando de
preparação explicitamente invocado: o processamento continua offline e
sem dado embutido; a única exceção é um comando de preparação que o
usuário invoca explicitamente (o `geodata build`), que baixa dados
abertos para arquivos locais registrados; nenhum outro comando acessa a
rede, e nenhum dado de região nenhuma vem embutido. É expansão material
de seção existente sem remover nem contradizer princípio nenhum: **MINOR**,
1.3.2 → 1.4.0, com Sync Impact Report atualizado e data de 2026-12-24. O
texto completo está em `.specify/memory/constitution.md`; o `plan.md`
verifica os dez princípios já com a emenda.

**Justificativa**: sem a emenda, esta etapa violaria a letra dos dois
princípios; com ela, a exceção fica estreita, nomeada e auditável — um
comando, explícito, dados abertos, arquivos locais — em vez de virar um
precedente difuso de "às vezes acessa a rede".

## 14. Onde cada regra vive (Princípio IX)

**Decisão**: regra de negócio no domínio, orquestração no serviço,
I/O nos adapters:

- **Domínio** (`geo_data_build.go`): as quatro portas novas
  (`SceneCatalog`, `VectorSource`, `RasterProcessor`, `BaseMapComposer`),
  os tipos do pedido/cena/vetor/resumo, a validação do pedido
  (`NewGeoDataBuildRequest`), a seleção de cena (`SelectScenes`), a
  expansão da área (`BoundingBox.Expanded`), os nomes derivados
  (`BaseMapName`/`ElevationName`) e os limiares de aviso como constantes.
- **Application** (`GeoDataService.Build`): só a ordem — `Probe`, limpar
  o trajeto, área, recusas de nome/cobertura, elevação, registrar, mapa,
  registrar, avisos, resumo — chamando portas e funções de domínio. O
  registro interno é o mesmo do `Register`, refatorado para
  `register(name, path, origin, replace)`.
- **Adapters**: `gdal`, `earthsearch`, `overpass`, `basemapcomposer`
  (tecnologia/serviço no nome do pacote, construtor curto — Princípio
  IX); a CLI só traduz flags, progresso, resumo e códigos de saída.

Os testes seguem o isolamento de sempre (Princípios VI e X): domínio e
application com mocks gerados das quatro portas; `earthsearch`/`overpass`
com `httptest`; `gdal` com scripts falsos no padrão do
`fake_ffmpeg_test.go`; `basemapcomposer` com PNG sintético pequeno e
leitura de volta do MBTiles; CLI com o serviço mockado. O GDAL real e a
rede real só entram na validação manual (`quickstart.md`).
