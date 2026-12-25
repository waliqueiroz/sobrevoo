# Pesquisa: Fotos no Trajeto

**Feature**: `020-track-photos` | **Data**: 2026-12-25

As decisões fechadas desta etapa (dois modos com `overlay` padrão, cartão e
pino como nos protótipos, sem linha ligando pino a cartão, agrupamento de
~25 m, fila de cartões, HEIC fora, sem `--photos` saída idêntica) foram
validadas com o usuário em 2026-12-25 sobre protótipos dos dois modos e
estão nas Clarifications da `spec.md`; o que segue é o desenho técnico que
as implementa sem duplicar nem contornar nenhuma regra existente
(Princípio IX). O caso real de referência é o trajeto de Itaquara/BA das
10:00:34 às 10:59:55 (America/Bahia) com 4 fotos sem GPS às 10:05:59,
10:36:09, 10:38:18 e 10:56:08 — as duas do meio a ~8 m uma da outra.

## 1. EXIF lido à mão, JPEG/PNG da biblioteca padrão, HEIC fora

**Decisão**: nenhuma dependência nova. O adapter `photofile` decodifica com
`image/jpeg` e `image/png` e lê o EXIF com um parser próprio, pequeno e
fechado sobre o que a funcionalidade usa: no JPEG, o segmento APP1
`Exif\0\0`; no PNG, o bloco `eXIf`; nos dois, o mesmo parser TIFF (dois
endians, IFD0, ponteiro para o ExifIFD `0x8769` e para o GPSIFD `0x8825`),
lendo só `Orientation` (`0x0112`), `DateTimeOriginal` (`0x9003`),
`OffsetTimeOriginal` (`0x9011`) e latitude/longitude GPS com suas
referências de hemisfério. Qualquer desvio do formato — offset fora do
arquivo, tipo inesperado, racional com denominador zero — degrada para
"sem aquele dado", nunca para erro nem para valor inventado: foto sem hora
utilizável é descartada com aviso (FR-006), foto com GPS ilegível é tratada
como foto sem GPS. HEIC/HEIF está fora de escopo: a biblioteca padrão não o
decodifica, e apontado explicitamente ele é recusado com a sugestão de
converter para JPEG (FR-002).

**Justificativa**: o subconjunto de EXIF necessário é minúsculo e estável
há décadas; parseá-lo à mão é algumas centenas de linhas testáveis byte a
byte, contra uma dependência nova inteira para ler quatro campos — e o
projeto já trata dependência nova como custo a justificar (a 018 não trouxe
nenhuma dependência Go nova). O parser é código do adapter, atrás da porta
`PhotoReader`: o núcleo nunca vê um byte de EXIF.

**Alternativas consideradas**: biblioteca de EXIF de terceiros — rejeitada:
dependência nova, superfície muito maior que o uso, e o comportamento de
degradação (o que fazer com EXIF torto) continuaria sendo decisão nossa.
Biblioteca de HEIC (cgo/libheif ou decoder puro) — rejeitada: dependência
pesada, em alguns casos com cgo, para um formato que o usuário converte com
um toque no celular; fica como etapa futura se a demanda aparecer.
`DateTime` (`0x0132`, hora de modificação) como reserva quando falta
`DateTimeOriginal` — rejeitado: é a hora em que o arquivo foi mexido pela
última vez, não a de tirar a foto; usá-la posicionaria a foto num instante
que ninguém afirmou, contra a regra de nunca inventar posição.

## 2. O adapter `photofile`: expansão, orientação, fuso, impressão digital

**Decisão**: `photofile.NewReader()` implementa `PhotoReader.Read(paths)`:
cada caminho é um arquivo (contribui consigo mesmo; formato não suportado é
`ErrPhotoPathInvalid`) ou uma pasta (contribui com os `.jpg`/`.jpeg`/`.png`
diretamente dentro dela, sem recursão e ignorando o resto em silêncio).
Caminho inexistente é `ErrPhotoPathInvalid` antes de ler qualquer foto. A
mesma foto apontada duas vezes entra uma vez (dedupe pelo caminho absoluto
resolvido); cópias em arquivos diferentes são fotos diferentes. Cada foto
volta com a imagem decodificada e **já endireitada** pela orientação EXIF
(as 8 orientações, espelhamentos incluídos), a hora como instante absoluto
— `OffsetTimeOriginal` quando presente; sem ele, a hora de parede
interpretada no fuso local da máquina, resolvido aqui no adapter —, o GPS
quando houver, e o SHA-256 dos bytes do arquivo como `ContentID`. Arquivo
que não decodifica volta marcado (`Image` nil), não como erro: quem decide
o descarte com aviso é `PlacePhotos`, no domínio.

