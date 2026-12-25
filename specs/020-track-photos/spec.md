# Especificação de Funcionalidade: Fotos no Trajeto

**Branch da Funcionalidade**: `020-track-photos`

**Criado em**: 2026-12-25

**Status**: Implementada; protótipos dos dois modos validados com o usuário em 2026-12-25, testes verdes e validação ao vivo com o caso real de Itaquara (4 fotos, 3 pinos) no mesmo dia

**Entrada**: Descrição do usuário: "Vigésima etapa do Sobrevoo. Até aqui o vídeo mostra o voo sobre o trajeto, mas não as fotos que o usuário tirou durante o passeio — que são, para quem pedala ou caminha, metade da lembrança. Esta etapa deixa o usuário apontar fotos tiradas ao longo do trajeto e vê-las entrar no vídeo, no estilo do Relive: um ícone de câmera marca no traçado o ponto de cada foto durante o voo inteiro, e no instante em que a foto foi tirada ela aparece num cartão sobre o voo. No modo padrão (`overlay`) o voo não para: o cartão surge, fica cerca de um segundo e meio e some enquanto a câmera segue. No modo `pause`, o voo congela no instante da foto pelo tempo do cartão e depois continua, e o vídeo fica mais longo por esse tempo. A foto é posicionada pelo que ela mesma carrega: a hora em que foi tirada (EXIF), cruzada com o relógio do trajeto GPS, e a coordenada GPS da foto quando ela tem uma. Foto que não dá para posicionar com honestidade — sem hora utilizável, ou tirada fora do intervalo da atividade — é descartada com aviso, nunca colocada num lugar inventado. Sem fotos pedidas, a saída é idêntica à de hoje, pixel a pixel: nenhuma qualidade é reduzida para abrir espaço para a funcionalidade. Tudo continua offline, sem nenhuma dependência nova e sem emenda constitucional: as fotos são arquivos locais do usuário, lidos com a biblioteca padrão. Fora de escopo: fotos HEIC (a biblioteca padrão não as decodifica e uma dependência pesada não se justifica), vídeo ou áudio do passeio, legenda ou texto sobre a foto, edição da foto além de endireitá-la pela orientação EXIF, linha ligando o ícone ao cartão (rejeitada no protótipo), e qualquer mudança no plano de câmera, no recorte, no terreno ou no traçado."

## Clarifications

### Session 2026-12-25 (protótipos validados com o usuário)

- Q: Como as fotos entram — o voo para ou não? → A: Os dois modos
  existem, e o padrão é **não parar** (`--photo-mode overlay`): o cartão
  aparece sobre o voo em movimento por ~1,6 s, centrado no instante da
  foto, com fade de entrada e saída de ~0,25 s. O modo `pause` congela o
  voo no instante da foto por ~2 s por foto, com o cartão entrando e
  saindo em fade+escala de ~0,3 s; o vídeo final fica mais longo pela soma
  das pausas. `--photo-duration` ajusta a duração do cartão no `overlay`
  e a da pausa no `pause`; os padrões são os dos protótipos validados.
- Q: Como a ferramenta sabe onde e quando cada foto foi tirada? → A: Pela
  hora EXIF da foto (`DateTimeOriginal`, com `OffsetTimeOriginal` quando
  houver), cruzada com o relógio do trajeto: o plano de câmera passa a
  guardar o instante absoluto do primeiro ponto da atividade
  (`ActivityStart`), e o tempo decorrido da foto é a diferença entre a
  hora dela e esse instante. Sem GPS na foto, o pino fica onde o marcador
  da atividade estava naquele tempo decorrido. Com GPS na foto, o pino
  fica na coordenada da foto — o instante do cartão continua vindo da
  hora. Foto fora do intervalo da atividade, ou sem hora EXIF utilizável,
  é descartada com aviso nomeando o arquivo: posição nunca é inventada.
- Q: E se a foto não traz o fuso horário (`OffsetTimeOriginal` ausente)?
  → A: Com `OffsetTimeOriginal` utilizável, ele manda, em qualquer
  máquina. Sem ele, vale o carimbo GPS da foto
  (`GPSDateStamp`/`GPSTimeStamp`), que o EXIF grava em UTC e portanto não
  depende do fuso da máquina — inclusive quando falta o
  `DateTimeOriginal`. Sem offset e sem carimbo GPS utilizável, a hora de
  parede é interpretada no fuso local da máquina, onde o usuário
  normalmente está ao montar o vídeo do próprio passeio. E um relógio de
  câmera simplesmente fora da hora (viagem sem acertar, horário de verão)
  se corrige com `--photo-time-shift` (FR-003).
- Q: Quais formatos de foto são aceitos? → A: JPEG e PNG, decodificados
  pela biblioteca padrão, com a orientação EXIF aplicada (foto vertical
  de celular aparece em pé). HEIC está fora de escopo: a biblioteca padrão
  não o decodifica e nenhuma dependência nova se justifica por ele nesta
  etapa — arquivo HEIC apontado explicitamente é recusado com mensagem
  que sugere converter para JPEG. Nenhuma dependência nova entra: o EXIF
  é lido à mão dos segmentos do próprio arquivo.
