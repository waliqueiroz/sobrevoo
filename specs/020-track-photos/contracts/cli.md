# Contrato de CLI: fotos no trajeto (`--photos`)

**Feature**: `020-track-photos` | **Data**: 2026-12-25

Nenhum comando novo: quatro flags novas, compartilhadas pelos comandos que
desenham o voo. Os contratos existentes de `fly`, `render frame` e
`render all` permanecem válidos — com os acréscimos documentados
neste arquivo, e com o arquivo de plano subindo para `format_version` 4
(plano antigo recusado como versão não suportada, código 18, como já
acontece hoje com versão desconhecida).

```text
sobrevoo fly <track.gpx> --output <video.mp4> [--photos <dir-ou-arquivo>]...
    [--photo-mode overlay|pause] [--photo-duration <segundos>]
    [--photo-time-shift <duração>] ...
sobrevoo render frame <plan-file> <slice-file> --number <n> --output <frame.png>
    [--photos <dir-ou-arquivo>]... [--photo-mode overlay|pause]
    [--photo-duration <segundos>] [--photo-time-shift <duração>] ...
sobrevoo render all <plan-file> <slice-file> --output <frames-directory>
    [--photos <dir-ou-arquivo>]... [--photo-mode overlay|pause]
    [--photo-duration <segundos>] [--photo-time-shift <duração>] ...
sobrevoo video <plan-file> <frames-directory> --output <video.mp4> ...
```

Em `fly`, `render frame` e `render all` as fotos são desenhadas (pinos e
cartões). O `video`, que só junta quadros já desenhados, não tem flags de
foto (`--photos` nele é flag desconhecida, erro de uso código 2): cada
quadro desenhado carrega na sua marca quantos quadros o conjunto tem, e é
assim que uma sequência do modo `pause`, mais longa que o plano, é
reconhecida como a certa — sem reler nem decodificar as fotos, e sem uma
flag esquecida quebrar a contagem. Um conjunto cortado no fim, misturado
ou com contagens discordantes continua recusado; quadros desenhados antes
de a marca carregar a contagem valem pela contagem do plano, e um
conjunto desses mais longo que o plano é recusado orientando redesenhar
com `render all --overwrite`. Erro de flag (flag desconhecida) é erro de
uso (código 2), pelo mesmo `SetFlagErrorFunc` dos outros comandos.
Interrupção (Ctrl+C/`SIGTERM`) usa o mesmo `interruptContext` de hoje.

## Flags

| Flag | Formato | Padrão | Efeito |
|---|---|---|---|
| `--photos <dir-ou-arquivo>` | caminho, repetível | — (sem fotos) | Fotos do passeio a incluir. Uma pasta contribui com os JPEG/PNG diretamente dentro dela (sem recursão, extensão sem diferenciar maiúsculas); um arquivo, consigo mesmo. A mesma foto apontada duas vezes entra uma vez (FR-001). |
| `--photo-mode` | `overlay` \| `pause` | `overlay` (configuração) | `overlay`: cartão sobre o voo em movimento, sem mudar a duração. `pause`: voo congelado no instante de cada foto, vídeo mais longo pela soma das pausas (FR-011, FR-012). Exige `--photos`. |
| `--photo-duration <segundos>` | número > 0 | `1.6` no `overlay`, `2` no `pause` (configuração) | Quanto tempo o cartão fica (`overlay`) ou a pausa dura (`pause`) (FR-018). Exige `--photos`. |
| `--photo-time-shift <duração>` | duração com sinal (ex. `+1h`, `--photo-time-shift=-90s`) | `0` | Correção de relógio de câmera fora da hora, somada antes do casamento somente às fotos cuja hora veio da hora de parede local (sem `OffsetTimeOriginal` utilizável e sem carimbo GPS); horas ancoradas pelo offset ou pelo GPS ficam intactas (FR-003). Exige `--photos`. |

`--photo-mode`, `--photo-duration` ou `--photo-time-shift` sem
`--photos` é erro de uso
(código 2): ajustar fotos que não foram pedidas é quase certamente um
esquecimento da flag `--photos`, e ignorar em silêncio esconderia isso.

## O que entra, o que é descartado