**Justificativa**: tudo que é I/O, formato de arquivo e ambiente (inclusive
o fuso local) fica do lado de fora da fronteira hexagonal; o que cruza a
porta são valores — instante absoluto, coordenada, imagem em pé, hash. O
domínio posiciona e desenha sem saber que EXIF existe, e os testes do
núcleo montam `Photo` em memória. A imagem cruza como `image.Image`,
tipo puro da biblioteca padrão (Princípio II: função/tipo puro da stdlib
não é dependência externa); converter para um tipo próprio de pixels
custaria uma cópia em resolução cheia por foto sem ganho — o desenho
amostra a imagem com aritmética própria e determinística (item 8).

**Alternativas consideradas**: devolver os bytes crus e decodificar no
domínio — rejeitado: decode é formato de arquivo, mora no adapter, e o
domínio passaria a importar `image/jpeg`/`image/png` como conhecimento de
infra. Reduzir a foto ao tamanho do cartão já na leitura — rejeitado: a
resolução do quadro só é conhecida no desenho, reduzir antes seria perda
de qualidade decidida no lugar errado, e a regra da etapa é nenhuma
redução. Interpretar hora sem offset como UTC — rejeitado: foto de celular
sem offset é hora de parede local; como UTC ela cairia horas fora do
intervalo da atividade e seria descartada, que é o contrário do que o
usuário espera apontando a pasta do passeio. O preço — o resultado depender
do fuso da máquina só nesse caso — está documentado na spec, e a impressão
digital do conjunto inclui o instante resolvido, então conjuntos de fusos
diferentes nunca se confundem.

## 3. `ActivityStart` no plano, formato 3 → 4

**Decisão**: `CameraPlan` ganha `ActivityStart *time.Time`: o instante
absoluto do primeiro ponto da rota tratada — exatamente a origem da qual
`Route.TimeAt` mede o `ActivityElapsed` de cada quadro — quando a
referência é relógio, e `nil` quando é distância. O arquivo de plano sobe
para `format_version` 4 com `summary.activity_start` (RFC 3339, ou `null`),
sempre presente; plano de versão anterior é recusado pelo caminho existente
(`ErrPlanFormatVersionUnsupported`, código 18, pedindo regenerar).
`Validate` recusa relógio sem início e distância com início. `ID()` inclui
o instante, como a velocidade entrou na identidade na 014.

**Justificativa**: é a ponte mínima entre os dois relógios. O plano já
carrega, por quadro, quanto tempo de atividade decorreu; falta só de onde
esse tempo conta para a hora EXIF virar tempo decorrido
(`Elapsed = TakenAt − ActivityStart`). Guardar o instante no plano — em vez
de reler o GPX no desenho — mantém cada etapa autossuficiente: `render
frame`/`render all`/`video` trabalham do plano exportado, sem o trajeto na
mão, como hoje. A subida de versão segue o precedente exato da 014
(velocidade por quadro): campo novo sem valor implícito que se possa supor
para a ausência dele, plano antigo recusado em vez de lido como se o campo
simplesmente não existisse. Incluir na identidade é o que impede um
`fly --keep` de reaproveitar plano/recorte/quadros de um voo cujo relógio
começa em outro instante — com fotos, isso colocaria cada cartão no
instante errado em silêncio.

**Alternativas consideradas**: guardar o instante em cada quadro (hora
absoluta por quadro) — rejeitado: redundante com `ActivityElapsed` + um
início, e incharia o arquivo do plano à toa. Não subir a versão e tratar
`activity_start` ausente como "sem relógio" — rejeitado: um plano antigo de
trajeto com relógio seria lido como plano sem relógio, e `--photos` sobre
ele recusaria com a mensagem errada ("trajeto sem relógio" para um trajeto
com relógio), além de quebrar a regra de formato das etapas 009/014.
Recalcular o início a partir do GPX em cada comando — rejeitado: `render`
e `video` não recebem o GPX, e passariam a exigi-lo.