- Q: Como o cartão se parece e onde fica? → A: Como no protótipo: ~72%
  da largura do quadro, altura com teto, cantos arredondados, borda
  branca e sombra, ancorado embaixo e centrado na horizontal. Foto
  vertical é cortada em *cover* para um cartão quase quadrado (não vira
  uma torre que cobre o voo); foto horizontal entra inteira. Atrás do
  cartão, o perfil de elevação desvanece sobre uma faixa escura em
  gradiente, para os dois não brigarem pelo mesmo canto do quadro.
- Q: E quando duas fotos foram tiradas quase juntas? → A: No tempo, os
  cartões fazem fila: o seguinte entra logo depois que o anterior sai,
  mesmo que isso o atrase em relação ao instante real da foto — atraso
  aceito e documentado, em vez de cartões sobrepostos ou cortados. No
  espaço, pontos de foto a menos de ~25 m um do outro viram um ícone só,
  com um contador de quantas fotos há ali. O caso real que motivou as
  duas regras: fotos a ~2 minutos uma da outra e ~8 m de distância.
- Q: Como o ponto da foto é marcado no traçado? → A: Um pino permanente:
  círculo branco com pictograma de câmera e uma ponta no ponto do
  terreno, de tamanho constante na tela (~36 px num quadro de 540×960,
  escalando com a resolução), visível o voo inteiro, escondido quando sai
  do quadro, fica atrás da câmera ou atrás do terreno. Enquanto o cartão
  daquela foto está na tela, o pino dela cresce e fica âmbar. **Sem linha
  ligando o ícone ao cartão** — o usuário rejeitou a linha no protótipo.
- Q: Em quais comandos as fotos entram? → A: `--photos <dir-ou-arquivo>`
  (repetível) em `fly`, `render frame` e `render all`, onde as fotos são
  desenhadas, com `--photo-mode` e `--photo-duration` acompanhando. O
  `video`, que só junta quadros já desenhados, não tem flags de foto:
  cada quadro desenhado carrega na sua marca quantos quadros o conjunto
  tem, e é dessa contagem — não de reler e decodificar as fotos — que a
  conferência da sequência espera o número certo, inclusive o alongado
  do modo `pause`. (Decisão da revisão do PR: reler as fotos só para
  contar era custo e uma forma de esquecer as flags e quebrar a
  contagem; a marca mantém as garantias — conjunto misturado ou cortado
  no fim continua recusado.)
- Q: O que acontece com um plano de câmera de antes desta etapa, e com um
  trajeto sem relógio? → A: O plano passa a guardar `ActivityStart`, então
  o formato do arquivo de plano sobe de versão (3 → 4) e um plano antigo é
  recusado pedindo para ser gerado de novo, como na etapa 014. Fotos
  exigem referência de relógio: plano sem `ActivityStart` (marcador
  avançando por distância) com `--photos` é recusado com mensagem clara,
  antes de desenhar qualquer quadro — sem relógio não há instante de foto
  que se possa afirmar.
- Q: Sem `--photos`, muda alguma coisa? → A: Nada. Os pixels de um quadro
  sem fotos são idênticos aos de hoje, a versão do desenho
  (`RenderVersion`) não sobe, e um diretório de quadros de antes continua
  reaproveitável. Com fotos, a identidade do conjunto de quadros inclui a
  impressão digital das fotos e da configuração delas, para quadros com e
  sem fotos nunca se misturarem no mesmo vídeo. Nenhuma redução de
  qualidade é aceitável em troca da funcionalidade, em nenhum dos dois
  casos.
- Q: Isso mexe no funcionamento offline ou na constituição? → A: Não. As
  fotos são arquivos locais que o usuário aponta; nenhum comando acessa a
  rede, nenhum dado vem embutido, nenhuma dependência nova entra e nenhuma
  emenda constitucional é necessária. A exceção de rede da etapa 018
  continua sendo só o `geodata build`.

## Cenários de Usuário e Testes *(obrigatório)*

### História de Usuário 1 - Ver as fotos do passeio sobre o voo, sem o voo parar (Prioridade: P1)

Como usuário do Sobrevoo, tirei fotos durante o passeio e quero vê-las no
vídeo do voo: quando a câmera passar pelo ponto onde tirei cada foto, ela
aparece num cartão sobre o voo por um instante e some, sem o voo parar —
e durante o vídeo inteiro um ícone de câmera no traçado mostra onde cada
foto foi tirada, para eu saber o que vem pela frente e reconhecer o lugar
quando o cartão abrir. Quero apontar a pasta das fotos e pronto: a
ferramenta descobre sozinha, pela hora de cada foto, onde ela entra.

**Por que esta prioridade**: é o valor central da etapa e o modo que o
usuário escolheu como padrão no protótipo. Sozinha, já entrega o vídeo
estilo Relive completo: ícones no traçado e cartões no instante certo.