De cada foto são lidos a hora EXIF e o GPS EXIF quando houver; a
orientação EXIF é aplicada. A hora é resolvida nesta ordem:
`DateTimeOriginal` no `OffsetTimeOriginal` utilizável; senão o carimbo
GPS (`GPSDateStamp`/`GPSTimeStamp`, gravado em UTC) utilizável, inclusive
sem `DateTimeOriginal`; senão a hora de parede no fuso horário local da
máquina. `--photo-time-shift` é somado antes do casamento somente à
hora resolvida pela hora de parede local; a ancorada pelo offset e a do
carimbo GPS já são absolutas e ficam intactas. Só JPEG e PNG são
decodificados.

| Situação | Resultado |
|---|---|
| Hora dentro do intervalo da atividade (extremos incluídos) | A foto entra: pino no GPS dela, ou onde o marcador estava naquele instante; cartão no instante da foto. |
| Hora fora do intervalo da atividade | Aviso e descarte; o comando segue com as demais e termina em sucesso. |
| Sem hora EXIF utilizável (ausente ou ilegível) | Aviso e descarte — posição nunca é inventada do nome ou da data do arquivo. |
| JPEG/PNG corrompido, que não decodifica | Aviso e descarte, como acima. |
| Arquivo não JPEG/PNG dentro de uma pasta (vídeo, HEIC, texto) | Ignorado em silêncio — a pasta pode ter o resto do passeio. |
| Arquivo não suportado apontado explicitamente (por exemplo `.heic`) | Erro nomeando o arquivo e sugerindo converter para JPEG (código 69). |
| Caminho `--photos` que não existe | Erro nomeando o caminho (código 69). |
| Todas as fotos descartadas | Voo sem fotos, um aviso por foto, código de saída 0. |
| Cartão sem espaço no fim do voo no modo `overlay` (a fila empurrou para além do último quadro, ou deixou menos que os fades e um quadro em opacidade total) | Aviso nomeando a foto e sugerindo `--photo-mode pause` ou `--photo-duration` menor; a foto fica de fora (sem pino, fora da contagem de posicionadas) e o comando segue. No `pause` isso não acontece: a pausa alonga o vídeo. |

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
| `--photo-mode` desconhecido, `--photo-duration` não numérica, não positiva ou não finita, ou `--photo-time-shift` que não é uma duração válida (FR-003, FR-018); a mensagem lista os modos aceitos | `domain.ErrInvalidPhotoOptions` | `67` |
| `--photos` sobre plano sem referência de relógio — trajeto sem horários utilizáveis (FR-005) | `domain.ErrPhotosRequireClock` | `68` |
| Caminho `--photos` inexistente, ou arquivo apontado explicitamente em formato não suportado, HEIC inclusive (FR-002, FR-006) | `domain.ErrPhotoPathInvalid` | `69` |
| `--photo-mode`/`--photo-duration`/`--photo-time-shift` sem `--photos`; flag desconhecida | erro de uso da CLI | `2` |
| Plano de `format_version` anterior a 4 (FR-004) | `domain.ErrPlanFormatVersionUnsupported` (existente) | `18` |
| `render frame --number` fora dos quadros de saída | `domain.ErrFrameOutOfRange` (existente) | `33` |
| Sequência de quadros incompleta, misturada ou com contagens discordantes na marca — por exemplo um conjunto `pause` cortado no fim (FR-016) | sentinelas existentes de verificação de sequência | códigos existentes |
| Diretório de quadros com conjunto de outras fotos/modo/duração, sem `--overwrite` (FR-017) | `domain.ErrFrameSetConflict` (existente) | `37` |
| Interrompido pelo usuário (Ctrl+C/`SIGTERM`) | sentinelas existentes de interrupção | códigos existentes |

## Códigos de saída novos

| Código | Erro sentinela | Quando |
|---|---|---|
| `67` | `ErrInvalidPhotoOptions` | Modo desconhecido ou duração inválida. |
| `68` | `ErrPhotosRequireClock` | Fotos sobre plano sem relógio. |
| `69` | `ErrPhotoPathInvalid` | Caminho inexistente ou formato não suportado apontado. |

Nenhum código existente muda de significado. Os códigos novos seguem a
sequência dos códigos existentes (até 66, da etapa 019), um por sentinela novo, como manda a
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
