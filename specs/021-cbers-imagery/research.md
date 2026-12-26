# Pesquisa: Imagem CBERS-4A no `geodata build` (etapa 021)

Fatos conferidos ao vivo em 2026-12-25/26, no teste que o usuário julgou
antes de decidir (prévia de quadros e vídeo completo 540×960 do trajeto de
Itaquara/BA), e reconferidos na abertura desta etapa.

## 1. O catálogo e o produto

- STAC público em `https://data.inpe.br/bdc/stac/v1/`, busca em
  `/search`, coleção `CB4A-WPM-PCA-FUSED-1` ("CBERS-4A/WPM - Multispectral
  and Panchromatic Bands Fusioned"). Sem login: busca e download anônimos.
- Produto: RGB 8 bits (1–255, 0 = nodata), fusão PCA da pancromática de
  2 m com a multiespectral de 8 m, GSD de 2 m, COG com overviews, UTM
  (EPSG 32718–32725). Assets por cena: `tci` (o COG) e `thumbnail` (PNG de
  ~748×768, ~350 KB).
- Licença declarada no STAC: Creative Commons Attribution 4.0 — atribuição
  ao INPE/CBERS-4A no mapa e na procedência. (Um espelho na NASA CMR diz
  CC0; vale a do INPE.)
- Extensão declarada da coleção: lon −74,9…−34,0, lat −34,6…6,0),
  de 2023-03 em diante. Fora disso, nada — é o que define o fallback por
  cobertura.
- A cena inteira tem ~56.295×57.793 px e 5,44 GB; nunca é baixada. A
  janela de detalhe de Itaquara (~15,9×15,6 km) recortada via `/vsicurl/`
  + `gdalwarp` levou 3min14 de rede/processamento no teste e cobriu 100%
  da área sem nodata. O servidor do INPE é lento em range requests: daí o
  timeout/retry mais folgado só para esta fonte (FR-015).

## 2. O arquivo é esparso e não tem metadado de nuvem

- Sobre o trajeto de Itaquara, a busca devolve **5 cenas desde 2023**,
  todas path/row 197/130: 2026-11-08 (limpa sobre a cidade, a escolhida),
  2026-10-08 (cúmulos e sombras sobre o nordeste da cidade), 2025-04-29,
  2024-12-26 (nem cobre a borda leste da área de detalhe) e 2023-04-16.
  Em 2026 foram duas, 31 dias entre elas (a revisita); antes, um buraco de
  ~17 meses. O produto fusionado publicado não sustenta "cena recente
  limpa" como o Sentinel-2 (revisita de poucos dias).
- `eo:cloud_cover` é `null` em todas as cenas conferidas. Seleção não pode
  depender de metadado de nuvem — daí a estimativa pela miniatura (item 3)
  e a busca sem janela de doze meses (FR-008), com aviso de idade para
  cena com mais de um ano.

## 3. Estimar nuvem pela miniatura funciona no caso real

Recortando a janela da área de detalhe na miniatura de cada candidata
(~104×106 px) e medindo a fração de pixels brilhantes e pouco saturados
(`min(R,G,B) > 200` e `max−min < 40`, excluindo pixel preto de nodata do
denominador):

| Cena | Estimativa | Realidade conferida |
|---|---|---|
| 2026-11-08 | ~0,0% | sem cúmulos sobre cidade/trajeto |
| 2026-10-08 | ~4,9% | cúmulos + sombras sobre a cidade |
| 2025-04-29 | ~0,0% | — |
| 2024-12-26 | ~7,5% | — (nem cobre a área) |
| 2023-04-16 | ~0,0% | — |

A heurística separa a cena limpa da nublada no caso real e é barata
(~350 KB por candidata). É estimativa declarada, não medição: ordena
candidatas, aplica `--max-cloud` aproximadamente, e o resumo marca o
número como estimado. Candidatas são limitadas às mais recentes (a busca
vem da mais nova para a mais antiga), para a estimativa não baixar
miniatura sem fim num arquivo que cresça.

## 4. Cor: correção calibrada e artefatos que ficam

- Cor crua: lavada, véu rosa/lavanda, vegetação marrom-acinzentada —
  balanço do pansharpening PCA puxado para azul/magenta e pouco contraste.
  Cenas antigas vêm ainda mais escuras (média de canal ~50–70 contra
  ~115–135 nas de 2026), o que o stretch por percentis absorve.
