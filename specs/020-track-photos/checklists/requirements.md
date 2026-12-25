# Specification Quality Checklist: Fotos no Trajeto

**Purpose**: Validate specification completeness and quality before proceeding to planning
**Created**: 2026-12-25
**Feature**: [spec.md](../spec.md)

## Content Quality

- [x] No implementation details (languages, frameworks, APIs)
- [x] Focused on user value and business needs
- [x] Written for non-technical stakeholders
- [x] All mandatory sections completed

## Requirement Completeness

- [x] No [NEEDS CLARIFICATION] markers remain
- [x] Requirements are testable and unambiguous
- [x] Success criteria are measurable
- [x] Success criteria are technology-agnostic (no implementation details)
- [x] All acceptance scenarios are defined
- [x] Edge cases are identified
- [x] Scope is clearly bounded
- [x] Dependencies and assumptions identified

## Feature Readiness

- [x] All functional requirements have clear acceptance criteria
- [x] User scenarios cover primary flows
- [x] Feature meets measurable outcomes defined in Success Criteria
- [x] No implementation details leak into specification

## Notes

- Nenhum item pendente. As decisões que poderiam bloquear o planejamento
  (dois modos com `overlay` padrão e durações dos protótipos, posicionamento
  pela hora EXIF cruzada com `ActivityStart` e pelo GPS quando houver,
  descarte com aviso em vez de posição inventada, fila de cartões,
  agrupamento de ~25 m, pino sem linha de ligação, HEIC fora de escopo,
  plano antigo recusado com a subida de formato 3 → 4, sem `--photos`
  saída idêntica e `RenderVersion` intacta) foram fechadas com o usuário
  sobre protótipos validados em 2026-12-25 e estão nas Clarifications da
  spec.
- Os nomes EXIF (`DateTimeOriginal`, `OffsetTimeOriginal`), dos formatos
  (JPEG, PNG, HEIC) e das flags aparecem na spec porque são a decisão de
  produto — de onde a foto tira hora e lugar, e o que o usuário aponta —,
  não detalhe de implementação; o parser, a linha do tempo e o desenho
  ficam no `research.md`/`data-model.md`.
- Limitações assumidas e documentadas na spec, não lacunas: HEIC fora de
  escopo, hora sem offset lida no fuso local da máquina, atraso da fila de
  cartões no modo `overlay`, cartão cortado pelo fim do vídeo quando a
  fila estoura, e pasta lida só no primeiro nível.
