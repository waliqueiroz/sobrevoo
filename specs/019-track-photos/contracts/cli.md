# Contrato de CLI: fotos no trajeto (`--photos`)

**Feature**: `019-track-photos` | **Data**: 2026-12-25

Nenhum comando novo: três flags novas, compartilhadas pelos comandos que
desenham ou juntam o voo. Os contratos existentes de `fly`, `render frame`,
`render all` e `video` permanecem válidos — com os acréscimos documentados
neste arquivo, e com o arquivo de plano subindo para `format_version` 4
(plano antigo recusado como versão não suportada, código 18, como já
acontece hoje com versão desconhecida).

```text
sobrevoo fly <track.gpx> --output <video.mp4> [--photos <dir-ou-arquivo>]...
    [--photo-mode overlay|pause] [--photo-duration <segundos>] ...
sobrevoo render frame <plan-file> <slice-file> --number <n> --output <frame.png>
    [--photos <dir-ou-arquivo>]... [--photo-mode overlay|pause]
    [--photo-duration <segundos>] ...
sobrevoo render all <plan-file> <slice-file> --output <frames-directory>
    [--photos <dir-ou-arquivo>]... [--photo-mode overlay|pause]
    [--photo-duration <segundos>] ...
sobrevoo video <plan-file> <frames-directory> --output <video.mp4>
    [--photos <dir-ou-arquivo>]... [--photo-mode overlay|pause]
    [--photo-duration <segundos>] ...
```

Em `fly`, `render frame` e `render all` as fotos são desenhadas (pinos e
cartões). Em `video`, que só junta quadros já desenhados, as flags servem
só para calcular quantos quadros a sequência deve ter — é assim que uma
sequência do modo `pause`, mais longa que o plano, é reconhecida como a
certa. Erro de flag (flag desconhecida, valor não numérico) é erro de uso
(código 2), pelo mesmo `SetFlagErrorFunc` dos outros comandos. Interrupção
(Ctrl+C/`SIGTERM`) usa o mesmo `interruptContext` de hoje.

## Flags

| Flag | Formato | Padrão | Efeito |
|---|---|---|---|
| `--photos <dir-ou-arquivo>` | caminho, repetível | — (sem fotos) | Fotos do passeio a incluir. Uma pasta contribui com os JPEG/PNG diretamente dentro dela (sem recursão, extensão sem diferenciar maiúsculas); um arquivo, consigo mesmo. A mesma foto apontada duas vezes entra uma vez (FR-001). |
| `--photo-mode` | `overlay` \| `pause` | `overlay` (configuração) | `overlay`: cartão sobre o voo em movimento, sem mudar a duração. `pause`: voo congelado no instante de cada foto, vídeo mais longo pela soma das pausas (FR-011, FR-012). Exige `--photos`. |
| `--photo-duration <segundos>` | número > 0 | `1.6` no `overlay`, `2` no `pause` (configuração) | Quanto tempo o cartão fica (`overlay`) ou a pausa dura (`pause`) (FR-018). Exige `--photos`. |

`--photo-mode` ou `--photo-duration` sem `--photos` é erro de uso
(código 2): ajustar fotos que não foram pedidas é quase certamente um
esquecimento da flag `--photos`, e ignorar em silêncio esconderia isso.

## O que entra, o que é descartado

De cada foto são lidos a hora EXIF (`DateTimeOriginal`, com
`OffsetTimeOriginal` quando houver; sem ele, a hora de parede vale no fuso
horário local da máquina) e o GPS EXIF quando houver; a orientação EXIF é
aplicada. Só JPEG e PNG são decodificados.

| Situação | Resultado |
|---|---|
| Hora dentro do intervalo da atividade (extremos incluídos) | A foto entra: pino no GPS dela, ou onde o marcador estava naquele instante; cartão no instante da foto. |
| Hora fora do intervalo da atividade | Aviso e descarte; o comando segue com as demais e termina em sucesso. |
| Sem hora EXIF utilizável (ausente ou ilegível) | Aviso e descarte — posição nunca é inventada do nome ou da data do arquivo. |
| JPEG/PNG corrompido, que não decodifica | Aviso e descarte, como acima. |
| Arquivo não JPEG/PNG dentro de uma pasta (vídeo, HEIC, texto) | Ignorado em silêncio — a pasta pode ter o resto do passeio. |
| Arquivo não suportado apontado explicitamente (por exemplo `.heic`) | Erro nomeando o arquivo e sugerindo converter para JPEG (código 68). |
| Caminho `--photos` que não existe | Erro nomeando o caminho (código 68). |
| Todas as fotos descartadas | Voo sem fotos, um aviso por foto, código de saída 0. |