## 4. Linha do tempo de saída, não plano expandido

**Decisão**: o plano de câmera não muda por causa das fotos. Uma regra de
domínio nova, `PhotoTimeline`, mapeia cada quadro de saída para um quadro
do plano e para o estado do cartão nele (`CardState`: qual foto, alpha,
escala). No `overlay`, é um para um, com o alpha da curva de fade da janela
de cada cartão. No `pause`, são os quadros do plano em ordem, com
`round(duração × fps)` quadros inseridos depois do quadro do instante de
cada foto, repetindo esse quadro com o cartão em fade+escala. O desenho
ganha `Scene.RenderOutput` (quadro de saída); `Scene.Render` (quadro
do plano) fica intacto. `render frame --number` numera quadros de saída
quando há fotos.

**Justificativa**: expandir o plano — inserir quadros nele, renumerar,
recalcular resumo — contaminaria tudo que o plano significa: identidade,
área de interesse, recorte, reaproveitamento do `fly --keep`, e um plano
com pausa não serviria para o mesmo voo sem fotos. A linha do tempo é uma
função pura de (plano, fotos resolvidas, opções), testável sem desenhar um
pixel, e é a mesma que o `video` recalcula para saber a contagem esperada
(item 10). O modo `overlay` sair um-para-um é o que garante, por
construção, mesma duração e mesma contagem do voo sem fotos (SC-002).

**Alternativas consideradas**: plano expandido por modo — rejeitado pelo
acima. Congelar via repetição de arquivo na montagem do vídeo (o encoder
repete quadros) — rejeitado: o cartão muda durante a pausa (fade+escala) e
o pino acende, então os quadros da pausa são quadros desenhados de verdade,
não repetições do mesmo arquivo; e `render all` precisa materializá-los
para o `video` juntar. Calcular o estado do cartão dentro do desenho a
partir do índice do plano — rejeitado: no `pause` vários quadros de saída
dividem o mesmo quadro do plano com estados diferentes; o estado pertence
ao quadro de saída, e é a linha do tempo que o nomeia.

## 5. Posicionar a foto: instante, ponto e parada longa

**Decisão**: o tempo decorrido da foto é `TakenAt − ActivityStart`; fora de
`[0, total]` — total sendo o maior `ActivityElapsed` do plano — a foto é
descartada com aviso (extremos incluídos). O instante do cartão é o quadro
fracionário da fase de acompanhamento cujo `ActivityElapsed` é esse tempo
decorrido, interpolado linearmente entre quadros vizinhos; abertura e
fechamento ficam de fora da interpolação, porque neles o
`ActivityElapsed` está parado nos extremos e não marca instante nenhum. O
ponto do pino, sem GPS, é a posição do marcador interpolada no mesmo
trecho; com GPS, é a coordenada da foto, julgada por ninguém — mesmo fora
do traçado ou do recorte, o pino aparece quando o ponto estiver no quadro
(a altura do terreno naquele ponto vem do mesmo `groundAt` do traçado, que
já resolve ponto fora da grade pela superfície mais próxima).

**Justificativa**: reusar `ActivityElapsed` como a régua comum é o que faz
a foto cair onde o marcador estava **no vídeo**, inclusive com a compressão
de paradas longas: foto tirada durante uma parada cai no trecho comprimido
dela, com o marcador parado no lugar da parada, sem regra especial — a
interpolação sobre os quadros já carrega a compressão, porque é dos quadros
que ela lê. Interpolar sobre a fase de acompanhamento evita o cartão de
uma foto do primeiro instante nascer no meio da abertura, com a câmera
ainda longe: ele nasce no primeiro quadro de acompanhamento, deslocado para
caber inteiro se preciso (item 7).

**Alternativas consideradas**: posicionar pela distância (converter a hora
em distância pela rota e procurar o quadro dessa distância) — rejeitado:
exigiria a rota no desenho, que só tem o plano; e a régua do vídeo é o
tempo decorrido, não a distância — durante uma parada, a distância não
anda e a hora sim. Projetar o GPS da foto no traçado (ponto mais próximo)
— rejeitado: a foto foi tirada onde o GPS diz; projetar moveria o pino
para um lugar onde ninguém esteve, e foto de mirante fora da trilha é caso
real, não erro.

## 6. Agrupamento de ~25 m por líder, não por encadeamento