- Correção aprovada no teste: stretch de percentis 2–98% por canal
  (na janela de Itaquara, R 70–207, G 75–186, B 92–220), depois saturação
  de 1,6× em torno da luminância (0,299/0,587/0,114). Resultado
  apresentável: ruas claras, telhados vermelhos, vegetação verde-escura.
- Artefatos de fusão permanecem: franjas iridescentes azuladas/magenta em
  manchas de vegetação escura, visíveis nos quadros e no vídeo de teste.
  São do produto; declarados na spec e no README, não escondidos.
- Onde corrigir: no canvas já warpado, antes de desenhar as feições, no
  adapter que compõe o mapa (`basemapcomposer`) — o mesmo lugar que já
  tinge o hillshade do estilo `map`. Histogramas exatos por canal sobre o
  canvas (sem amostragem), LUT por canal, saturação pixel a pixel. Pixel
  preto de nodata continua preto (o stretch o leva a 0 e a saturação não
  o move). Só a fonte CBERS passa pela correção; Sentinel-2 e hillshade
  saem byte a byte como hoje.

## 5. Canvas, zoom e formato do tile: não mudar

- O canvas atual (1,5 m/px no plano Mercator, teto de 10000 px/lado) já é
  mais fino que os 2 m nativos do CBERS (≈2,06 m no plano na latitude de
  Itaquara): nada da imagem é descartado perto do trajeto, e o zoom de
  tile segue a resolução do canvas até 17, como hoje. A prévia de teste
  usou canvas de 1,25 m/px e zoom até 18, gerando MBTiles PNG de 1,19 GB;
  o ganho sobre o desenho atual é nulo (a fonte é o limite), então o
  desenho atual fica — qualidade perto do trajeto é a da fonte, sem
  redução.
- Tile continua PNG sem perda. JPEG economizaria arquivo ao custo de
  artefato de compressão sobre textura de 2 m — redução de qualidade para
  economizar tamanho, proibida pela regra do usuário (tamanho de arquivo
  não é problema). O detalhe CBERS pesará mais que o Sentinel (mais
  entropia por tile); aceito e documentado.

## 6. Entorno Sentinel-2 e a costura

Na prévia aprovada, detalhe CBERS + entorno Sentinel-2 funcionou: o slice
escolheu o detalhe em z17 com a câmera alta e o entorno nas franjas, sem
buracos. O entorno cobre a área inteira do voo padrão, que cruzaria bordas
de cena CBERS com frequência e é vista de longe, onde 2 m não aparece —
mais um motivo para ele continuar Sentinel-2. A costura de cor/data entre
os dois é real (novembro seco CBERS contra agosto Sentinel no caso real) e
é declarada com aviso no resumo e procedência verdadeira em cada mapa,
em vez de disfarçada.

## 7. Fallback declarado, não falha

Quem pediu `--imagery cbers` pediu nitidez, não um build que falha depois
de o relevo já ter sido construído e registrado. Sem cena utilizável —
fora da extensão que o arquivo declara, arquivo esparso, nuvem estimada acima do limite,
catálogo inacessível — entregar Sentinel-2 avisando no resumo e registrando
a verdade é melhor que falhar, desde que nunca seja silencioso: aviso com o
motivo, procedência com a nota do pedido, e o usuário pode repetir o build
quando houver cena. Interrupção do usuário nunca vira fallback. É a mesma
filosofia dos avisos existentes do build (nuvem alta, OSM esparso): construir
o melhor mapa honesto e dizer o que ele é.

## 8. Constituição

Nenhuma emenda: a exceção da emenda 1.4.0 (Princípios IV/V) já cobre o
comando de preparação explicitamente invocado baixando dados abertos sem
chave nem conta para arquivos locais registrados, com o mapa composto
localmente do dado bruto — a imagem CBERS-4A é exatamente isso, de um
segundo catálogo aberto. Host novo declarado: `data.inpe.br`. Nenhum outro
comando acessa a rede; nenhum tile pronto é baixado; nenhum dado de região
vem embutido: nenhuma caixa de coordenadas fixa decide cobertura — o
catálogo é consultado para qualquer trajeto e, fora da extensão que o
arquivo declara, responde sem cenas, caindo no mesmo fallback declarado
de arquivo esparso (a caixa que a primeira versão embutia só para
economizar uma consulta saiu no review do PR, pelo Princípio IV).
