# Contrato: `geodata build --imagery` (delta da etapa 021)

Delta sobre `specs/018-geo-data-build/contracts/geodata-build.md`. Tudo que
não está aqui continua como lá.

## Flag nova

```sh
sobrevoo geodata build <trajeto.gpx> --name <nome> [--imagery sentinel|cbers]
```

- `--imagery` escolhe a fonte da imagem de satélite do **mapa de detalhe**:
  `sentinel` (padrão, Sentinel-2 L2A via Earth Search, comportamento de
  hoje) ou `cbers` (CBERS-4A/WPM fusionada 2 m via STAC do INPE, com
  correção de cor embutida). O mapa de entorno é sempre Sentinel-2.
- Valor desconhecido: pedido inválido, código **59**, mensagem nomeando os
  valores aceitos.
- `--imagery cbers` com `--style map` ou `--only elevation`: pedido
  inválido, código **59**, antes de qualquer download — ali não há imagem
  para a opção valer.
- Nenhum código de saída novo nesta etapa.

## Comportamento com `--imagery cbers`

- A busca olha o arquivo inteiro do INPE desde 2023 (sem janela de doze
  meses), só para a área de detalhe. A nuvem de cada candidata é
  **estimada** da miniatura publicada pelo catálogo; `--max-cloud` vale
  sobre a estimativa. Candidata sem miniatura utilizável é descartada.
- Cena escolhida: menor nuvem estimada que cobre a área pela geometria,
  par complementar ou mosaico guloso como hoje; empate de nuvem estimada
  prefere a cena mais recente.
- A janela da cena é lida pelo GDAL via `/vsicurl/` (só a área, nunca a
  cena inteira), com timeout/retry mais folgados que os do Sentinel-2.
- A imagem recebe a correção de cor (stretch de percentis 2–98% por canal
  + saturação 1,6×) antes de as feições serem desenhadas. Canvas, zoom e
  formato dos tiles não mudam (PNG sem perda, zoom 11–17 pela resolução).
- Atribuição nos metadados do MBTiles de detalhe:
  `Imagem CBERS-4A/WPM © INPE (CC BY 4.0)` (+ `© OpenStreetMap
  contributors` fora do estilo `satellite`). Procedência no registro
  nomeia CBERS-4A, a cena e a data.

## Fallback declarado

Sem cena CBERS utilizável — área fora da extensão que o arquivo declara, nenhuma cena
cobrindo, nuvem estimada acima de `--max-cloud` em todas, ou catálogo do
INPE inacessível/ilegível — o detalhe é construído com Sentinel-2:

- o resumo traz `Warning:` nomeando o motivo e dizendo que o detalhe usa
  Sentinel-2;
- a procedência registrada é a do Sentinel-2 usado, com a nota de que
  CBERS foi pedido e não havia cena utilizável;
- a saída é código **0** (o mapa foi construído e registrado);
- interrupção do usuário nunca vira fallback (código 64, como hoje);
- se nem o Sentinel-2 cobrir a área, código **62**, como hoje.

## Resumo

Com mapa base construído, o resumo ganha a fonte pedida e marca a nuvem
estimada. Exemplo (detalhe CBERS, entorno Sentinel-2):

```console
Area: lat -13.5664 to -13.3385, lon -40.0543 to -39.8199
Style: hybrid
Imagery: cbers
Scene: CBERS4A_WPM_PCA_RGB321_20261108_197_130 (2026-11-08, about 0.0% cloud, estimated)
Base map registered as "itaquara" (..., covering ...)
Surroundings imagery: S2A_24LUL_20260822_0_L2A
Surroundings map registered as "itaquara-surroundings" (..., covering ...)
Elevation registered as "itaquara-elevation" (..., covering ...)
Warning: the detail map uses CBERS-4A imagery (2026-11-08) and the surroundings Sentinel-2 imagery (2026-08-22); colors may differ where they meet
```

Exemplo de fallback (área fora da extensão que o arquivo declara — o
catálogo responde sem cenas):

```console
Style: hybrid
Imagery: cbers
Scene: S2A_... (2026-..., 3.2% cloud)
...
Warning: no usable CBERS-4A scene for the detail area (no CBERS-4A scene covers the detail area within the cloud limit (the published archive is sparse)); the detail map uses Sentinel-2 imagery instead
```

Cena CBERS com mais de um ano acrescenta aviso de idade. Sem
`--imagery cbers`, o resumo é o de hoje, com a linha `Imagery: sentinel`
acrescentada quando há mapa base.