**Decisão**: `GroupPhotoPins` percorre as fotos em ordem de hora e junta cada
uma ao primeiro grupo cujo **primeiro** ponto esteja a menos de 25 m
(haversine existente); se nenhum, ela abre um grupo. O pino do grupo fica
na média dos pontos dos membros e mostra o contador quando há mais de uma.
Cada foto mantém instante e cartão próprios; o grupo acende âmbar enquanto
o cartão de qualquer membro estiver na tela.

**Justificativa**: 25 m é a escala do protótipo e do caso real (fotos a
~8 m viram um pino com contador 2; fotos de pontos distintos do passeio
ficam separadas). Agrupar pelo líder, e não por "perto de qualquer membro",
impede o encadeamento: uma fileira de fotos a 20 m uma da outra ao longo de
200 m não vira um pino só — cada grupo cobre no máximo ~50 m de diâmetro.
É determinístico (ordem de hora, desempate por nome) e explicável ao
usuário numa frase.

**Alternativas consideradas**: agrupamento por proximidade na tela (pixels)
— rejeitado: o pino mudaria de grupo conforme a câmera se move, piscando
entre um e dois pinos durante o voo; agrupar é fato do terreno, não da
câmera. Raio maior/menor ou ajustável por flag — rejeitado nesta etapa: 25 m
veio do protótipo validado, e flag nova sem demanda é superfície à toa.
Grade fixa de células — rejeitado: dois pontos a 2 m podem cair em células
vizinhas e não agrupar, que é o caso que o agrupamento existe para cobrir.

## 7. Fila de cartões no `overlay`, pausas sequenciais no `pause`

**Decisão**: no `overlay`, as janelas dos cartões são calculadas em ordem
de hora: janela ideal centrada no instante da foto, deslocada para caber em
`[0, duração do vídeo]` quando couber; se ela começaria antes do fim da
janela anterior já colocada, ela começa nesse fim, com a duração inteira —
atrasada, nunca sobreposta nem encurtada. Se a fila empurrar o fim para
além do vídeo, o cartão é cortado pelo último quadro: o `overlay` nunca
alonga o vídeo. No `pause` não há fila a resolver: cada foto insere a sua
pausa inteira depois do quadro do seu instante, e fotos no mesmo instante
inserem em sequência — o alongamento é exatamente a soma das pausas.

**Justificativa**: é o comportamento validado no protótipo e o único que
preserva as duas promessas de cada modo: no `overlay`, duração intacta e
nenhum cartão pela metade por atropelamento (o atraso é o preço, aceito e
documentado na spec); no `pause`, cada foto inteira, custe o tempo que
custar. No caso real, as fotos das 10:36:09 e 10:38:18 estão a ~2 minutos
de atividade uma da outra — no vídeo comprimido elas caem perto o bastante
para a fila ser exercitada de verdade, que foi para isso que o caso foi
escolhido.

**Alternativas consideradas**: sobrepor cartões com transparência —
rejeitado no protótipo: ilegível. Encurtar os dois para caberem —
rejeitado: duração do cartão é escolha do usuário (`--photo-duration`), não
variável de ajuste. Alongar o `overlay` no fim para a fila caber —
rejeitado: quebra a promessa central do modo padrão (mesma duração do voo
sem fotos, SC-002); quem quer garantia de foto inteira tem o `pause`.

## 8. Desenho do cartão e do pino sobre o que já existe

**Decisão**: pinos e cartão são desenhados no domínio
(`frame_photo.go`), depois do terreno, na ordem traçado → pinos →
marcador → sobreposição de tela → faixa em gradiente → cartão. O pino é
projetado pela mesma câmera do quadro, com a ponta no ponto do terreno
(mesma elevação e mesmo lift do traçado), tamanho constante na tela
(diâmetro de 36 px em 540 de largura, escalando com a largura; destaque
âmbar a 1,35×), pictograma de câmera desenhado com as primitivas do
desenho existente, contador com a fonte vetorial já embutida, e oclusão
pelo mesmo teste `overlay.visible` sobre o depth buffer que esconde
traçado e marcador atrás do terreno; ponto fora do quadro ou atrás da
câmera simplesmente não desenha. O cartão tem 72% da largura, altura pela
proporção da foto com piso de proporção 0,95 (vertical corta em *cover*
para quase quadrado) e teto de 62% da altura do quadro (horizontal encolhe
inteira para caber, nunca corta), cantos arredondados, borda branca,
sombra por camadas de alpha, ancorado embaixo e centrado; a foto é
amostrada com bilinear de aritmética fixa. O perfil de elevação recebe um
alpha multiplicado por `1 − alpha do cartão`, sobre uma faixa escura em
gradiente cuja força segue o mesmo alpha. Sem linha ligando pino a cartão.

