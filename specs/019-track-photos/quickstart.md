# Quickstart: validação manual das Fotos no Trajeto

Validação de ponta a ponta da etapa 019 com fotos reais — a que nenhum
teste automatizado substitui (constituição, Princípio X). O caso de
referência é o trajeto de Itaquara/BA das 10:00:34 às 10:59:55
(America/Bahia) com as 4 fotos sem GPS das 10:05:59, 10:36:09, 10:38:18 e
10:56:08; qualquer trajeto com relógio e fotos do próprio passeio serve,
ajustando os esperados.

## Pré-requisitos

- Binário construído da branch `019-track-photos` (`make build`, que gera
  `bin/sobrevoo`).
- Um trajeto GPS com horários em todos os pontos e dados geográficos já
  registrados cobrindo a área (ou construídos com `geodata build`, etapa
  018) — o `fly` precisa voar sem fotos antes de voar com fotos.
- Uma pasta com as fotos do passeio (JPEG de celular, com EXIF), incluindo
  de propósito: uma foto de outro dia, uma captura de tela sem EXIF e, se
  houver, uma foto com GPS e uma vertical.
- `ffmpeg` instalado, como o `video`/`fly` já exigem hoje.

```bash
SV=./bin/sobrevoo
TRACK=itaquara.gpx
PHOTOS=fotos-itaquara/   # as 4 fotos do caso real + as de propósito
```

## 1. Sem fotos, nada muda (História 3, cenário 7; FR-017, SC-005)

```bash
$SV fly $TRACK --output sem-fotos.mp4
echo $?   # esperado: 0, resumo idêntico ao de antes da etapa
# um quadro avulso, para comparar pixel a pixel com um desenho antigo:
$SV plan $TRACK --export plano.json
$SV geodata slice plano.json --export recorte.zip   # ou o recorte já guardado
$SV render frame plano.json recorte.zip --number 300 --output quadro.png
# esperado: quadro idêntico ao desenhado pela versão anterior da ferramenta
# (compare com cmp/sha256sum contra um quadro guardado de antes da etapa)
```

Confira também que um plano exportado **antes** desta etapa é recusado:

```bash
$SV render frame plano-antigo.json recorte.zip --number 0 --output x.png
echo $?   # esperado: 18, "format version is not supported: found 3,
          # accepted: 4; generate the plan again"
```

## 2. Modo padrão: cartões sobre o voo, sem parar (História 1)

```bash
$SV fly $TRACK --photos $PHOTOS --output com-fotos.mp4
echo $?   # esperado: 0; avisos Warning: em stderr para a foto de outro dia
          # e para a captura sem EXIF, nomeando cada arquivo; resumo em
          # stdout com a MESMA duração e contagem de quadros de sem-fotos.mp4
```

Assista ao vídeo e confira, no caso real:

- 3 pinos no traçado o voo inteiro — um deles com contador **2** (fotos das
  10:36 e 10:38, a ~8 m uma da outra) —, escondidos quando o terreno ou a
  borda do quadro os cobre, sem linha ligando pino a cartão.
- 4 cartões, cada um centrado no instante da sua foto, ~1,6 s, fade de
  entrada e saída, ancorado embaixo, borda branca, cantos arredondados,
  sombra; o perfil de elevação desvanecido atrás do cartão.
- Os cartões das 10:36 e 10:38 em fila: o segundo entra logo depois que o
  primeiro sai, inteiro, um pouco atrasado — nunca sobrepostos.
- Enquanto um cartão está na tela, o pino dele (o do grupo, no caso das
  duas do meio) está maior e âmbar.
- Foto vertical em pé, cortada em *cover* quase quadrada; horizontal
  inteira.

## 3. Modo pausa: o voo congela em cada foto (História 2)

```bash
$SV fly $TRACK --photos $PHOTOS --photo-mode pause --output com-pausas.mp4
echo $?   # esperado: 0; duração = a de sem-fotos.mp4 + 8 s (4 fotos × 2 s),
          # contagem de quadros maior na mesma proporção
$SV fly $TRACK --photos $PHOTOS --photo-mode pause --photo-duration 3 \
    --output com-pausas-3s.mp4
# esperado: duração = a de sem-fotos.mp4 + 12 s (4 × 3 s)
$SV fly $TRACK --photos $PHOTOS --photo-duration 2.5 --output overlay-25.mp4
# esperado: mesma duração de sem-fotos.mp4; cartões de 2,5 s sobre o voo
```

