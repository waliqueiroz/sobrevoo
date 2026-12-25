# Contrato do Arquivo de Plano Exportado — mudanças da versão 4

**Feature**: `020-track-photos` | **Data**: 2026-12-25

Estende `specs/003-camera-path-planning/contracts/plan-file.md` (a
referência completa da estrutura),
`specs/009-frame-overlays/contracts/plan-file-v2.md` (as mudanças da
versão 2) e `specs/014-speed-overlay-block/contracts/plan-file-v3.md`
(as da versão 3). Este arquivo documenta só o que muda:
`format_version` sobe de `3` para `4`, e o resumo ganha um campo novo e
obrigatório — o instante absoluto de início da atividade, necessário
para casar a hora EXIF de uma foto com o relógio do trajeto sem reler o
arquivo GPS (`spec.md` desta etapa, FR-004).

## Estrutura (só o campo novo, em contexto)

```json
{
  "format_version": 4,
  "summary": {
    "...": "campos da versão 3, inalterados",
    "time_reference": "clock",
    "activity_start": "2026-12-25T13:00:34Z"
  },
  "frames": [ "..." ]
}
```

Quando a referência de tempo é distância, o mesmo campo é `null`:

```json
{
  "format_version": 4,
  "summary": {
    "...": "campos da versão 3, inalterados",
    "time_reference": "distance",
    "activity_start": null
  },
  "frames": [ "..." ]
}
```

## Campo novo

| Campo | Tipo | Semântica |
|---|---|---|
| `format_version` | inteiro | Sobe de `3` para `4` — muda porque `summary.activity_start` passa a ser **obrigatório**, algo que uma versão anterior não escreve. Um arquivo `format_version: 3` ou anterior é recusado com `ErrPlanFormatVersionUnsupported` e uma mensagem que orienta a gerar o plano de novo (mesmo sentinela e mesmo código de saída — `18` — que já recusam qualquer versão desconhecida hoje), com ou sem `--photos`. |
| `summary.activity_start` | texto RFC 3339 ou `null` | O instante absoluto do primeiro ponto da atividade — o mesmo ponto do qual `frames[].activity_time_s` já é medido: o instante de um quadro é `activity_start + activity_time_s`. Escrito em UTC, com nanossegundos quando o instante os tem (`2026-12-25T13:00:34.123456789Z`); na leitura, qualquer deslocamento RFC 3339 é aceito e o instante é o mesmo. É `null` exatamente quando `summary.time_reference` é `"distance"` (o trajeto não tem relógio utilizável, então nenhum instante absoluto existe para afirmar — o mesmo tratamento que `activity_time_s` já recebe nesse caso, zerado em todo quadro). Nunca é omitido: ausência do campo não é o mesmo que `null`. |

## Garantias verificáveis novas

1. `summary.activity_start` está sempre presente num arquivo
   `format_version: 4`: texto RFC 3339 quando
   `summary.time_reference == "clock"`, `null` quando é `"distance"`.
   Um arquivo sem o campo, com `null` e referência de relógio, com um
   instante e referência de distância, ou com texto que não é um
   instante RFC 3339, é `ErrPlanFileInvalid` (mesmo padrão que
   `summary.elevation_available` ausente já é hoje).
2. Dois planos que diferem só em `summary.activity_start` produzem
   `CameraPlan.ID()` diferentes — nunca são tratados como o mesmo plano
   por `fly --keep` nem por um recorte ou conjunto de quadros guardado.
3. Um arquivo com `format_version: 3` (ou anterior) nunca é aceito por
   um leitor desta etapa em diante — `ErrPlanFormatVersionUnsupported`,
   antes de qualquer outra validação, como já acontecia nas transições
   anteriores. A mensagem diz a versão encontrada, a aceita e orienta a
   gerar o plano de novo com `sobrevoo plan`.
4. Sem `--photos`, um plano com `activity_start: null` continua
   desenhável exatamente como antes; é só o pedido de fotos sobre ele
   que é recusado (`ErrPhotosRequireClock`, código `68`), porque sem o
   instante absoluto nenhuma foto pode ser casada com o trajeto.

## Compatibilidade

Nenhum campo das versões 1/2/3 muda de tipo, de posição ou de
significado. `sobrevoo plan` (e `fly`, internamente) passa a exportar
sempre `format_version: 4`; não existe uma flag para pedir um formato
antigo. Qualquer plano `.json` gerado antes desta etapa deve ser gerado
de novo antes de ser usado por `render frame`, `render all`, `video` ou
`fly` a partir desta versão da ferramenta.