**Teste Independente**: pode ser totalmente testado com um trajeto com
relógio e uma pasta com fotos JPEG cuja hora EXIF cai dentro da atividade:
rodar `fly --photos <pasta>` e conferir que cada cartão aparece centrado
no instante da sua foto, que os ícones estão no traçado o voo inteiro, e
que a duração do vídeo é a mesma de sem fotos.

**Cenários de Aceitação**:

1. **Dado** um trajeto com relógio e fotos JPEG com hora EXIF dentro do
   intervalo da atividade, **Quando** o usuário roda
   `fly <trajeto> --photos <pasta> --output voo.mp4`, **Então** cada foto
   aparece num cartão ancorado embaixo do quadro, centrado no instante em
   que foi tirada, visível por ~1,6 s com fade de entrada e saída, e o
   voo não para nem muda de duração.
2. **Dado** o mesmo voo, **Quando** o usuário observa qualquer quadro,
   **Então** cada ponto de foto visível no quadro traz um pino circular
   branco com pictograma de câmera e ponta no terreno, de tamanho
   constante na tela; o pino some quando o ponto sai do quadro, fica
   atrás da câmera ou é escondido pelo terreno.
3. **Dado** o cartão de uma foto na tela, **Quando** o usuário olha o
   traçado, **Então** o pino daquela foto está maior e âmbar, e volta ao
   normal quando o cartão sai. Nenhuma linha liga o pino ao cartão.
4. **Dado** uma foto vertical de celular (orientação EXIF de retrato),
   **Quando** o cartão dela aparece, **Então** a foto está em pé e
   cortada em *cover* para um cartão quase quadrado; uma foto horizontal
   aparece inteira, sem corte.
5. **Dado** o cartão na tela sobre um quadro com perfil de elevação,
   **Quando** o usuário olha o canto inferior, **Então** o perfil
   desvaneceu atrás do cartão sobre uma faixa escura em gradiente, e
   volta quando o cartão sai; os blocos numéricos não são afetados.
6. **Dado** `--photos` apontando um arquivo só, vários arquivos, uma pasta
   ou uma mistura repetindo a flag, **Quando** o comando roda, **Então**
   todas as fotos JPEG/PNG apontadas são consideradas, na ordem da hora
   em que foram tiradas, qualquer que seja a ordem em que foram passadas.
7. **Dado** o mesmo voo desenhado com `render all --photos <pasta>` e
   depois juntado com `video` (sem flags de foto), **Quando** o usuário roda
   os dois comandos, **Então** o vídeo sai igual ao do `fly` com as
   mesmas fotos; e `render frame --photos <pasta> --number <n>` desenha o
   quadro de saída `n`, com o cartão que estiver na tela nele.

---

### História de Usuário 2 - Pausar o voo em cada foto (Prioridade: P2)

Como usuário do Sobrevoo, às vezes a foto merece mais que um relance:
quero que o voo congele no instante de cada foto, o cartão entre com
calma, fique tempo bastante para olhar, e o voo continue de onde parou —
aceitando que o vídeo final fique mais longo pela soma dessas pausas.
Quero também poder ajustar quanto tempo cada cartão fica, nos dois modos.

**Por que esta prioridade**: é o segundo modo validado no protótipo e o
que muda a linha do tempo do vídeo (quadros a mais), então vem depois do
modo padrão, reusando o mesmo posicionamento, o mesmo cartão e os mesmos
pinos da História 1.

**Teste Independente**: pode ser totalmente testado rodando o mesmo voo
da História 1 com `--photo-mode pause` e conferindo que o vídeo tem, a
mais, ~2 s por foto, que durante cada pausa a câmera e o marcador estão
congelados no instante da foto, e que o voo retoma exatamente de onde
parou.

**Cenários de Aceitação**:

1. **Dado** um trajeto com relógio e fotos dentro da atividade, **Quando**
   o usuário roda `fly --photos <pasta> --photo-mode pause`, **Então** o
   voo congela no instante de cada foto por ~2 s, com o cartão entrando e
   saindo em fade+escala, e o vídeo final é mais longo que o sem fotos
   pela soma das pausas.
2. **Dado** uma pausa em andamento, **Quando** o usuário observa a
   sequência de quadros, **Então** câmera, marcador, traçado e blocos de
   sobreposição estão parados no instante da foto, o pino dela está
   âmbar e maior, e ao fim da pausa o voo continua do quadro seguinte ao
   do instante da foto, sem salto nem repetição além da pausa.
3. **Dado** `--photo-duration` diferente do padrão, **Quando** o usuário
   roda em qualquer um dos modos, **Então** o cartão fica o tempo pedido
   (no `overlay`, sobre o voo em movimento; no `pause`, é a duração da
   pausa e do alongamento do vídeo).
4. **Dado** quadros desenhados com `render all --photos <pasta>
   --photo-mode pause`, **Quando** o usuário os junta com `video` (sem
   flags de foto), **Então** a conferência da sequência espera a
   contagem alongada que os quadros carregam na marca e o vídeo sai
   completo; um conjunto cortado no fim, misturado ou com contagens
   discordantes é recusado, como qualquer sequência que não é a do
   plano.