**Justificativa**: reusar projeção, depth buffer, fonte e ordem de desenho
existentes é o que mantém o pino honesto (escondido atrás do morro como o
traçado é) e o quadro determinístico: terreno em goroutines como hoje,
pinos/cartão em série depois, amostragem com aritmética fixa — mesmo
quadro, byte a byte, em qualquer máquina. O perfil desvanecendo na
proporção do cartão resolve a briga pelo canto inferior sem mover bloco
nenhum da sobreposição, como no protótipo.

**Alternativas consideradas**: pino de tamanho no terreno (escala com a
distância) — rejeitado no protótipo: de longe some, de perto vira um
outdoor; tamanho de tela constante é o comportamento de mapa. Cartão
ancorado no pino (balão sobre o ponto) — rejeitado no protótipo: o cartão
grande sobre o terreno esconde justamente o lugar da foto, e a linha de
ligação foi rejeitada junto. Desenhar a foto com `image/draw` e
`golang.org/x/image/draw` — rejeitado: o `FrameImage` do domínio é RGB cru
sem alpha, e a amostragem própria é pequena, determinística e sem
dependência nova; `x/image` já está no projeto pela fonte, mas o
redimensionador dele não é a aritmética fixa que a identidade byte a byte
pede aqui.

## 9. Identidade do conjunto com fotos, `RenderVersion` intacta

**Decisão**: `RenderVersion` **não sobe**: os pixels de um quadro sem fotos
são idênticos aos de hoje, e subir a versão invalidaria todos os conjuntos
guardados à toa — o contrário da promessa da etapa. Quem separa conjuntos
com fotos é a impressão digital (`PhotoSet.Fingerprint`: modo, duração e, por
foto utilizável, conteúdo, instante resolvido e ponto), que entra no hash
do `FrameSetID` **só quando há fotos**: sem fotos, o hash é calculado
exatamente como hoje, campo nenhum a mais, e um diretório de antes continua
reconhecido e reaproveitável. Com fotos, qualquer diferença de foto, modo
ou duração é outro conjunto, e a regra de conflito/`--overwrite` de hoje
vale sem mudança.

**Justificativa**: `RenderVersion` versiona **como um quadro é desenhado**;
esta etapa não muda o desenho de quadro nenhum que já existia — acrescenta
um desenho novo, atrás de uma flag, cujos insumos (as fotos) são
exatamente o que a impressão digital captura, como a aparência e a
sobreposição já são capturadas pelas impressões delas. É a mesma disciplina
do `RenderTuning.Fingerprint`: o que muda o pixel entra na identidade; o
que não muda, não entra — e foto descartada não muda pixel nenhum, por
isso só as utilizáveis entram na impressão.

**Alternativas consideradas**: subir `RenderVersion` para 7 — rejeitado
pelo acima: puniria quem não usa fotos com redesenho total, sem nenhum
pixel diferente. Incluir os caminhos das fotos na impressão — rejeitado:
mover a pasta não muda o vídeo; o conteúdo, o instante resolvido e o ponto
são o que muda o pixel. Incluir também as fotos descartadas — rejeitado:
descartada não aparece em quadro nenhum; incluí-la faria apagar uma foto
ruim da pasta invalidar o conjunto inteiro à toa.

## 10. `VideoRequest.FrameCount` e a conferência da sequência

> **Substituído na revisão do PR #6**: o `video` reler/decodificar as
> fotos só para contar quadros — e quebrar a contagem se as flags fossem
> esquecidas — foi trocado pela contagem gravada na marca de cada quadro
> (`FrameMark.FrameCount`, chunk `frames=` do PNG). `VideoRequest` não
> tem `FrameCount` nem fotos, o `video` não tem flags de foto, e
> `FrameDirectory.Verify(plan)` devolve a contagem lida da marca (quadros
> antigos sem contagem valem pela do plano; conjunto cortado no fim,
> misturado ou com contagens discordantes continua recusado). O texto
> abaixo é o desenho original, mantido como registro.

