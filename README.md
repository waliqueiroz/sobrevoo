# Sobrevoo

Sobrevoo é uma ferramenta de linha de comando, em Go, que transforma um
trajeto GPS num vídeo de sobrevoo, no estilo Relive/Strava: uma câmera
virtual acompanha o caminho que você fez por cima do relevo real do terreno,
vestido com um mapa à sua escolha, enquanto um marcador percorre o traçado e
a distância, a elevação e o tempo da atividade aparecem na tela.

Tudo roda no seu computador, sem conta e sem servidor: o mapa e o relevo são
arquivos locais, registrados uma vez e usados em todos os voos da região. A
única exceção é o comando de preparação `geodata build`, que você invoca
explicitamente para baixar dados abertos — imagem de satélite, ruas e relevo
— e construir esses arquivos para você; nenhum outro comando acessa a rede,
e o voo em si é sempre offline. As dependências externas são o
[`ffmpeg`](https://ffmpeg.org), que codifica o vídeo final, e o
[GDAL](https://gdal.org), só para quem usa o `geodata build`. As mesmas
entradas dão sempre o mesmo resultado, byte a byte (o vídeo, desde que com o
mesmo `ffmpeg`).

O vídeo ainda não tem áudio.

- [Instalação](#instalação)
- [Seu primeiro voo](#seu-primeiro-voo)
- [Ajustando o vídeo](#ajustando-o-vídeo)
- [Quando algo dá errado](#quando-algo-dá-errado)
- [Além do `fly`: casos específicos](#além-do-fly-casos-específicos)
- [Referência dos comandos](#referência-dos-comandos)
- [Códigos de saída](#códigos-de-saída)

## Instalação

Você precisa do Go 1.26 ou mais novo e do `ffmpeg` com o codificador
`libx264`, no `PATH`:

```sh
brew install ffmpeg            # macOS
sudo apt install ffmpeg        # Debian e Ubuntu
winget install Gyan.FFmpeg     # Windows
```

O Sobrevoo não traz nem baixa o `ffmpeg`; se ele faltar, diz o que instalar
— no `fly`, antes de começar o voo.

Quem quiser que o próprio Sobrevoo construa o mapa e o relevo (o
`geodata build`, abaixo) precisa também do GDAL 3 ou mais novo, no `PATH`:

```sh
brew install gdal              # macOS
sudo apt install gdal-bin      # Debian e Ubuntu
```

No Windows, instale pelo [OSGeo4W](https://trac.osgeo.org/osgeo4w/). Como o
`ffmpeg`, o Sobrevoo não traz nem baixa o GDAL: o `geodata build` confere a
presença dele antes de baixar qualquer coisa e, se faltar, diz o que
instalar. Quem registra arquivos prontos não precisa dele.

```sh
go install github.com/waliqueiroz/sobrevoo/cmd/sobrevoo@latest
```

Ou, a partir do código-fonte:

```sh
git clone git@github.com:waliqueiroz/sobrevoo.git
cd sobrevoo
make build   # gera ./bin/sobrevoo
```

Para confirmar o que foi instalado, `sobrevoo --version` imprime o nome do
programa e a versão numa única linha — a tag usada no `go install` (por
exemplo, `sobrevoo v0.1.0`), ou uma indicação de que é uma compilação de
desenvolvimento quando não há tag nenhuma envolvida.

Todo comando aceita `--help`, que lista as flags com seus padrões. As
mensagens do programa são em inglês.

## Seu primeiro voo

São quatro passos: ter o trajeto, conseguir um mapa e um relevo da região,
registrá-los e voar. Os três primeiros você faz uma vez só; depois disso,
cada vídeo novo da mesma região é um único comando.

### 1. O trajeto

O **trajeto** é o registro GPS da sua atividade — a pedalada, a corrida, a
caminhada —, uma sequência de pontos com latitude, longitude e, normalmente,
altitude e horário. O Sobrevoo lê arquivos **GPX**, o formato que Strava,
Garmin Connect, Komoot e a maioria dos aplicativos de atividade física
exportam.

Não é preciso limpar o arquivo antes: o Sobrevoo descarta sozinho pontos com
coordenadas impossíveis, pontos repetidos em sequência e saltos fisicamente
implausíveis (acima de 130 km/h entre dois pontos), reordena os pontos por
horário quando necessário e suaviza o traçado. Um trajeto sem horários ou sem
altitude também funciona, com o que se perde descrito em
[Ajustando o vídeo](#sobreposições-de-tela).

### 2. O mapa base e o relevo

O Sobrevoo nunca embute dados geográficos. Para desenhar o voo, ele precisa
de dois arquivos que cubram a região do trajeto: o **mapa base**, a imagem
que veste o relevo, e o **relevo**, a altitude do terreno ponto a ponto.

O caminho mais curto é deixar o Sobrevoo construir os dois, a partir do
próprio trajeto:

```console
$ sobrevoo geodata build pedalada.gpx --name sp
Checking
Checking: GDAL 3.8.4
Planning the area: about 7482 km² (86 by 87 km)
Cropping the elevation
Registering: sp-elevation
Searching for a scene: sp
Getting the map features
Finding the OpenStreetMap region
Finding the OpenStreetMap region: downloading the region index: 2.1 MiB of 2.1 MiB (100%), 1.8 MiB/s
Finding the OpenStreetMap region: Sudeste (sudeste)
Downloading the OpenStreetMap extract: Sudeste: 1.1 GiB of 1.1 GiB (100%), 9.4 MiB/s
Reading the OpenStreetMap extract: Sudeste: 1.1 GiB of 1.1 GiB (100%), 61.2 MiB/s
Warping satellite imagery: S2A_MSIL2A_20261130T131211_R138_T23KLP_20261130T172341
Composing the base map: sp
Registering: sp
Searching for a scene: sp-surroundings
Warping satellite imagery: S2A_MSIL2A_20261130T131211_R138_T23KLP_20261130T172341
Composing the base map: sp-surroundings
Registering: sp-surroundings
Area: lat [-23.950000, -23.170000], lon [-47.080000, -46.235000]
Style: hybrid
Imagery: sentinel
Scene: S2A_MSIL2A_20261130T131211_R138_T23KLP_20261130T172341 (2026-11-30, 3.2% cloud)
Base map registered as "sp" (/home/voce/.sobrevoo/data/sp.mbtiles), covering lat [-23.625000, -23.495000], lon [-46.730000, -46.585000]
Surroundings imagery: S2A_MSIL2A_20261130T131211_R138_T23KLP_20261130T172341
Surroundings map registered as "sp-surroundings" (/home/voce/.sobrevoo/data/sp-surroundings.mbtiles), covering lat [-23.950000, -23.170000], lon [-47.080000, -46.235000]
Elevation registered as "sp-elevation" (/home/voce/.sobrevoo/data/sp-elevation.tif), covering lat [-23.950000, -23.170000], lon [-47.080000, -46.235000]
```

No terminal, as linhas do download e da leitura do recorte se atualizam no
lugar enquanto andam, com o tempo restante; no exemplo, elas aparecem como
ficam no fim. Numa construção seguinte na mesma região, o recorte vem do
cache, e a linha da leitura diz a data em que ele foi baixado
(`Sudeste, cached on 2026-12-20`).

O `geodata build` é o único comando que acessa a rede, e só quando você o
invoca. Ele baixa dados abertos da área do trajeto (a imagem de satélite
Sentinel-2 mais limpa, as ruas, águas e nomes de lugares do OpenStreetMap e
o relevo do Copernicus DEM GLO-30), constrói o mapa e o relevo com o GDAL e
já os registra, prontos para o voo. A atribuição de cada fonte fica gravada
no próprio arquivo.

Os nomes dos arquivos e dos registros vêm do `--name`. Com `--name sp`, como
no exemplo, o build grava três arquivos em `~/.sobrevoo/data/` e registra
cada um com o nome do arquivo:

| Registro | Arquivo | O que é |
|---|---|---|
| `sp` | `sp.mbtiles` | o mapa de detalhe, com imagem, ruas, águas e nomes, só em volta do trajeto |
| `sp-surroundings` | `sp-surroundings.mbtiles` | o mapa de entorno, só com a imagem (ou só o relevo sombreado, no estilo `map`), numa área bem maior e com menos resolução |
| `sp-elevation` | `sp-elevation.tif` | o relevo da área inteira |

Com `--name serra`, os registros seriam `serra`, `serra-surroundings` e
`serra-elevation`.

São dois mapas porque a câmera não fica sempre perto do trajeto: a abertura
e o fechamento do vídeo mostram o trajeto inteiro de longe. Por isso a área
que o build constrói é a do trajeto com uma margem (6 km por padrão,
`--margin`), somada a tudo o que a câmera do `fly` enxerga com os padrões
dele. O mapa de
detalhe cobre só o trajeto com a margem, em alta resolução. O de entorno
cobre a área inteira, mais grosso e sem ruas nem nomes, que de longe não
apareceriam. No voo, o Sobrevoo usa sozinho o de detalhe perto do trajeto e
o de entorno no resto, então um único `build` já basta para o `fly` padrão.
Escolher só o de detalhe, com `--base-map sp`, faz o voo ser recusado
(código `19`), porque ele não cobre a abertura nem o fechamento.

O que foi baixado no caminho fica em `~/.sobrevoo/cache/`, para que uma
construção seguinte na mesma região não baixe tudo de novo. Os estilos de
mapa, a imagem de 2 m do satélite brasileiro CBERS-4A (`--imagery cbers`),
a origem das ruas e o funcionamento do cache estão na
[referência do `geodata build`](#geodata-build).

Se preferir trazer os arquivos prontos — um mapa que você já tem, outra
imagem, outro relevo —, os formatos aceitos são estes:

- O **relevo** — o que dá forma às montanhas e aos vales do vídeo — é um
  **GeoTIFF** de uma banda, em
  coordenadas geográficas (latitude e longitude, como o WGS84), sem
  compressão ou com compressão Deflate ou LZW, em metros ou pés. O
  [Copernicus DEM GLO-30](https://dataspace.copernicus.eu) e o SRTM, ambos
  gratuitos e distribuídos por fontes como o
  [OpenTopography](https://opentopography.org), já vêm assim. Se o seu
  arquivo estiver em outra projeção (UTM, por exemplo), o GDAL converte:
  `gdalwarp -t_srs EPSG:4326 -co COMPRESS=DEFLATE entrada.tif relevo.tif`.
- O **mapa base** — ruas, imagem de satélite, um mapa topográfico — é um
  **MBTiles de imagem**, com as peças em PNG,
  JPG ou WebP e a área coberta declarada nos metadados (`bounds`). Uma forma
  de gerar um é o algoritmo *Generate XYZ tiles (MBTiles)* do
  [QGIS](https://qgis.org), a partir de qualquer camada de mapa aberta nele;
  respeite os termos de uso de quem fornece o mapa. **MBTiles vetorial** (com
  peças `pbf`, como os do OpenMapTiles ou do BBBike) **não serve**: é aceito
  no registro, mas recusado na hora de desenhar.

Os dois arquivos precisam cobrir com folga o **entorno** do trajeto, não só
o traçado: a câmera voa afastada e enxerga longe, sobretudo na abertura e no
fechamento do vídeo, quando mostra o trajeto inteiro de cima. Uma área de
vários quilômetros em volta é o normal; num passeio de 3 km de lado, a área
vista pode passar de 15 km de lado.

### 3. O registro

O **registro** é a lista dos mapas e relevos que você apresentou ao
Sobrevoo, cada um com um nome escolhido por você. Ele só guarda o caminho do
arquivo e a área que ele cobre — o arquivo continua onde está e não pode ser
movido depois (se for, remova o registro com `geodata remove` e registre o
arquivo de novo). O registro fica em
`~/.sobrevoo/registry.json`. Quem construiu com o `geodata build` já tem o
mapa e o relevo registrados e pode pular direto para a conferência.
Registrar na mão é para os arquivos trazidos prontos:

```console
$ sobrevoo geodata register ~/mapas/sp-satelite.mbtiles --name sp-mapa
Registered "sp-mapa" as base map, covering lat [-23.800000, -23.300000], lon [-46.900000, -46.300000]
$ sobrevoo geodata register ~/mapas/sp-relevo.tif --name sp-relevo
Registered "sp-relevo" as elevation, covering lat [-24.000000, -23.000000], lon [-47.000000, -46.000000]
```

Você não diz se o arquivo é mapa ou relevo, nem a área: o Sobrevoo descobre
as duas coisas pelo conteúdo. Para conferir se o trajeto está dentro do que
foi registrado:

```console
$ sobrevoo geodata check pedalada.gpx
Coverage: full
Base map sources used: sp-mapa
Elevation sources used: sp-relevo
```

`check` confere os pontos do trajeto, não o entorno que a câmera vê: um
`full` aqui é um bom sinal, mas o voo ainda pode recusar uma área de borda
(veja [Quando algo dá errado](#quando-algo-dá-errado)).

### 4. O voo

```console
$ sobrevoo fly pedalada.gpx --output pedalada.mp4
Stage 1/5: treating the track
Stage 2/5: planning the camera
Stage 3/5: slicing the geo data
Stage 4/5: drawing the frames
Drawing frame 1020/1020 (100.0%), elapsed 00:23:41
Stage 5/5: encoding the video
Encoding frame 1020/1020 (100.0%), elapsed 00:01:20
Frames: 1020 requested, 1020 drawn, 0 kept (already in the destination)
Resolution: 1080x1920
Time: 00:23:41
Holes (in the frames drawn now): none
Video written to pedalada.mp4
Frames: 1020
Duration: 00:00:34.000
Resolution: 1080x1920
Frame rate: 30 fps
Quality: medium
Size: 15.7 MiB
Encoder: ffmpeg 7.1 (libx264)
Time: 00:01:20
Total time: 00:25:02
```

Pronto: `pedalada.mp4` é um vídeo vertical (1080×1920, para celular e redes
sociais) que abre mostrando o trajeto inteiro de cima, desce para acompanhar
o marcador do início ao fim e fecha mostrando o trajeto completo de novo. A
duração, quando você não escolhe uma, cresce com o comprimento do trajeto,
entre 20 s e 120 s.

A etapa demorada é o desenho dos quadros: dezenas de minutos na resolução
padrão. Para um teste rápido antes do vídeo definitivo, use uma resolução
menor e a qualidade mais baixa — `--resolution 540x960 --quality low` leva
uma fração do tempo.

#### O que acontece durante o voo

Antes de qualquer etapa, o `fly` confere o que pode recusar sem ler o trajeto:
os valores das flags (inclusive se `--output` termina em `.mp4`) e se o
arquivo do trajeto abre, depois o destino do vídeo (que, sem `--overwrite`,
ainda não pode existir) e por fim se o `ffmpeg` está disponível. Só então
passa pelas cinco etapas que a saída numera:

1. **Tratamento do trajeto** — lê o GPX, descarta os pontos inválidos e
   reduz e suaviza o traçado (veja `--simplification` e `--smoothing`).
2. **Planejamento da câmera** — calcula o **plano de câmera**: para cada
   quadro do vídeo, onde a câmera está, para onde aponta e em que ponto do
   trajeto está o marcador. O movimento sai sempre suave, mesmo em curvas
   fechadas e retornos, e paradas longas são comprimidas.
3. **Recorte dos dados geográficos** — reúne o **recorte**: só as peças do
   mapa e as amostras de relevo que a câmera vai de fato enxergar, no nível
   de detalhe adequado à distância em que ela voa. É aqui que o Sobrevoo
   confere se o mapa e o relevo registrados cobrem toda a área vista, e
   recusa, dizendo o que falta, se não cobrirem — antes de gastar tempo
   desenhando.
4. **Desenho dos quadros** — desenha os **quadros**, as imagens que formam o
   vídeo, uma por instante: o relevo em perspectiva vestido com o mapa, o
   traçado até o marcador, o marcador e as sobreposições de tela.
5. **Codificação do vídeo** — o `ffmpeg` junta os quadros num MP4 (H.264,
   sem áudio).

Sem `--keep`, nada disso fica para trás: o plano e o recorte nunca tocam o
disco, e os quadros vivem num diretório temporário, apagado ao final mesmo
em caso de falha ou interrupção. `Ctrl+C` encerra de forma ordenada, assim
que a etapa em curso permitir, diz quais etapas já tinham terminado e nunca
deixa um vídeo pela metade.

Cada uma dessas etapas existe também como comando próprio, para quem quiser
examinar ou reaproveitar um resultado intermediário — são cinco etapas, mas
**quatro comandos**, porque o tratamento do trajeto não é um comando à parte:
ele acontece dentro do `plan`, que recebe o GPX e já o trata antes de
planejar.

| Etapas do `fly` | Comando equivalente | Produz |
|---|---|---|
| 1 e 2 | `sobrevoo plan <trajeto.gpx> --export plano.json` | o plano de câmera |
| 3 | `sobrevoo geodata slice plano.json --export recorte.zip` | o recorte |
| 4 | `sobrevoo render all plano.json recorte.zip --output quadros/` | os quadros |
| 5 | `sobrevoo video plano.json quadros/ --output voo.mp4` | o vídeo |

Rodar esses quatro comandos na mão, com os mesmos valores, dá o mesmo vídeo,
byte a byte, que o `fly` — é literalmente o mesmo código. Ficam de fora o
`geodata register`, que é preparação, feita uma vez antes de qualquer voo, e
o `inspect`, que só mostra o resultado do tratamento do trajeto, sem fazer
parte do voo. Veja [Além do `fly`](#além-do-fly-casos-específicos).

## Ajustando o vídeo

Todas as flags desta seção são do `fly`. Os comandos individuais aceitam as
que dizem respeito à sua etapa, com o mesmo nome, os mesmos valores, os
mesmos padrões e as mesmas mensagens de erro — a
[referência](#referência-dos-comandos) diz qual comando aceita qual.

### Câmera, duração e formato

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--duration` | segundos, maior que 0 e até 3600 | automática | Duração do vídeo. Sem ela, é calculada a partir do comprimento do trajeto (de 20 s a 120 s); um valor curto demais para o trajeto é recusado, dizendo o mínimo |
| `--fps` | 1 a 120 | `30` | Quadros por segundo |
| `--distance` | `low`, `medium`, `high` | `medium` | Quão longe a câmera voa do marcador |
| `--tilt` | `low`, `medium`, `high` | `medium` | Quão de cima a câmera olha: `low` perto do horizonte, `high` quase na vertical |
| `--aspect` | `L:A`, inteiros de 1 a 1000, razão de `1:5` a `5:1` | `9:16` | Proporção do vídeo, usada para enquadrar o trajeto inteiro na abertura e no fechamento |
| `--resolution` | `LxA` em pixels, ambos pares, de 180 a 3840 por lado, no máximo 3840×2160 no total | `1080x1920` | Tamanho dos quadros e do vídeo |

`--aspect` e `--resolution` andam juntos: para um vídeo horizontal, use
`--aspect 16:9 --resolution 1920x1080`. Uma resolução mais estreita que a
proporção do plano é aceita, mas gera um aviso, porque a abertura e o
fechamento podem sair cortados nas laterais.

### Tratamento do traçado

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--simplification` | `low`, `medium`, `high` | `medium` | Quanto o traçado é reduzido: quanto mais alto, menos pontos e menos detalhe nas curvas pequenas |
| `--smoothing` | `low`, `medium`, `high` | `medium` | Quanto o traçado é suavizado: quanto mais alto, mais arredondadas as curvas |

Os dois níveis mudam o traçado desenhado e o caminho que a câmera segue.

### Aparência

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--trail-color` | `#RRGGBB` | `#FFB000` | Cor do traçado |
| `--trail-width` | proporção da altura do quadro, de `0.0005` a `0.05` | `0.005` | Espessura do traçado |
| `--marker-color` | `#RRGGBB` | `#E5252A` | Cor do marcador |
| `--marker-radius` | proporção da altura do quadro, de `0.001` a `0.1` | `0.012` | Raio do marcador |
| `--background-color` | `#RRGGBB` | `#20262E` | Cor do fundo: acima do horizonte, fora da área do recorte e por baixo de uma peça de mapa parcialmente transparente |

A espessura e o raio são proporções da altura do quadro, para o desenho
manter o mesmo aspecto em qualquer resolução; numa resolução muito pequena,
um mínimo em pixels impede que sumam. Duas marcações não são ajustáveis,
porque são o significado da imagem e não estilo: onde falta uma peça de mapa,
o quadro mostra uma **hachura cinza**; onde o relevo não tem valor, um
**xadrez magenta**. O Sobrevoo nunca inventa um dado que não tem.

### Sobreposições de tela

As sobreposições ficam fixas na tela, por cima do terreno. No alto, numa
faixa horizontal, ficam os blocos de números, lado a lado, em colunas de
mesma largura e com o texto direto sobre a imagem, sem painel atrás. Cada
bloco mostra, de cima para baixo, o rótulo por extenso, o valor em letra bem
maior e a unidade (o tempo decorrido não tem unidade). Os blocos aparecem
sempre nesta ordem, qualquer que seja a ordem pedida em `--overlay-blocks`:
"Velocidade", "Elevação", "Distância", "Ganho" e "Tempo decorrido".

Na parte de baixo, sempre que o trajeto tem elevação, fica o perfil de
elevação do trajeto inteiro, com um marcador que avança com o voo. Como o
texto, ele tem um contorno que o destaca do terreno.

Por padrão aparecem a velocidade, a elevação no ponto do marcador, a
distância percorrida até ele e o perfil. O ganho acumulado até o marcador e
o tempo decorrido da atividade só aparecem se você os pedir pelo nome em
`--overlay-blocks`.

Todos os valores vêm do trajeto, nunca do relevo registrado. A velocidade é
a média de uma janela de 30 segundos em torno do marcador, e não a
velocidade entre dois pontos seguidos do GPS, que oscilaria demais para ser
lida. O ganho acumulado no último quadro é o mesmo ganho de elevação que o
`inspect` mostra para o trajeto, com os mesmos níveis de tratamento.

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--overlays` | `true`, `false` | `true` | Liga ou desliga todos os blocos de uma vez |
| `--overlay-blocks` | lista separada por vírgula de `distance`, `elevation`, `gain`, `time`, `profile`, `speed` | `distance,elevation,speed,profile` (sem `gain` nem `time`) | Quais blocos aparecem, quando `--overlays` não é `false` — sempre desenhados na mesma ordem fixa, qualquer que seja a ordem da lista |

Por ser uma flag booleana, `--overlays` precisa do sinal de igual para ser
desligada: `--overlays=false`. Um trajeto sem altitude em todos os pontos
fica sem a elevação, sem o ganho e sem o perfil; um sem horários (ou com
horários inconsistentes) fica sem o tempo e sem a velocidade — e o
marcador avança pela distância, não pelo relógio.

### Escolha da fonte de dados

Com mais de um mapa ou relevo registrado, o Sobrevoo escolhe sozinho, ponto a
ponto, a fonte mais específica entre as que cobrem aquele ponto (a de menor
área; em caso de empate, a registrada primeiro) — e pode, assim, combinar
fontes diferentes ao longo de um mesmo trajeto. Para usar uma fonte
específica:

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--base-map` | nome já registrado como mapa base | seleção automática | Usa exclusivamente esse mapa base |
| `--elevation` | nome já registrado como relevo | seleção automática | Usa exclusivamente esse relevo |

A escolha explícita nunca mistura fontes: se a fonte pedida não cobrir toda
a área, o voo é recusado, em vez de ser completado em silêncio por outra
fonte registrada.

### Fotos do trajeto

Tirou fotos durante o passeio? Aponte `--photos` para a pasta (ou para
arquivos, repetindo a flag) e elas entram no vídeo, no estilo Relive:

```console
$ sobrevoo fly pedalada.gpx --output pedalada.mp4 --photos ~/fotos-da-pedalada
```

Cada foto é casada com o trajeto pela hora do EXIF — a foto aparece num
cartão quando o voo passa pelo ponto onde ela foi tirada, e um ícone de
câmera marca esse ponto no traçado durante o voo inteiro (fotos tiradas
quase no mesmo lugar compartilham um ícone, com a contagem). Se a foto
tiver GPS no EXIF, o ícone fica na coordenada dela; sem GPS, o relógio do
GPX diz onde você estava. Foto fora do horário da atividade, ou sem hora
no EXIF, fica de fora com um aviso — nunca entra em silêncio nem num lugar
inventado. No modo `overlay`, se muitas fotos se atropelam perto do fim
do voo e o cartão de alguma não couber — ou couber só um piscar de
poucos quadros —, ela também fica de fora com aviso (use
`--photo-mode pause` ou um `--photo-duration` menor para mostrá-la).
JPEG e PNG são aceitos; HEIC, não.

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--photos` | diretório ou arquivo (repetível) | — | Fotos do trajeto, casadas pela hora do EXIF |
| `--photo-mode` | `overlay`, `pause` | `overlay` | `overlay`: o cartão aparece sobre o voo em movimento; `pause`: o voo congela em cada foto enquanto o cartão está na tela (o vídeo fica mais longo) |
| `--photo-duration` | segundos | `1.6` (overlay), `2` (pause) | Quanto tempo cada cartão fica na tela |
| `--photo-time-shift` | duração com sinal, ex. `+1h`, `--photo-time-shift=-90s` | `0` | Corrige o relógio da câmera adiantado ou atrasado: é somada à hora da foto antes de casá-la com o trajeto. Só vale para fotos sem fuso gravado e sem carimbo de hora GPS; as que têm um dos dois já trazem a hora absoluta e não mudam |

As mesmas flags valem em `render frame` e `render all`. O `video` não
precisa delas: os próprios quadros dizem quantos são, então um conjunto
desenhado no modo `pause` é montado inteiro sem repeti-las. Sem `--photos`,
o vídeo sai sem cartões nem ícones de câmera. As fotos pedem um trajeto com
horários, porque sem eles não há relógio para casar (código `68`).

### Saída

| Flag | Valores | Padrão | O que faz |
|---|---|---|---|
| `--output` | caminho terminado em `.mp4` | — | Destino do vídeo (obrigatória) |
| `--quality` | `low`, `medium`, `high` | `medium` | `low` é rápido e pequeno, para conferir; `medium`, para publicar; `high`, para guardar. Um nível mais alto dá um arquivo maior ou igual, sem mudar a duração, a resolução nem a ordem dos quadros |
| `--overwrite` | — | — | Substitui o vídeo se ele já existir (e, com `--keep`, os intermediários desatualizados) |
| `--keep` | diretório | — | Guarda o plano, o recorte e os quadros para reaproveitá-los numa execução seguinte; veja [Guardar e reaproveitar](#guardar-e-reaproveitar-entre-execuções---keep) |

## Quando algo dá errado

As mensagens de erro do Sobrevoo dizem o que aconteceu e, quase sempre, o que
fazer; o código de saída de cada uma está em
[Códigos de saída](#códigos-de-saída). Os tropeços mais comuns num primeiro
voo:

- **`area is not fully covered by the registered geo data`** (código `19`): o
  mapa ou o relevo não cobrem toda a área que a câmera vê. A mensagem lista os
  trechos e o que falta em cada um (mapa base, relevo ou os dois). Registre
  um arquivo que cubra mais área em volta do trajeto.
- **`geo data slice is too large`** (código `20`): o recorte passaria de
  1,5 GiB. Acontece com mapas de muito detalhe (níveis de zoom 17 e 18) e a
  câmera perto do chão. Afaste a câmera com `--distance high`, use um mapa
  com nível máximo de detalhe menor, ou um trajeto mais curto.
- **`tile format is not supported for drawing`** (código `31`): o mapa base
  registrado é um MBTiles vetorial. Use um MBTiles de imagem.
- **`unsupported geo data file format`** (código `7`, no `register`): o
  arquivo não é um MBTiles nem um GeoTIFF que o Sobrevoo entenda — por
  exemplo, um GeoTIFF em projeção UTM, que precisa ser convertido para
  latitude e longitude (veja [O mapa base e o relevo](#2-o-mapa-base-e-o-relevo)).
- **`video encoder not available`** (código `46`): o `ffmpeg`, ou o
  `libx264` dentro dele, não foi encontrado. Instale como em
  [Instalação](#instalação).
- **`video destination already exists`** (código `47`): o vídeo de destino já
  existe. Escolha outro `--output` ou passe `--overwrite`.

## Além do `fly`: casos específicos

### Guardar e reaproveitar entre execuções (`--keep`)

Com `--keep <diretório>`, o `fly` guarda os três resultados intermediários
nesse diretório (criado se ainda não existir), em vez de descartá-los:

```text
<diretório>/
├── plan.json     # o plano de câmera, como o de "plan --export"
├── slice.zip     # o recorte, como o de "geodata slice --export"
└── frames/       # os quadros, como os de "render all --output"
```

Numa execução seguinte com o mesmo `--keep`, o `fly` reaproveita o que ainda
vale para o trajeto e os valores informados agora, e avisa numa linha logo
abaixo da etapa:

```console
Stage 2/5: planning the camera
  unchanged since the last run under --keep, reusing plan.json
Stage 3/5: slicing the geo data
  unchanged, reusing slice.zip
```

O plano é sempre recalculado — é rápido — e só comparado com o guardado; o
ganho de tempo está no recorte e, sobretudo, nos quadros, que não são
redesenhados. O que vale depende do que mudou:

| O que mudou desde a execução anterior | Plano | Recorte | Quadros |
|---|---|---|---|
| nada (só um `--output` novo), ou a execução anterior foi interrompida | reaproveitado | reaproveitado | reaproveitados; só os que faltam são desenhados |
| só `--quality`, com um `--output` novo | reaproveitado | reaproveitado | reaproveitados (só o vídeo é refeito) |
| `--resolution`, uma flag de aparência ou de sobreposição | reaproveitado | reaproveitado | redesenhados |
| as fotos (`--photos` ou o conteúdo delas), `--photo-mode`, `--photo-duration` ou `--photo-time-shift` | reaproveitado | reaproveitado | redesenhados |
| `--base-map` ou `--elevation`, ou o registro, de um jeito que muda as fontes de que o recorte seria tirado agora (inclusive passar de seleção automática para explícita, ou o contrário) | reaproveitado | refeito | redesenhados |
| `--duration`, `--fps`, `--distance`, `--tilt`, `--aspect`, `--simplification`, `--smoothing` ou o próprio trajeto | refeito | refeito | redesenhados |

Duas regras de proteção valem aqui, iguais às dos comandos individuais:

- Um intermediário desatualizado só é substituído com `--overwrite`. Sem
  ela, o `fly` recusa (o plano com o código `15`, o recorte com o `23`, os
  quadros de outro conjunto com o `37`) em vez de apagar um resultado
  anterior.
- `--overwrite` também redesenha todos os quadros, mesmo os que ainda valem
  (a mesma regra do `render all --overwrite`). Por isso, para aproveitar os
  quadros prontos e só refazer o vídeo — numa troca de `--quality`, por
  exemplo —, use um `--output` que ainda não exista, em vez de
  `--overwrite`.

Arquivos seus dentro do diretório que não sejam esses três nunca são lidos,
alterados nem removidos.

### Conferir um quadro antes do voo inteiro

O desenho de todos os quadros é demorado; para testar uma cor, um
enquadramento ou as sobreposições, desenhe um só:

```sh
sobrevoo plan pedalada.gpx --export plano.json
sobrevoo geodata slice plano.json --export recorte.zip
sobrevoo render frame plano.json recorte.zip --number 300 --output conferir.png --trail-color "#00FF00"
```

O quadro sai idêntico, pixel a pixel, ao mesmo quadro dentro do voo inteiro
com os mesmos valores. Depois de satisfeito, `render all` e `video`
completam o voo a partir do mesmo plano e do mesmo recorte — ou o `fly`, com
as mesmas flags.

### Inspecionar o trajeto

`sobrevoo inspect pedalada.gpx` mostra o que o tratamento do trajeto fez com
o arquivo — quantos pontos foram descartados e por quê, quantos sobraram
depois da redução — e o resumo da atividade: distância, ganho de elevação,
duração e a área coberta. Útil para entender um GPX estranho, ou para ver o
efeito de `--simplification` e `--smoothing` antes de voar.

### Consultar a elevação de um ponto

`sobrevoo geodata elevation --lat <graus> --lon <graus>` informa a elevação,
em metros, que o relevo registrado dá para uma coordenada, e de qual arquivo
e célula ela veio — para conferir o relevo contra outra fonte.

### Rodar uma etapa de cada vez

Os quatro comandos da tabela de
[O que acontece durante o voo](#o-que-acontece-durante-o-voo) servem para
ver ou guardar um resultado intermediário, gerar um recorte uma vez e
desenhar vários voos a partir dele, ou repetir só a etapa que mudou. Cada
arquivo intermediário é verificado ao ser lido: um recorte de outro plano,
ou quadros de outro plano, são recusados em vez de misturados.

## Referência dos comandos

As flags compartilhadas — de câmera, de tratamento, de aparência, de
sobreposição, de escolha de fonte e de qualidade — estão descritas uma única
vez, em [Ajustando o vídeo](#ajustando-o-vídeo). Esta seção lista quais cada
comando aceita e descreve só as que são próprias dele. Toda saída de resumo
vai para a saída padrão; o progresso e os avisos, para a saída de erro.

Uma regra vale para todo comando que grava um arquivo: o destino nunca é
sobrescrito sem `--overwrite`, e o arquivo só aparece quando está completo —
uma interrupção, falta de espaço ou falha nunca deixa um arquivo pela metade.

### `fly`

```sh
sobrevoo fly <trajeto.gpx> --output <voo.mp4> [flags]
```

Aceita todas as flags de [Ajustando o vídeo](#ajustando-o-vídeo).

### `inspect`

```sh
sobrevoo inspect <trajeto.gpx> [--simplification low|medium|high] [--smoothing low|medium|high]
```

```console
$ sobrevoo inspect pedalada.gpx
Format: GPX
Points: 3633 -> 82 (original -> treated)
Distance: 9.52 km
Elevation gain: 183.4 m
Duration: 1h4m6s
Bounding box: lat [-23.571204, -23.549254], lon [-46.672310, -46.647837]
Discarded points: 318 (impossible coordinates: 0, consecutive duplicates: 318, implausible jumps: 0)
```

`Points` compara os pontos do arquivo com os que sobram depois da limpeza,
da redução e da suavização. Sem altitude ou sem horários no arquivo, a linha
correspondente diz `not available`; um trajeto que cruza o meridiano de 180°
é marcado como tal em `Bounding box`.

### `geodata`

```sh
sobrevoo geodata register <arquivo> --name <nome>
sobrevoo geodata list
sobrevoo geodata remove <nome> [--delete-files]
sobrevoo geodata clear --confirm [--delete-files]
sobrevoo geodata check <trajeto.gpx> [--base-map <nome>] [--elevation <nome>]
sobrevoo geodata slice <plano.json> [--export <recorte.zip>] [--overwrite] [--base-map <nome>] [--elevation <nome>]
sobrevoo geodata elevation --lat <graus> --lon <graus>
sobrevoo geodata build <trajeto.gpx> --name <nome> [--style hybrid|satellite|map]
              [--only both|base-map|elevation] [--labels places|none]
              [--imagery sentinel|cbers] [--margin <km>]
              [--max-cloud <porcentagem>] [--force]
```

- **`register`** registra um mapa base (MBTiles) ou um relevo (GeoTIFF) sob
  `--name` (obrigatória, única no registro). O tipo e a área vêm do conteúdo
  do arquivo.
- **`list`** lista os registros, com o tipo e a área de cada um; um registro
  construído pelo `build` mostra também, entre colchetes, de onde veio (a
  cena de satélite e a data, por exemplo). Um registro cujo arquivo foi
  movido ou apagado continua listado, marcado com `(file not found)`, e
  deixa de ser usado pelos demais comandos.
- **`remove`** remove um registro pelo nome. Sem `--delete-files`, nunca
  apaga o arquivo. Com `--delete-files`, apaga também o arquivo, mas só se
  ele estiver dentro de `~/.sobrevoo/data/` (onde o `build` grava) e nenhum
  outro registro apontar para ele; um arquivo seu registrado de outro lugar
  fica onde está, e o resumo diz por quê.
- **`clear`** remove todos os registros de uma vez. Sem `--confirm`, não
  remove nada e diz quantos registros seriam removidos; não há pergunta
  interativa. Sem `--delete-files`, nunca apaga os arquivos; com ela, apaga
  os de `~/.sobrevoo/data/`, pela mesma regra do `remove`.
- **`check`** diz se os pontos do trajeto estão cobertos por mapa base **e**
  relevo: `full`, `partial` ou `none`, com os trechos descobertos (dados pelas
  coordenadas de onde cada um começa e termina) e o que falta em cada um. Sai
  com código `0` sempre que consegue ler o trajeto, mesmo sem cobertura.
  Aceita `--base-map` e `--elevation`; com elas, o relatório reflete só a
  fonte pedida, e o que ela não cobre aparece como lacuna.
- **`slice`** é a etapa 3 do voo: lê um plano exportado por `plan --export` e
  reúne o recorte. Aceita `--base-map` e `--elevation`. Sem `--export`, só
  mostra o resumo; com `--export <recorte.zip>`, grava o recorte num ZIP
  (`--overwrite`, só junto com `--export`, substitui um arquivo existente).
  Peças que faltam dentro de um mapa registrado são listadas e não
  interrompem o recorte — viram a hachura cinza nos quadros; amostras sem
  valor no relevo ficam marcadas como sem valor, nunca como zero.
- **`elevation`** lê a elevação de uma coordenada (`--lat` de -90 a 90 e
  `--lon` de -180 a 180, ambas obrigatórias, em graus decimais), ou diz que o
  arquivo não tem valor para aquele ponto.
- **`build`** constrói e registra, a partir de dados abertos, os mapas e o
  relevo da área em volta de um trajeto. É o único comando que acessa a
  rede, e está descrito em [`geodata build`](#geodata-build), abaixo.

```console
$ sobrevoo geodata list
sp-mapa (base map): lat [-23.800000, -23.300000], lon [-46.900000, -46.300000]
sp-relevo (elevation): lat [-24.000000, -23.000000], lon [-47.000000, -46.000000]
$ sobrevoo geodata slice plano.json --export recorte.zip
Area: lat -23.6612 to -23.4593, lon -46.7637 to -46.5561
Base map detail (sp-mapa): level 16 (ideal 16, source offers 10-16; within the source's range)
  nearest camera distance 2780.9 m, area closest to the equator at latitude 23.46, tiles of at most 4.27 m/px
Map tiles: 3779 present, 3 missing
  missing: sp-mapa level 16 x=24278 y=37181
  missing: sp-mapa level 16 x=24279 y=37181
  missing: sp-mapa level 16 x=24280 y=37181
Elevation samples: 101505 (100 without value)
Elevation range: 700.0 m - 1099.0 m
Sources:
  sp-mapa (base map, MBTiles)
  sp-relevo (elevation, GeoTIFF)
Size: 46.6 MiB
Slice written to recorte.zip
$ sobrevoo geodata elevation --lat -23.5505 --lon -46.6333
Elevation: 760.0 m
Source: sp-relevo (cell row 1203, column 884)
```

O resumo do `slice` explica o nível de detalhe escolhido para o mapa: o
ideal para a menor distância em que a câmera passa, limitado ao que o arquivo
oferece.

#### `geodata build`

O `build` exige o GDAL instalado, e confere isso antes de baixar qualquer
coisa. `--name` é obrigatória e dá nome a tudo o que ele grava em
`~/.sobrevoo/data/`: o mapa de detalhe fica registrado como `<nome>`, o de
entorno como `<nome>-surroundings` e o relevo como `<nome>-elevation` (veja
o exemplo em [O mapa base e o relevo](#2-o-mapa-base-e-o-relevo)).

**O que construir.** `--style` escolhe o mapa: `hybrid` (o padrão; imagem de
satélite com as ruas, águas e nomes de lugares do OpenStreetMap desenhados
por cima), `satellite` (só a imagem) ou `map` (ruas sobre um relevo
sombreado, sem imagem de satélite). `--only` constrói só os mapas
(`base-map`), só o relevo (`elevation`) ou tudo (`both`, o padrão).
`--labels none` omite os nomes de lugares.

**A área.** É a do trajeto com a margem de `--margin` quilômetros (6 por
padrão) somada ao que a câmera do `fly` padrão enxerga. O mapa de detalhe
cobre o trajeto com a margem, e o de entorno, a área inteira, em resolução
menor. As ruas e os nomes só são desenhados no de detalhe, então, na
abertura, vista de longe, eles aparecem só num retângulo em volta do
trajeto. No estilo `map`, o entorno é só o relevo sombreado. Uma área acima
de 100.000 km² é recusada antes de baixar qualquer coisa: divida o trajeto.
Perto desse teto, a construção baixa centenas de megabytes, e o relevo
sozinho passa de 400 MB; o começo do build mostra o tamanho da área. Um
trajeto que cruza o meridiano de 180° não pode ser construído.

**A imagem de satélite.** Por padrão é a Sentinel-2, de 10 m por pixel, que
cobre o mundo todo. O build escolhe a cena de menor nuvem que cobre a área,
até o limite de `--max-cloud` (20% por padrão). Se nenhuma cobre sozinha,
combina duas complementares, e, se nem assim, até 25 cenas em mosaico. Se
nem o mosaico cobre, o comando recusa sem construir o mapa. O resumo avisa
quando a cena escolhida tem mais de 10% de nuvem.

**A imagem do CBERS-4A.** `--imagery cbers` troca a imagem do mapa de
detalhe pela do satélite brasileiro CBERS-4A (INPE), de 2 m por pixel, mais
nítida, mas só disponível na área que o catálogo do INPE declara cobrir. O
mapa de entorno continua com a Sentinel-2, e o resumo avisa que as cores
podem mudar onde os dois se encontram.

- **Cor:** a imagem crua do CBERS-4A sai lavada e arroxeada, então o build
  aplica nela uma correção de cor calibrada (esticamento de percentis por
  canal e saturação). Franjas azuis e magenta em vegetação escura continuam
  visíveis, porque estão na própria fonte.
- **Nuvem:** o acervo é esparso (pode haver só algumas cenas em vários anos
  sobre o mesmo lugar), e o catálogo não informa a nuvem de cada uma. O
  build estima a nuvem de cada candidata pela miniatura que o catálogo
  publica, sobre a área de detalhe, e o `--max-cloud` vale para essa
  estimativa, marcada como estimada no resumo.
  Uma cena com mais de um ano gera um aviso de idade.
- **Sem cena utilizável:** se nenhuma cena cobre a área de detalhe (fora da
  área do catálogo, nenhuma limpa o bastante ou o catálogo fora do ar), o
  build não falha: constrói o detalhe com a Sentinel-2, diz o motivo no
  resumo e registra a imagem usada de fato na proveniência e na atribuição.
  Essa troca vale só para a busca. Se a cena já escolhida não puder ser
  baixada, o build falha, e a mensagem lembra que `--imagery sentinel`
  constrói a mesma área.
- **Tempo e tamanho:** o servidor do INPE é lento, cada cena leva minutos
  para baixar, e o mapa de detalhe fica bem mais pesado que o da Sentinel-2,
  porque as peças em PNG guardam a textura de 2 m.
- **Recusas:** `--imagery cbers` com `--style map` ou com `--only elevation`
  é recusado antes de baixar qualquer coisa, porque não há imagem de
  satélite para trocar.

**As ruas, águas e nomes.** Vêm de um recorte `.osm.pbf` da
[Geofabrik](https://download.geofabrik.de). O build escolhe sozinho a menor
região que cobre a área, baixa o recorte uma vez, com o progresso na tela, e
filtra a área localmente. No Brasil, a menor divisão é a região: o Nordeste
inteiro tem uns 450 MB. Um trajeto que cruza a divisa entre duas regiões
(Bahia e Minas, por exemplo) baixa as duas, Nordeste e Sudeste, e junta o
que cada uma tem, sem repetir o que está nas duas. O país inteiro (o Brasil
tem uns 2,1 GB) só é baixado quando nenhuma combinação de até três regiões
menores cobre a área, e o build avisa o tamanho antes do download. O resumo
avisa quando a área tem poucas ruas mapeadas.

**O cache.** As construções seguintes na mesma região reaproveitam o recorte
do cache por 30 dias, sem rede para as ruas, mas leem o arquivo inteiro de
novo a cada build. Um download que fica 60 segundos sem receber dados é
interrompido e retomado de onde parou no build seguinte. O cache não tem
trava, como o registro: não rode dois builds na mesma região ao mesmo tempo,
nem um `cache clear` durante um build. Veja [`cache`](#cache).

**Recusas e `--force`.** Sem `--force`, o build recusa, antes de baixar
qualquer coisa, um nome já registrado, uma área já coberta pelos dados
registrados ou um arquivo de destino que já existe em `~/.sobrevoo/data/`.
Com `--force`, os arquivos e registros de mesmo nome são substituídos. O
relevo é construído e registrado primeiro: se o mapa falhar depois, o relevo
continua registrado, e o erro diz isso.

### `cache`

```sh
sobrevoo cache list
sobrevoo cache clear --confirm
```

O cache (`~/.sobrevoo/cache/`) guarda o que o `geodata build` baixa e pode
reaproveitar numa construção seguinte — acima de tudo os recortes
`.osm.pbf` da Geofabrik, de centenas de MB cada. Ele fica separado dos
arquivos registrados: limpar um nunca mexe no outro, e nenhum registro
aponta para o cache.

- **`list`** mostra o que o cache guarda e o tamanho de cada item: os
  recortes, um download interrompido (que o próximo `build` retoma de onde
  parou), o índice de regiões e, se houver, respostas do Overpass gravadas
  por versões antigas do Sobrevoo, que o `build` não usa mais.
- **`clear`** apaga tudo o que o cache guarda. Sem `--confirm`, não apaga
  nada e diz quanto seria apagado; não há pergunta interativa.

```console
$ sobrevoo cache list
Cache: /home/voce/.sobrevoo/cache
OpenStreetMap extract: nordeste, 612.4 MiB
OpenStreetMap region index: Geofabrik, 2.1 MiB
Total: 614.5 MiB in 2 files
```

### `plan`

```sh
sobrevoo plan <trajeto.gpx> [--duration <s>] [--fps <n>] [--distance <nível>] [--tilt <nível>]
              [--simplification <nível>] [--smoothing <nível>] [--aspect <L:A>]
              [--export <plano.json>] [--overwrite]
```

Corresponde às etapas 1 e 2 do voo: trata o trajeto e calcula o plano de
câmera. Aceita as flags de câmera, duração, formato e tratamento. Sem
`--export`, só mostra o resumo; com `--export <plano.json>`, grava o plano
completo, em JSON (`--overwrite`, só junto com `--export`, substitui um
arquivo existente).

```console
$ sobrevoo plan pedalada.gpx --export plano.json
Duration: 34.0 s (automatic)
Frame rate: 30.0 fps
Aspect ratio: 9:16
Frames: 1020
Camera altitude: 1802.4 m - 8029.4 m
Camera distance: 2780.9 m - 9133.1 m
Time reference: clock
Smoothed spans: none
Plan written to plano.json
```

`Time reference` diz o que move o marcador: `clock`, os horários do GPX, ou
`distance`, a distância percorrida, quando o arquivo não tem horários
utilizáveis (o motivo vem entre parênteses). `Smoothed spans` lista os
trechos do vídeo em que o movimento da câmera precisou ser suavizado além do
normal — numa curva fechada, por exemplo.

O plano exportado é um JSON legível: os parâmetros usados e, para cada
quadro, o instante no vídeo e na atividade, a fase (abertura, acompanhamento
ou fechamento), a posição e a altitude da câmera, a direção e a inclinação
para onde ela aponta e a posição, a distância percorrida, a elevação e o
ganho acumulado do marcador.

### `render frame` e `render all`

```sh
sobrevoo render frame <plano.json> <recorte.zip> --number <n> --output <quadro.png> [flags] [--overwrite]
sobrevoo render all   <plano.json> <recorte.zip> --output <diretório> [flags] [--overwrite]
```

É a etapa 4 do voo: desenha quadros a partir de um plano e de um recorte
**feito desse mesmo plano**. Os dois aceitam `--resolution`, as flags de
aparência e de sobreposição e as de fotos (`--photos`, `--photo-mode`,
`--photo-duration` e `--photo-time-shift`, descritas em
[Fotos do trajeto](#fotos-do-trajeto)).

- **`render frame`** desenha um quadro só, o de número `--number`
  (obrigatória, de 0 ao total de quadros do vídeo menos 1), num PNG em
  `--output` (obrigatória). A numeração é a dos quadros do vídeo: sem fotos
  ou no modo `overlay`, ela é a mesma do plano; no modo `pause`, os quadros
  congelados das pausas também contam, e o vídeo tem mais quadros que o
  plano. O quadro sai idêntico ao de mesmo número no `render all` com as
  mesmas flags.
- **`render all`** desenha todos, como `frame_000000.png`,
  `frame_000001.png`, ..., no diretório `--output` (obrigatória; criado se
  não existir), com o progresso na tela.

```console
$ sobrevoo render frame plano.json recorte.zip --number 300 --output conferir.png
Frame 300 of 1020 drawn to conferir.png
Resolution: 1080x1920
Time: 00:00:01
Holes: map tiles missing: no, elevation without value: no
$ sobrevoo render all plano.json recorte.zip --output quadros/
Frames: 1020 requested, 1020 drawn, 0 kept (already in the destination)
Resolution: 1080x1920
Time: 00:23:41
Holes (in the frames drawn now): 87 with missing map tiles, 4 with elevation without value
Destination: quadros/ (frame_000000.png to frame_001019.png)
```

`Holes` conta os quadros com hachura de mapa ou xadrez de relevo.

O `render all` **retoma** de onde parou: interrompido com `Ctrl+C`, basta
repetir o mesmo comando, e só os quadros que faltam são desenhados. Cada
quadro carrega, dentro do próprio PNG, a identificação do plano, do recorte,
da resolução, da aparência e das sobreposições com que foi desenhado — o seu
**conjunto**. Um diretório com quadros de outro conjunto, ou com outras
imagens no lugar dos quadros, é recusado, para nunca misturar voos;
`--overwrite` redesenha todos os quadros e remove os que sobrarem de um voo
anterior mais longo.

### `video`

```sh
sobrevoo video <plano.json> <diretório-de-quadros> --output <voo.mp4> [--quality <nível>] [--overwrite]
```

É a etapa 5 do voo: junta os quadros num MP4 (H.264, sem áudio), na ordem e
na taxa de quadros do plano. `--output` é obrigatória e precisa terminar em
`.mp4`; aceita `--quality` e `--overwrite`.

```console
$ sobrevoo video plano.json quadros/ --output pedalada.mp4
Video written to pedalada.mp4
Frames: 1020
Duration: 00:00:34.000
Resolution: 1080x1920
Frame rate: 30 fps
Quality: medium
Size: 15.7 MiB
Encoder: ffmpeg 7.1 (libx264)
Time: 00:01:20
```

Antes de codificar, o `video` confere, nesta ordem, que o diretório tem
quadros do Sobrevoo, que eles foram desenhados a partir do plano informado,
que têm todos a mesma resolução, que são de um só conjunto, que estão todos
ali — numerados de 0 ao último, sem lacuna nem sobra — e que nenhum está
truncado; e diz exatamente o que falta ou destoa. Só depois confere o
destino e o `ffmpeg`. Não há retomada: uma montagem interrompida recomeça do
início.

O arquivo não leva data, caminho, nome de máquina nem outro dado do
ambiente: o mesmo plano, os mesmos quadros, a mesma qualidade e o mesmo
`ffmpeg` (o resumo diz qual) dão o mesmo vídeo, byte a byte.

## Códigos de saída

Cada erro tem um código de saída próprio, útil em scripts. O `fly` sai com o
mesmo código que o comando da etapa em que falhou, com uma única exceção: a
interrupção, que no `fly` tem código próprio (`51`).

| Código | Significado | Comandos |
|---|---|---|
| `0` | sucesso | todos |
| `1` | arquivo de trajeto vazio | `inspect`, `geodata check`, `plan`, `fly` |
| `2` | formato de trajeto não reconhecido, ou uso inválido da linha de comando (argumento ou flag obrigatória faltando, valor fora da lista aceita, `--output` sem `.mp4`, `--overwrite` sem `--export`) | todos |
| `3` | trajeto com pontos insuficientes, antes ou depois da limpeza | `inspect`, `geodata check`, `plan`, `fly` |
| `4` | falha não classificada (por exemplo, arquivo de trajeto inexistente ou ilegível) | todos |
| `5` | arquivo de dado geográfico não encontrado | `geodata register` |
| `6` | arquivo de dado geográfico ilegível | `geodata register` |
| `7` | formato de dado geográfico não suportado | `geodata register` |
| `8` | nome já em uso no registro | `geodata register`, `geodata build` |
| `9` | nome não registrado | `geodata remove`, e `--base-map`/`--elevation` |
| `10` | duração inválida | `plan`, `fly` |
| `11` | taxa de quadros inválida | `plan`, `fly` |
| `12` | duração curta demais para o trajeto | `plan`, `fly` |
| `13` | trajeto curto demais (menos de 50 m) | `plan`, `fly` |
| `14` | trajeto grande demais (mais de 2.000 km de extensão) | `plan`, `fly` |
| `15` | destino do plano já existe | `plan --export`, `fly --keep` |
| `16` | destino do plano inválido | `plan --export`, `fly --keep` |
| `17` | arquivo de plano inválido | `geodata slice`, `render`, `video` |
| `18` | arquivo de plano de uma versão não suportada (gere o plano de novo) | `geodata slice`, `render`, `video` |
| `19` | área não coberta pelos dados registrados | `geodata slice`, `fly` |
| `20` | recorte grande demais (mais de 1,5 GiB) | `geodata slice`, `fly` |
| `21` | conteúdo do dado geográfico ilegível | `geodata slice`, `geodata elevation`, `fly` |
| `22` | unidade de elevação não suportada | `geodata slice`, `geodata elevation`, `fly` |
| `23` | destino do recorte já existe | `geodata slice --export`, `fly --keep` |
| `24` | destino do recorte inválido | `geodata slice --export`, `fly --keep` |
| `25` | nenhum relevo registrado cobre a coordenada | `geodata elevation` |
| `26` | coordenada inválida | `geodata elevation` |
| `27` | arquivo de recorte inválido | `render` |
| `28` | arquivo de recorte de uma versão não suportada (gere o recorte de novo) | `render` |
| `29` | recorte feito de outro plano | `render` |
| `30` | recorte que não cobre o plano | `render` |
| `31` | mapa base com peças vetoriais | `render`, `fly` |
| `32` | recorte sem nenhum dado de elevação | `render`, `fly` |
| `33` | número de quadro fora do intervalo | `render frame` |
| `34` | resolução inválida | `render`, `fly` |
| `35` | destino dos quadros inválido | `render`, `fly` |
| `36` | destino do quadro já existe | `render frame` |
| `37` | diretório com quadros de outro conjunto | `render all`, `fly --keep` |
| `38` | desenho interrompido | `render` |
| `39` | proporção (`--aspect`) inválida | `plan`, `fly` |
| `40` | diretório de quadros inválido | `video` |
| `41` | quadros que faltam, sobram ou se repetem | `video` |
| `42` | quadros de resoluções diferentes, ou de dimensão ímpar | `video` |
| `43` | quadros de outro plano, ou de mais de um conjunto misturados | `video` |
| `44` | quadros sem a identificação do plano (desenhados por uma versão antiga: redesenhe com `render all --overwrite`) | `video` |
| `45` | quadro truncado | `video` |
| `46` | `ffmpeg` ou `libx264` indisponível | `video`, `fly` |
| `47` | destino do vídeo já existe | `video`, `fly` |
| `48` | destino do vídeo inválido | `video`, `fly` |
| `49` | montagem do vídeo interrompida | `video` |
| `50` | falha do `ffmpeg` durante a codificação | `video`, `fly` |
| `51` | voo interrompido | `fly` |
| `52` | cor mal formada | `render`, `fly` |
| `53` | espessura do traçado fora do intervalo | `render`, `fly` |
| `54` | raio do marcador fora do intervalo | `render`, `fly` |
| `55` | bloco de sobreposição desconhecido | `render`, `fly` |
| `56` | nome registrado como o outro tipo (um relevo pedido como mapa base, ou o contrário) | `--base-map`/`--elevation` |
| `57` | `geodata clear` sem `--confirm` | `geodata clear` |
| `58` | recorte guardado feito de outras fontes que as pedidas agora (uso interno do reaproveitamento) | `fly --keep` |
| `59` | pedido de construção inválido (estilo, `--only`, `--labels` ou `--imagery` desconhecido, `--imagery cbers` com `--style map` ou `--only elevation`, margem ou nuvem fora do intervalo, nome inutilizável, trajeto cruzando o meridiano de 180°, área acima de 100.000 km²) | `geodata build` |
| `60` | GDAL indisponível ou antigo demais | `geodata build` |
| `61` | falha ao baixar os dados abertos | `geodata build` |
| `62` | nenhuma cena de satélite cobre a área dentro da nuvem máxima | `geodata build` |
| `63` | área já coberta pelos dados registrados, ou arquivo de destino já existente (use `--force` para construir mesmo assim) | `geodata build` |
| `64` | construção interrompida | `geodata build` |
| `65` | falha durante a construção | `geodata build` |
| `66` | `cache clear` sem `--confirm` | `cache clear` |
| `67` | modo, duração ou correção de hora de foto inválidos | `--photo-mode`, `--photo-duration`, `--photo-time-shift` |
| `68` | fotos pedidas de um trajeto sem horários | `--photos` |
| `69` | caminho de fotos inexistente, ou arquivo apontado em formato não suportado (HEIC inclusive) | `--photos` |

## Desenvolvimento

```sh
make build      # compila o binário em ./bin/sobrevoo
make test       # roda a suíte de testes com cobertura
make lint       # go vet
make generate   # regenera os mocks (go.uber.org/mock)
```

O projeto segue arquitetura hexagonal, com as convenções de código e de
teste documentadas em [`CLAUDE.md`](CLAUDE.md) e definidas de forma
vinculante pela [constituição do projeto](.specify/memory/constitution.md).
O desenvolvimento de novas features usa o fluxo
[Spec Kit](https://github.com/github/spec-kit).

## Licença

[MIT](LICENSE)