5. **Dado** duas fotos tiradas quase juntas, **Quando** o voo roda no
   modo `pause`, **Então** cada uma ganha a sua pausa inteira, em ordem,
   mesmo que as duas caiam no mesmo instante do voo — nenhuma foto é
   pulada nem encurtada por causa da vizinha.

---

### História de Usuário 3 - Nunca posicionar uma foto no lugar errado (Prioridade: P3)

Como usuário do Sobrevoo, minha pasta de fotos tem de tudo: foto de outro
dia, captura de tela sem EXIF, foto com GPS e foto sem. Quero que a
ferramenta use o que dá para afirmar — hora e, quando houver, coordenada
— e descarte com aviso o que não dá, em vez de enfiar uma foto no ponto
errado do vídeo ou falhar o comando inteiro por causa de uma foto ruim. E
quero que um voo sem fotos continue exatamente como sempre foi.

**Por que esta prioridade**: é a rede de confiança das Histórias 1 e 2 —
sem ela, uma foto fora do passeio apareceria no meio do voo e o usuário
não saberia por quê. Vem depois porque só há o que descartar, agrupar e
avisar depois que as fotos entram.

**Teste Independente**: pode ser totalmente testado com uma pasta mista
(foto dentro da atividade, foto de outro dia, foto sem hora EXIF, foto com
GPS, duas fotos a poucos metros) e conferindo os avisos, os descartes, o
pino agrupado com contador e o sucesso do comando; e, separadamente,
desenhando o mesmo quadro com e sem a etapa e conferindo pixels idênticos
sem `--photos`.

**Cenários de Aceitação**:

1. **Dado** uma foto com hora EXIF fora do intervalo da atividade,
   **Quando** o comando roda, **Então** a foto é descartada, um aviso
   nomeia o arquivo e o motivo, e o comando termina em sucesso com as
   demais fotos.
2. **Dado** uma foto sem hora EXIF utilizável (sem `DateTimeOriginal`, ou
   com um valor ilegível), **Quando** o comando roda, **Então** ela é
   descartada com aviso — a posição dela nunca é inventada a partir do
   nome do arquivo, da data do arquivo ou de qualquer outra pista.
3. **Dado** uma foto com coordenada GPS no EXIF, **Quando** o voo roda,
   **Então** o pino dela fica na coordenada da foto, mesmo que ela esteja
   fora do traçado; sem GPS, o pino fica onde o marcador estava no
   instante da foto.
4. **Dado** duas fotos cujos pontos estão a menos de ~25 m um do outro,
   **Quando** o voo roda, **Então** há um pino só naquele lugar, com um
   contador mostrando quantas fotos ele representa, e ele fica âmbar
   enquanto o cartão de qualquer uma delas estiver na tela.
5. **Dado** duas fotos tiradas tão juntas que os cartões se sobreporiam no
   modo `overlay`, **Quando** o voo roda, **Então** o segundo cartão
   entra logo depois que o primeiro sai, inteiro, atrasado em relação ao
   instante da foto — nunca sobreposto nem cortado pela metade.
6. **Dado** um plano sem referência de relógio (trajeto sem horários
   utilizáveis), **Quando** o usuário pede `--photos`, **Então** o
   comando recusa antes de desenhar qualquer quadro, dizendo que fotos
   exigem um trajeto com relógio.
7. **Dado** nenhum `--photos`, **Quando** o usuário roda qualquer comando
   de desenho ou o `fly`, **Então** a saída é idêntica à de antes desta
   etapa, pixel a pixel, e quadros desenhados antes continuam
   reaproveitáveis; com fotos, quadros de um conjunto sem fotos (ou com
   outras fotos, outro modo ou outra duração) nunca são reaproveitados em
   silêncio no lugar dos pedidos.

### Casos Extremos

- O que acontece com uma foto tirada exatamente no primeiro ou no último
  instante da atividade? Ela entra: o intervalo é fechado nos dois
  extremos. No modo `overlay`, o cartão dela é deslocado para caber
  inteiro no vídeo quando o centro cairia fora; no `pause`, a pausa
  acontece no primeiro ou no último quadro do voo.
- O que acontece se a fila de cartões do modo `overlay` empurra um
  cartão para além do fim do vídeo? O cartão é puxado de volta para
  caber inteiro quando isso não o sobrepõe ao anterior (a foto do último
  quadro ganha o cartão inteiro, deslocado); o que a fila deixar só em
  parte no fim aparece cortado pelo fim do vídeo; e a foto para a qual
  não sobrar quadro nenhum fica de fora com aviso nomeando o arquivo e
  sugerindo `--photo-mode pause` ou um `--photo-duration` menor — nunca
  some em silêncio nem é contada como posicionada. O modo `overlay`
  nunca alonga o vídeo; quem quer cada foto inteira, custe o tempo que
  custar, usa o modo `pause`.
- O que acontece com uma foto tirada durante uma parada longa do trajeto,
  daquelas que o plano comprime? O cartão entra no trecho comprimido da
  parada, com o marcador parado no lugar da parada, e o pino fica ali —
  a compressão do tempo do voo vale para as fotos como vale para o
  marcador.
