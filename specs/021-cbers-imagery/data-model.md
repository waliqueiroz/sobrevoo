# Modelo de Dados: Imagem CBERS-4A no `geodata build` (etapa 021)

Nenhum formato de arquivo muda. O que muda são tipos do domínio que já
existem, mais um enum novo.

## `ImagerySource` (novo, domínio)

De onde a imagem de satélite do mapa de detalhe vem.

| Valor | Significado |
|---|---|
| `sentinel` | Sentinel-2 L2A via Earth Search (padrão, comportamento de hoje) |
| `cbers` | CBERS-4A/WPM fusionada 2 m via STAC do INPE, com correção de cor |

- O entorno é sempre `sentinel`, qualquer que seja o pedido.
- A fonte acompanha o pedido e cada cena escolhida, para atribuição,
  procedência e avisos dizerem a verdade também no fallback.

## `GeoDataBuildRequest` (existente, ganha campo)

| Campo | Mudança |
|---|---|
| `Imagery ImagerySource` | novo; validado no construtor |

Validação no construtor (`NewGeoDataBuildRequest`, tudo
`ErrInvalidBuildRequest`):

- fonte desconhecida é recusada, nomeando as aceitas;
- `cbers` com estilo `map` é recusado (o estilo não usa imagem);
- `cbers` com alvo sem mapa base (`elevation`) é recusado (não há onde a
  imagem entrar);
- o resto da validação é o de hoje.

Métodos de atribuição/procedência passam a derivar a fonte **das cenas
realmente usadas**, não do pedido — é o que mantém a verdade no fallback:

- `BaseMapAttribution(scenes)`: Sentinel → "Contains modified Copernicus
  Sentinel data <anos>"; CBERS → "Imagem CBERS-4A/WPM © INPE (CC BY 4.0)";
  mais "© OpenStreetMap contributors" fora do estilo `satellite`, como hoje.
- `BaseMapOrigin(scenes)`: nomeia fonte, cena(s) e data; quando o pedido
  foi `cbers` e as cenas são Sentinel (fallback), acrescenta a nota de que
  CBERS foi pedido e não havia cena utilizável.
- `SurroundingsAttribution/Origin(scenes)`: idem, pela fonte das cenas do
  entorno (sempre Sentinel nesta etapa, mas a verdade vem das cenas).

## `SatelliteScene` (existente, ganha campos)

| Campo | Mudança |
|---|---|
| `Imagery ImagerySource` | novo; de qual fonte a cena veio |
| `CloudCoverEstimated bool` | novo; `true` quando `CloudCoverPercent` é estimativa (CBERS, pela miniatura), `false` quando é metadado do catálogo (Sentinel-2) |

Seleção (`SelectScenes`) não muda de algoritmo: menor nuvem primeiro, par
complementar, mosaico guloso, cobertura pela geometria. O desempate de
nuvem igual passa a preferir a cena mais recente antes do ID — no arquivo
esparso do CBERS, estimativas iguais (0,0% em várias) são comuns, e a mais
nova é a melhor aposta; para o Sentinel-2 o efeito é só desempatar melhor.

## `GeoDataBuildSummary` (existente, ganha campo)

| Campo | Mudança |
|---|---|
| `Imagery ImagerySource` | novo; a fonte pedida, para o resumo dizer o que foi pedido mesmo quando o detalhe caiu para o Sentinel |

`Scenes` e `SurroundingsScenes` já carregam fonte e estimativa por cena;
`Warnings` recebe os avisos novos (fallback, costura, idade).

## Avisos (domínio)

- **Fallback**: pedido `cbers`, detalhe construído com Sentinel — aviso
  nomeando o motivo (nenhuma cena cobre dentro do limite de nuvem —
  inclusive fora da extensão que o arquivo declara, onde o catálogo
  responde sem cenas — / catálogo inacessível) e dizendo que o
  detalhe usa Sentinel-2.
- **Costura**: detalhe e entorno de fontes distintas — aviso de que a cor
  pode mudar na borda do detalhe, nomeando as duas fontes e datas.
- **Idade**: cena CBERS usada com mais de um ano — aviso com a data da cena
  (o arquivo é esparso; cena antiga limpa pode ser a única opção).

## `ComposeRequest` (existente, ganha campo)

| Campo | Mudança |
|---|---|
| `Imagery ImagerySource` | novo; diz ao compositor se o canvas recebe a correção de cor CBERS antes de as feições serem desenhadas |

Correção (constantes nomeadas no adapter, calibradas no teste aprovado):
stretch de percentis 2–98% por canal sobre o canvas (histograma exato,
pixel preto de nodata fora da conta e intacto na saída), depois saturação
1,6× em torno da luminância 0,299/0,587/0,114, com clamp e arredondamento.

## Configuração

`config.BuildDefaults` ganha `Imagery config.ImagerySource` com padrão
`sentinel`; o composition root mapeia para `domain.ImagerySource`
(`domainImagerySource`), como já faz com estilo e rótulos.

## Dependências do build

`application.GeoDataBuildDependencies` ganha `CbersSceneCatalog
domain.SceneCatalog` ao lado de `SceneCatalog` (Sentinel-2). O serviço
escolhe o catálogo por parte do mapa: detalhe pelo pedido, entorno sempre
Sentinel-2. Catálogo CBERS ausente (zero value, serviço que nunca constrói
com CBERS) com pedido `cbers` é tratado como catálogo inacessível: fallback
declarado, nunca pânico nem silêncio.