## Saída (avisos, em `stderr`)

Um aviso por foto descartada, em inglês, prefixado com `Warning:` — o mesmo
prefixo dos avisos que já existem —, sem mudar o código de saída. Os
avisos aparecem uma vez por execução, também no `fly` (não duplicados
entre desenho e vídeo):

```text
Warning: photo IMG_2041.jpg was taken outside the activity (2026-12-20 09:14:02, activity 2026-12-25 10:00:34 to 10:59:55); skipped
Warning: photo screenshot.png has no usable EXIF time; skipped
Warning: photo IMG_2050.jpg could not be decoded; skipped
```

## Saída (sucesso, em `stdout`)

Os resumos de hoje, sem linha nova: o que as fotos mudam já aparece nos
números que os resumos mostram — no modo `pause`, a contagem de quadros e a
duração do vídeo incluem as pausas; no `overlay`, são as de sempre. Sem
`--photos`, a saída é byte a byte a de hoje.

`render frame --number <n>` com fotos numera **quadros de saída**: no modo
`pause`, há mais números que quadros do plano, e os números das pausas
desenham o quadro congelado com o cartão no estado daquele instante. Sem
fotos, `--number` é o número do plano, como hoje.

**Código de saída**: `0`, inclusive com fotos descartadas.

## Saída (erro)

A mensagem vai para `stderr`, prefixada com `error: `, como nos outros
comandos. Toda recusa da tabela abaixo acontece **antes de desenhar
qualquer quadro**:

```text
error: photos need a track with a clock: this plan's marker advances by distance, so no photo instant can be placed on the flight
error: photo file "IMG_2060.HEIC" is not a JPEG or PNG photo; convert it to JPEG and try again
error: photos path "fotos-do-pedal" does not exist
```

| Cenário | Erro sentinela do domínio | Código de saída |
|---|---|---|
| `--photo-mode` desconhecido, ou `--photo-duration` não positiva/não finita (FR-018); a mensagem lista os modos aceitos | `domain.ErrInvalidPhotoConfig` | `66` |
| `--photos` sobre plano sem referência de relógio — trajeto sem horários utilizáveis (FR-005) | `domain.ErrPhotosRequireClock` | `67` |
| Caminho `--photos` inexistente, ou arquivo apontado explicitamente em formato não suportado, HEIC inclusive (FR-002, FR-006) | `domain.ErrPhotoPathInvalid` | `68` |
| `--photo-mode`/`--photo-duration` sem `--photos`; flag desconhecida ou valor malformado | erro de uso da CLI | `2` |
| Plano de `format_version` anterior a 4 (FR-004) | `domain.ErrPlanFormatVersionUnsupported` (existente) | `18` |
| `render frame --number` fora dos quadros de saída | `domain.ErrFrameOutOfRange` (existente) | `33` |
| Sequência de quadros com contagem diferente da esperada — por exemplo quadros do modo `pause` juntados sem as flags de foto no `video`, ou vice-versa (FR-016) | sentinelas existentes de verificação de sequência | códigos existentes |
| Diretório de quadros com conjunto de outras fotos/modo/duração, sem `--overwrite` (FR-017) | `domain.ErrFrameSetConflict` (existente) | `37` |
| Interrompido pelo usuário (Ctrl+C/`SIGTERM`) | sentinelas existentes de interrupção | códigos existentes |

## Códigos de saída novos

| Código | Erro sentinela | Quando |
|---|---|---|
| `66` | `ErrInvalidPhotoConfig` | Modo desconhecido ou duração inválida. |
| `67` | `ErrPhotosRequireClock` | Fotos sobre plano sem relógio. |
| `68` | `ErrPhotoPathInvalid` | Caminho inexistente ou formato não suportado apontado. |

Nenhum código existente muda de significado. Os códigos novos seguem a
sequência dos da etapa 018 (59–65), um por sentinela novo, como manda a
convenção de `exit_code.go`.

## Arquivo de plano: `format_version` 4

O plano passa a guardar o instante absoluto do primeiro ponto da atividade,
no resumo:

```json
{
  "format_version": 4,
  "parameters": { "...": "..." },
  "summary": {
    "...": "...",
    "time_reference": "clock",
    "activity_start": "2026-12-25T13:00:34Z"
  },
  "frames": [ "..." ]
}
```

`activity_start` é um instante RFC 3339 (com nanossegundos quando houver),
ou `null` quando a referência é distância. Um arquivo de versão 3 ou
anterior é recusado com a mensagem e o código de sempre — "camera plan
file format version is not supported: found 3, accepted: 4; generate the
plan again with 'sobrevoo plan'" (código 18) —, com ou sem `--photos`.