- O que acontece com um arquivo HEIC, ou outro formato não suportado,
  apontado explicitamente? Recusa clara nomeando o arquivo e sugerindo
  converter para JPEG — apontar um arquivo é um pedido explícito, e
  ignorá-lo em silêncio esconderia o erro. Dentro de uma pasta, arquivos
  que não são JPEG/PNG são simplesmente ignorados (a pasta pode ter
  vídeos e outros arquivos do passeio).
- O que acontece com um JPEG/PNG corrompido, que não decodifica? Aviso e
  descarte, como as outras fotos inutilizáveis; as demais entram e o
  comando termina em sucesso. Já um caminho `--photos` que não existe é
  erro: o usuário apontou para o nada, e seguir sem foto nenhuma
  esconderia um erro de digitação.
- O que acontece se todas as fotos forem descartadas? O voo sai sem
  fotos, com um aviso por foto descartada e código de saída de sucesso —
  o pedido era válido, só não havia foto utilizável.
- O que acontece com a mesma foto apontada duas vezes (a pasta e o arquivo
  dentro dela)? Ela entra uma vez só. Duas cópias do mesmo conteúdo em
  arquivos diferentes são duas fotos, e fazem fila/agrupamento como
  quaisquer duas.
- O que acontece com uma foto com GPS longe do trajeto (erro de GPS, ou
  foto de outro lugar com a hora certa)? O pino fica onde o GPS diz,
  mesmo fora do traçado e mesmo fora da área do recorte: ele aparece
  quando aquele ponto estiver no quadro e some quando não estiver, como
  qualquer pino. A ferramenta não corrige nem julga a coordenada.
- O que acontece num quadro horizontal (16:9) ou em resolução alta? O
  cartão continua com ~72% da largura e altura com teto (a foto horizontal
  encolhe para caber inteira, nunca é cortada para caber), e o pino escala
  com a resolução a partir dos ~36 px em 540 de largura.
- O que acontece com `--photo-mode` ou `--photo-duration` sem `--photos`?
  Recusa de uso: ajustar o comportamento de fotos que não foram pedidas é
  quase certamente um esquecimento, e ignorar em silêncio esconderia isso.
- O que acontece com um plano exportado antes desta etapa? Recusa por
  versão de formato não suportada, com a mesma mensagem e o mesmo código
  de saída de sempre, pedindo para gerar o plano de novo (precedente da
  etapa 014) — mesmo sem `--photos`, porque o plano novo carrega uma
  informação que o antigo não tem.
- O que acontece se o usuário interrompe (Ctrl+C) um desenho com fotos?
  O mesmo de hoje: sai com o código próprio de interrupção, nenhum quadro
  parcial fica no lugar de um inteiro, e rodar de novo retoma de onde
  parou reaproveitando os quadros já desenhados do mesmo conjunto.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O usuário DEVE poder apontar fotos com `--photos
  <dir-ou-arquivo>`, repetível, em `fly`, `render frame` e `render all`,
  e as fotos utilizáveis DEVEM entrar no vídeo/quadros desenhados. O
  `video` NÃO tem flags de foto: a contagem esperada vem da marca dos
  quadros (FR-016). Uma pasta contribui com os arquivos JPEG/PNG
  diretamente dentro dela; um arquivo contribui consigo mesmo.
- **FR-002**: Só JPEG e PNG DEVEM ser decodificados, pela biblioteca
  padrão, sem nenhuma dependência nova; o EXIF DEVE ser lido à mão dos
  segmentos do próprio arquivo, e a orientação EXIF DEVE ser aplicada
  para a foto aparecer em pé. Um arquivo apontado explicitamente em
  formato não suportado (por exemplo HEIC) DEVE ser recusado com mensagem
  que nomeia o arquivo e sugere converter para JPEG; arquivos não
  JPEG/PNG dentro de uma pasta são ignorados.
- **FR-003**: De cada foto DEVEM ser lidos a hora EXIF e a coordenada
  GPS EXIF quando houver. A hora é resolvida nesta ordem:
  `DateTimeOriginal` no `OffsetTimeOriginal`, quando ele é utilizável;
  senão o carimbo GPS (`GPSDateStamp`/`GPSTimeStamp`, em UTC), quando
  utilizável — inclusive sem `DateTimeOriginal`; senão a hora de parede
  no fuso horário local da máquina. `--photo-time-shift` (duração com
  sinal, ex. `+1h`, `--photo-time-shift=-90s`; padrão zero) DEVE ser
  somado, antes do casamento com o trajeto, somente à hora resolvida
  pela hora de parede local — a única que um relógio de câmera fora da
  hora pode ter envenenado. A hora ancorada pelo `OffsetTimeOriginal` e
  a do carimbo GPS já são absolutas e DEVEM ficar intactas, mesmo numa
  pasta mista. A origem da hora de cada foto (`TimeSource`) é registrada
  na leitura e a regra de aplicar o shift vive no domínio
  (`PlacePhotos`), não no serviço de aplicação. Nos comandos que
  aceitam `--photos`; sem `--photos` é erro de
  uso, e valor inválido é `ErrInvalidPhotoOptions` (código 67). O shift
  faz parte da identidade do conjunto de quadros. Nenhuma outra pista
  (nome do arquivo, data do arquivo, ordem na pasta) pode posicionar uma
  foto.