Confira que durante cada pausa câmera, marcador e blocos estão congelados
no instante da foto, o cartão entra e sai em fade+escala, o pino está
âmbar, e o voo retoma sem salto. As duas fotos do meio ganham duas pausas
sequenciais inteiras.

## 4. Etapas separadas concordam com o `fly` (História 1, cenário 7; História 2, cenário 4)

```bash
$SV render all plano.json recorte.zip --photos $PHOTOS --photo-mode pause \
    --output quadros/
$SV video plano.json quadros/ --photos $PHOTOS --photo-mode pause \
    --output por-etapas.mp4
echo $?   # esperado: 0; vídeo igual ao com-pausas.mp4 do item 3
$SV video plano.json quadros/ --output sem-flags.mp4
echo $?   # esperado: recusa de sequência divergente (a contagem do pause
          # não é a do plano) — nenhum vídeo cortado é montado
# um quadro de saída de dentro de uma pausa:
$SV render frame plano.json recorte.zip --photos $PHOTOS --photo-mode pause \
    --number 400 --output quadro-pausa.png
# esperado: o quadro congelado com o cartão no estado daquele instante
# (ajuste o número para cair dentro de uma pausa do seu voo)
```

Rodar o `render all` de novo sobre `quadros/` reaproveita os quadros;
rodar com outro modo/duração/fotos sem `--overwrite` recusa por conflito de
conjunto (código 37), sem apagar nada.

## 5. Descartos, GPS e recusas (História 3)

```bash
# arquivo HEIC apontado explicitamente:
$SV fly $TRACK --photos IMG_2060.HEIC --output x.mp4
echo $?   # esperado: 68, nomeando o arquivo e sugerindo converter p/ JPEG
# caminho que não existe:
$SV fly $TRACK --photos pasta-que-nao-existe --output x.mp4
echo $?   # esperado: 68, nomeando o caminho
# modo/duração sem fotos, modo desconhecido, duração inválida:
$SV fly $TRACK --photo-mode pause --output x.mp4;        echo $?  # 2 (uso)
$SV fly $TRACK --photos $PHOTOS --photo-mode freeze --output x.mp4
echo $?   # esperado: 66, listando overlay|pause
$SV fly $TRACK --photos $PHOTOS --photo-duration 0 --output x.mp4
echo $?   # esperado: 66
# trajeto sem relógio (GPX sem horários) com fotos:
$SV fly sem-horarios.gpx --photos $PHOTOS --output x.mp4
echo $?   # esperado: 67, antes de desenhar: fotos exigem relógio;
          # o mesmo trajeto sem --photos voa normalmente
# só fotos inutilizáveis na pasta:
$SV fly $TRACK --photos so-descartadas/ --output sem-foto-util.mp4
echo $?   # esperado: 0, um Warning: por foto, vídeo igual ao sem fotos
```

Com uma foto com GPS fora do traçado na pasta, confira que o pino dela fica
onde o GPS diz — fora da linha do traçado — e aparece/some conforme aquele
ponto entra e sai do quadro.

## 6. Interrupção e retomada

```bash
$SV render all plano.json recorte.zip --photos $PHOTOS --photo-mode pause \
    --output quadros2/
# Ctrl+C no meio do desenho; depois:
echo $?   # esperado: código próprio de interrupção do render (38)
$SV render all plano.json recorte.zip --photos $PHOTOS --photo-mode pause \
    --output quadros2/
# esperado: retoma reaproveitando os quadros já desenhados do mesmo
# conjunto e termina em sucesso
```

## 7. Tudo continua offline (FR-019, SC-007)

Sem rede (desligue o Wi-Fi ou rode num ambiente isolado), repita o item 2:
o resultado é o mesmo. Nenhum comando desta etapa acessa a rede, e nenhum
binário externo novo é exigido além do `ffmpeg` de sempre.

## Limpeza

```bash
rm -f sem-fotos.mp4 com-fotos.mp4 com-pausas.mp4 com-pausas-3s.mp4 \
      overlay-25.mp4 por-etapas.mp4 quadro.png quadro-pausa.png \
      plano.json recorte.zip
rm -rf quadros quadros2
```