**Decisão**: `VideoRequest` ganha `FrameCount int` (zero = quadros do
plano, o comportamento de hoje) e `Photos PhotoConfig`. A contagem
esperada da sequência é: a das fotos, quando pedidas no comando `video`
(recalculada pela mesma linha do tempo, com os mesmos avisos e a mesma
recusa sem relógio); senão `FrameCount`, quando positivo — é assim que o
`fly` passa a contagem que o desenho já calculou, sem reler foto nenhuma;
senão os quadros do plano. Os dois pedidos juntos só são aceitos quando
concordam. `FrameDirectory.Verify` passa a receber a contagem esperada em
vez de presumir `len(plan.Frames)`, e o `EncodeJob` e o resumo usam a mesma
contagem.

**Justificativa**: a conferência da sequência existe para garantir que os
quadros no diretório são os do voo pedido; com o modo `pause`, "os do voo"
são mais que os do plano, e a contagem certa tem de vir de algum lugar
explícito — ou recalculada das mesmas fotos, ou declarada por quem desenhou.
Zero como "quadros do plano" mantém todo chamador atual correto sem tocar
nele. Recusar contagem divergente com os sentinelas de hoje é o que faz
`video` sem as flags sobre quadros do `pause` (e vice-versa) falhar com a
mensagem de sequência divergente, em vez de montar um vídeo cortado.

**Alternativas consideradas**: o `video` aceitar qualquer contagem que o
diretório tiver — rejeitado: é exatamente a conferência que impede montar
vídeo de sequência incompleta ou de outro voo. Guardar a contagem num
arquivo ao lado dos quadros — rejeitado: estado novo para sincronizar,
quando a contagem é função pura de (plano, fotos, opções) e pode ser
recalculada ou declarada. O `fly` reler as fotos na etapa de vídeo para
recalcular — rejeitado: leitura e avisos duplicados; o resumo do desenho já
carrega a contagem de saída.

## 11. Onde cada regra vive (Princípio IX)

**Decisão**: regra de negócio toda no domínio — validação das opções
(`PhotoConfig.Validate`, `ParsePhotoMode`), posicionamento e descarte
(`PlacePhotos`), agrupamento (`GroupPhotoPins`), fila e linha do tempo
(`PhotoTimeline`), impressão digital (`PhotoSet.Fingerprint`) e desenho
(`frame_photo.go`, `NewSceneWithPhotos`/`RenderPhotoFrame`). Os
serviços só orquestram, na ordem recusar → ler → resolver → desenhar/juntar,
e nenhum serviço novo nasce: `FrameService` e `VideoService` ganham a porta
ao final do construtor, `FlightService` só repassa opções e contagem. A CLI
só traduz flags (helper compartilhado `photos.go`, como `appearance.go` e
`overlay.go` já fazem), avisos e códigos de saída. O adapter `photofile`
só lê arquivo, EXIF e fuso.

**Justificativa**: é a organização que a constituição manda e que as etapas
anteriores já seguem; em particular, a linha do tempo e o posicionamento
serem funções puras do domínio é o que permite testar fila, agrupamento,
pausa e descarte sem disco, sem desenho e sem vídeo — e o que garante que
`fly`, `render` e `video` concordam sobre onde cada foto entra, porque os
três chamam a mesma regra.

## 12. Offline, sem dependência nova, sem emenda

**Decisão**: nenhuma emenda constitucional. As fotos são arquivos locais
apontados pelo usuário, lidos offline com a biblioteca padrão; nenhum
comando acessa a rede, nenhum dado de região nenhuma vem embutido, nenhuma
dependência Go nova entra, e nenhum binário externo é exigido. A exceção de
rede dos Princípios IV/V (emenda 1.4.0) continua sendo só o `geodata build`
da etapa 018, intocada por esta etapa.

**Justificativa**: diferente da 018, aqui não há fronteira nova a cruzar —
é o mesmo estatuto do arquivo GPX do trajeto: dado do usuário, lido do
disco, processado localmente. Registrar isso explicitamente no plano é o
que a Verificação da Constituição pede, e é o que impede uma etapa futura
de ler esta como licença para buscar foto em serviço de nuvem: biblioteca
de fotos sincronizada está fora de escopo, e trazê-la exigiria a discussão
constitucional que esta etapa não precisou ter.