- **FR-004**: O plano de câmera DEVE passar a guardar `ActivityStart`, o
  instante absoluto do primeiro ponto da atividade — o mesmo ponto do qual
  o tempo decorrido de cada quadro (`ActivityElapsed`) já é medido —, ou
  nada quando a referência do marcador é distância. O formato do arquivo
  de plano DEVE subir de versão (3 → 4), e um plano de versão anterior
  DEVE ser recusado com a mesma mensagem e o mesmo código de saída com que
  um plano de versão desconhecida já é recusado hoje, pedindo para ser
  gerado de novo. `ActivityStart` faz parte do conteúdo do plano e da sua
  identidade: dois planos que diferem só nele são planos diferentes.
- **FR-005**: Fotos DEVEM exigir referência de relógio: `--photos` com um
  plano sem `ActivityStart` DEVE ser recusado, antes de desenhar qualquer
  quadro, com erro próprio que diz que fotos exigem um trajeto com
  relógio. Sem `--photos`, um plano sem relógio continua funcionando
  exatamente como hoje.
- **FR-006**: Uma foto cuja hora cai fora do intervalo da atividade
  (antes de `ActivityStart` ou depois do último instante dela; os
  extremos estão dentro), ou sem hora EXIF utilizável, ou que não
  decodifica, DEVE ser descartada com um aviso que nomeia o arquivo e o
  motivo, sem falhar o comando. Um caminho `--photos` inexistente DEVE ser
  erro. Se todas forem descartadas, o voo sai sem fotos, com os avisos e
  sucesso.
- **FR-007**: O ponto de cada foto utilizável DEVE ser a coordenada GPS
  dela quando houver; sem GPS, DEVE ser onde o marcador da atividade
  estava no tempo decorrido da foto, interpolado dos quadros do plano. O
  instante do cartão é sempre o da hora da foto, com ou sem GPS.
- **FR-008**: Cada ponto de foto DEVE ser marcado, em todo quadro, por um
  pino circular branco com pictograma de câmera e ponta no ponto do
  terreno, de tamanho constante na tela (~36 px de diâmetro num quadro de
  540 px de largura, escalando com a largura), escondido quando o ponto
  está fora do quadro, atrás da câmera ou atrás do terreno (oclusão pelo
  mesmo teste de profundidade do traçado e do marcador). Nenhuma linha
  liga o pino ao cartão.
- **FR-009**: Pontos de foto a menos de ~25 m um do outro DEVEM ser
  agrupados num pino só, com um contador de quantas fotos ele representa;
  o agrupamento é por proximidade ao primeiro ponto do grupo, para uma
  fileira de fotos não fundir pontos distantes por encadeamento. Cada foto
  do grupo continua ganhando o seu cartão no seu instante.
- **FR-010**: Enquanto o cartão de uma foto está na tela (inclusive
  durante o fade), o pino dela — ou o do grupo dela — DEVE estar maior e
  âmbar; fora disso, todos os pinos têm o mesmo aspecto.
- **FR-011**: No modo padrão `overlay`, o cartão de cada foto DEVE
  aparecer sobre o voo em movimento, centrado no instante da foto, por
  ~1,6 s (ajustável por `--photo-duration`), com fade de entrada e saída
  de ~0,25 s dentro dessa duração, sem parar o voo e sem mudar a duração
  nem a contagem de quadros do vídeo.
- **FR-012**: No modo `pause` (`--photo-mode pause`), o voo DEVE congelar
  no quadro do instante de cada foto por ~2 s (ajustável por
  `--photo-duration`), com o cartão entrando e saindo em fade+escala de
  ~0,3 s dentro da pausa; o vídeo final DEVE ter, a mais, a soma das
  pausas em quadros, e o voo retoma do quadro seguinte ao instante da
  foto. Fotos que caem no mesmo instante ganham pausas sequenciais
  inteiras, em ordem de hora.
- **FR-013**: O cartão DEVE ter ~72% da largura do quadro, altura com
  teto, cantos arredondados, borda branca e sombra, ancorado embaixo e
  centrado na horizontal. Foto vertical DEVE ser cortada em *cover* para
  um cartão quase quadrado; foto horizontal DEVE entrar inteira, encolhendo
  se o teto de altura exigir. Atrás do cartão, o perfil de elevação DEVE
  desvanecer sobre uma faixa escura em gradiente, na proporção da
  presença do cartão; os demais blocos de sobreposição não mudam.
- **FR-014**: No modo `overlay`, cartões que se sobreporiam DEVEM fazer
  fila em ordem de hora: cada um entra logo depois que o anterior sai,
  com a duração inteira, atrasado em relação ao instante da foto. Um
  cartão que passaria do fim do vídeo é puxado de volta para caber
  inteiro, sem passar por cima do cartão anterior; o que a fila deixar
  só em parte no fim é cortado pelo fim dele, desde que sobre pelo menos
  o fade de entrada, um quadro em opacidade total e o fade de saída
  (ou o cartão inteiro, se ele for mais curto que isso) — menos que
  isso é um piscar em opacidade total, não uma exibição; e a foto para
  a qual a fila não deixar esse mínimo DEVE ser descartada com aviso que nomeia
  o arquivo e sugere `--photo-mode pause` ou um `--photo-duration`
  menor, sem ser contada como posicionada nem ganhar pino. O modo
  `overlay` nunca alonga o vídeo. Nos extremos, um cartão cujo centro
  cairia fora do vídeo é deslocado para caber inteiro, quando couber.
- **FR-015**: A linha do tempo de saída DEVE ser uma regra do domínio que
  mapeia cada quadro de saída para um quadro do plano e para o estado do
  cartão nele (qual foto, opacidade, escala): no `overlay`, um quadro de
  saída por quadro do plano; no `pause`, quadros inseridos repetindo o
  quadro do instante da foto. `render frame --number` numera quadros de
  saída quando há fotos (sem fotos, é o número do plano, como hoje).
- **FR-016**: Cada quadro desenhado DEVE carregar na sua marca quantos
  quadros de saída o conjunto tem (`FrameMark.FrameCount`), e a
  conferência da sequência do `video` DEVE esperar essa contagem — nunca
  a contagem da listagem do diretório, para um conjunto cortado no fim
  ser recusado como incompleto em vez de virar um vídeo mais curto, e
  nunca relendo as fotos. Quadros desenhados antes de a marca carregar a
  contagem valem pela contagem do plano, como antes; um conjunto desses
  mais longo que o plano é recusado orientando redesenhar com
  `render all --overwrite`. Contagens discordantes entre quadros do
  mesmo conjunto, ou uma contagem menor que a do plano, são recusadas
  como conjunto que não é o do plano. No `fly`, a contagem nasce da
  linha do tempo das fotos ao desenhar, como em qualquer desenho.
- **FR-017**: Sem `--photos`, a saída DEVE ser idêntica à de antes desta
  etapa, pixel a pixel, e a versão do desenho (`RenderVersion`) NÃO sobe.
  Com fotos, a identidade do conjunto de quadros DEVE incluir a impressão
  digital do conteúdo das fotos utilizáveis e da configuração (modo e
  duração), de modo que conjuntos com fotos diferentes — ou sem fotos —
  nunca sejam reaproveitados um no lugar do outro em silêncio. Nenhuma
  redução de qualidade, em nenhum dos dois casos.
- **FR-018**: `--photo-mode` desconhecido, `--photo-duration` não positiva
  ou não finita, e `--photo-mode`/`--photo-duration` sem `--photos` DEVEM
  ser recusados antes de desenhar qualquer quadro, com o detalhe do que
  está errado. Os padrões (modo `overlay`; 1,6 s no `overlay`, 2 s no
  `pause`) vivem na configuração da ferramenta, como os padrões dos
  outros comandos, e as flags os sobrescrevem por execução.
- **FR-019**: Tudo DEVE continuar offline e sem dependência nova: nenhum
  comando acessa a rede por causa das fotos, nenhum dado vem embutido, e
  o comportamento é idêntico para qualquer trajeto e qualquer foto, em
  qualquer lugar do mundo (Princípios IV e V, sem emenda). As regras
  (posicionar, agrupar, enfileirar, linha do tempo, desenho do cartão e
  dos pinos) vivem no domínio; ler arquivos e EXIF é uma porta
  (`PhotoReader`) com adapter fora do núcleo; os serviços só orquestram.
- **FR-020**: Os comandos e comportamentos existentes DEVEM continuar como
  hoje para quem não usa fotos — a única mudança visível fora das fotos é
  o plano de câmera carregar `ActivityStart` e o arquivo de plano subir
  de versão (FR-004), com o plano antigo recusado pedindo regeneração.

### Entidades-Chave

- **Foto do trajeto**: uma foto utilizável já posicionada — imagem em pé,
  instante em que foi tirada, tempo decorrido na atividade, ponto no
  terreno (do GPS dela ou do marcador naquele instante) e a impressão
  digital do conteúdo dela.
- **Opções de fotos**: o que o usuário pediu — caminhos apontados, modo
  (`overlay`/`pause`) e duração do cartão/pausa. Validado por inteiro
  antes de desenhar qualquer quadro.
- **Grupo de fotos**: pontos a menos de ~25 m reunidos num pino só, com
  contador; as fotos do grupo mantêm instantes e cartões próprios.
- **Linha do tempo de saída**: o mapeamento de cada quadro de saída para
  um quadro do plano e para o estado do cartão nele; é ela que faz o modo
  `pause` alongar o vídeo sem tocar no plano.
- **`ActivityStart`**: o instante absoluto do primeiro ponto da atividade,
  guardado no plano; é a ponte entre o relógio do trajeto e a hora EXIF
  das fotos. Ausente quando o marcador avança por distância.

## Critérios de Sucesso *(obrigatório)*

### Resultados Mensuráveis

- **SC-001**: Um usuário com um trajeto com relógio e a pasta das fotos do
  passeio sai de "vídeo sem fotos" para "vídeo com cartões e pinos" com
  uma flag a mais no `fly`, sem preparar, renomear nem posicionar foto
  nenhuma na mão.
- **SC-002**: No modo `overlay`, o vídeo tem exatamente a mesma duração e
  a mesma contagem de quadros do vídeo sem fotos; no modo `pause`, tem a
  mais exatamente a soma das pausas pedidas, uma por foto utilizável.
- **SC-003**: Cada cartão aparece centrado no instante da sua foto (no
  `overlay`, salvo o atraso da fila quando fotos se atropelam; no
  `pause`, congelando esse instante), e cada ponto de foto tem um pino
  visível o voo inteiro sempre que estiver no quadro e não escondido pelo
  terreno.
- **SC-004**: Nenhuma foto é posicionada por invenção: foto sem hora
  utilizável ou fora do intervalo da atividade é descartada com aviso
  nomeando o arquivo, e o comando termina em sucesso com as demais.
- **SC-005**: Sem `--photos`, cada quadro desenhado é idêntico, pixel a
  pixel, ao de antes desta etapa, e quadros antigos continuam
  reaproveitáveis; com fotos, nenhum conjunto de quadros é reaproveitado
  no lugar de outro com fotos, modo ou duração diferentes.
- **SC-006**: Um plano antigo é recusado pedindo regeneração, e
  `--photos` sobre um plano sem relógio é recusado antes de desenhar —
  nenhum dos dois produz vídeo errado em silêncio.
- **SC-007**: Nenhum comando acessa a rede por causa das fotos, nenhuma
  dependência nova entra, e foto HEIC apontada explicitamente é recusada
  com a sugestão de converter, em vez de ignorada ou mal decodificada.
- **SC-008**: O caso real de referência (trajeto de Itaquara, 4 fotos sem
  GPS, duas delas a ~8 m uma da outra) produz 3 pinos — um deles com
  contador 2 — e 4 cartões, com os dois cartões próximos enfileirados no
  modo `overlay` e duas pausas sequenciais no modo `pause`.

## Suposições

- As flags são `--photos` (repetível), `--photo-mode overlay|pause`
  (padrão `overlay`) e `--photo-duration <segundos>` (padrão 1,6 no
  `overlay` e 2 no `pause`), nos três comandos que desenham: `fly`,
  `render frame` e `render all`. O `video` não tem flags de foto.
  Os padrões vivem na configuração da ferramenta; as constantes de desenho
  (72% da largura, teto de altura, fades de 0,25 s/0,3 s, pino de ~36 px
  em 540 de largura, agrupamento de ~25 m) são constantes internas desta
  etapa, vindas dos protótipos, não flags.
- Uma pasta apontada contribui com os JPEG/PNG diretamente dentro dela,
  sem descer em subpastas; extensões são reconhecidas sem diferenciar
  maiúsculas. A mesma foto apontada duas vezes entra uma vez; a ordem das
  fotos é a da hora em que foram tiradas, com o nome do arquivo como
  desempate determinístico.
- PNG com bloco EXIF (`eXIf`) é lido pelo mesmo leitor de EXIF do JPEG;
  PNG sem EXIF não tem hora e é descartado com aviso, como qualquer foto
  sem hora utilizável — na prática, foto de celular é JPEG, e PNG entra
  para captura ou foto convertida que carregue EXIF.
- Sem `OffsetTimeOriginal` utilizável e sem carimbo GPS utilizável, a
  hora de parede da foto é interpretada no fuso horário local da máquina.
  É a única leitura que depende do ambiente
  em que a ferramenta roda; com o offset presente, o resultado é o mesmo
  em qualquer máquina, e a impressão digital do conjunto inclui o instante
  já resolvido, então conjuntos resolvidos em fusos diferentes nunca se
  confundem.
- O caso real de referência: trajeto de Itaquara/BA das 10:00:34 às
  10:59:55 (America/Bahia), 4 fotos sem GPS às 10:05:59, 10:36:09,
  10:38:18 e 10:56:08; as fotos das 10:36 e 10:38 estão a ~8 m uma da
  outra, exercitando o agrupamento e a fila de cartões.
- Atualizar as fotos de um vídeo é rodar de novo com as flags novas; não
  há vigia de pasta, importação de biblioteca de fotos nem sincronização
  com serviço nenhum — a pasta é a que o usuário aponta, lida na hora.
- Fora de escopo, além do já dito na entrada: HEIC/HEIF e qualquer outro
  formato além de JPEG/PNG; vídeo, áudio, legenda, texto ou marca d'água
  sobre a foto; recorte manual, filtro ou qualquer edição além da
  orientação EXIF e do *cover* do cartão; linha ligando pino a cartão;
  ajustar tamanho/posição do cartão ou do pino por flag; e usar as fotos
  para alterar o plano de câmera, o recorte ou o traçado.
