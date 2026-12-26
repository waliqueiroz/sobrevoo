# Especificação de Funcionalidade: Imagem CBERS-4A no `geodata build`

**Branch da Funcionalidade**: `021-cbers-imagery`

**Criado em**: 2026-12-26

**Status**: Implementada nesta branch; decisão e desenho validados com o usuário sobre prévia e vídeo completo de teste em 2026-12-25

**Entrada**: Descrição do usuário: "Vigésima primeira etapa do Sobrevoo. O `geodata build` (etapa 018) constrói o mapa base com imagem Sentinel-2 (10 m/px), que de perto é suave. O CBERS-4A do INPE publica, como dado aberto, imagem fusionada de 2 m/px da extensão que o arquivo declara — cinco vezes a resolução — e um teste com o trajeto real de Itaquara/BA (prévia de quadros e vídeo completo em 540×960, 2026-12-25) mostrou o ganho de textura perto do trajeto, ao custo de cor crua lavada que exige correção, artefatos de fusão e um arquivo de cenas esparso sem metadado de nuvem. O usuário decidiu: 'Acho legal ter essa segunda opção na configuração da ferramenta. O sentinel segue como padrão.' Esta etapa acrescenta ao `geodata build` a opção explícita `--imagery sentinel|cbers`, com `sentinel` como padrão: sem a opção, comportamento e saída são os de hoje. Com `--imagery cbers`, o mapa de detalhe é construído da imagem CBERS-4A/WPM fusionada do INPE, com correção de cor embutida, e o mapa de entorno continua Sentinel-2. Quando não há cena CBERS utilizável — fora da extensão que o arquivo declara, arquivo esparso, nuvem estimada acima do limite ou catálogo inacessível — a construção não falha nem finge: ela cai para o Sentinel-2 com aviso bem visível no resumo e procedência verdadeira no registro. Nenhuma redução de qualidade é aceitável em troca da funcionalidade, e tamanho de arquivo não é problema. A rede continua sendo só a do comando de preparação explicitamente invocado (emenda 1.4.0 da constituição); nenhum outro comando acessa a rede, nenhuma chave ou conta é exigida, e nenhum tile pronto de provedor nenhum é baixado — a imagem é dado bruto aberto composto localmente, como a do Sentinel-2."

## Clarifications

### Session 2026-12-25/26 (teste real e decisão do usuário)

- Q: O CBERS-4A vira o padrão, entra como opção, ou não entra? → A: Entra
  como **segunda opção explícita** (`--imagery cbers`); o Sentinel-2 segue
  como padrão automático. Decisão do usuário depois de julgar a prévia de
  quadros e o vídeo completo de teste do trajeto de Itaquara: o ganho de
  nitidez perto do trajeto vale a opção, mas o arquivo esparso, a cor que
  exige tratamento e os artefatos de fusão não sustentam trocar o padrão.
- Q: A opção vale para quais estilos e alvos? → A: Para os estilos que usam
  imagem de satélite (`hybrid` e `satellite`) construindo mapa base.
  `--imagery cbers` com `--style map` — que não usa imagem nenhuma — é
  recusado como pedido inválido, com mensagem que diz o porquê, em vez de
  ser ignorado em silêncio: quem pediu CBERS espera imagem CBERS, e um mapa
  sem imagem não pode fingir que atendeu. O mesmo vale para
  `--only elevation`, onde não há mapa para a imagem entrar. Recusa é do
  domínio (`ErrInvalidBuildRequest`, código 59, o mesmo das outras
  combinações inválidas do build), antes de baixar qualquer coisa.
- Q: E o mapa de entorno? → A: Continua **Sentinel-2**, como na prévia
  aprovada. O entorno cobre a área inteira que o voo padrão enxerga, que
  cruzaria bordas de cena CBERS (pegada de ~112×115 km) com frequência, e
  é visto de longe, onde 2 m não aparece. A costura entre detalhe CBERS e
  entorno Sentinel — fontes, datas e cores diferentes — é declarada: o
  resumo avisa que as duas imagens são de fontes distintas e que a cor pode
  mudar na borda do detalhe, e a procedência de cada mapa registrado diz a
  sua fonte verdadeira.
- Q: E quando não há cena CBERS utilizável? → A: **Fallback declarado para
  o Sentinel-2**, nunca silencioso e nunca falha por isso. Vale para: área
  fora da extensão que o arquivo declara (a cobertura do arquivo), nenhuma cena cobrindo a
  área de detalhe, todas as candidatas com nuvem estimada acima de
  `--max-cloud`, e catálogo do INPE inacessível ou ilegível. O resumo traz
  um aviso nomeando o motivo e dizendo que o detalhe foi construído com
  Sentinel-2; a procedência registrada é a do Sentinel-2, com a nota de que
  CBERS foi pedido e não havia cena utilizável. Justificativa: quem pediu
  nitidez prefere um mapa construído e honesto a um build que falha depois
  de já ter construído e registrado o relevo — desde que a verdade esteja
  no resumo e no registro, e ele possa repetir o build quando houver cena.
  Interrupção do usuário nunca vira fallback: `Ctrl+C` continua
  interrompendo. Se nem o Sentinel-2 cobrir a área, a recusa é a de sempre
  (`ErrNoSceneFound`, código 62).
- Q: Como escolher cena sem metadado de nuvem? → A: O catálogo do INPE não
  publica `eo:cloud_cover` (é `null` em todas as cenas conferidas). A
  ferramenta estima a nuvem de cada candidata a partir da miniatura
  (thumbnail) que o próprio catálogo publica: recorta a janela da área de
  detalhe na miniatura e mede a fração de pixels brilhantes e pouco
  saturados — nuvem sobre a paisagem lavada do produto cru. No caso real,
  a estimativa separou a cena limpa de 2026-11-08 (~0%) da de 2026-10-08,
  com cúmulos sobre a cidade (~5%). `--max-cloud` passa a valer sobre essa
  estimativa, e o resumo marca o número como estimado. Entre candidatas
  dentro do limite, vale a regra de sempre — menor nuvem primeiro, mosaico
  guloso se uma só não cobre —, com a mais recente vencendo o empate de
  nuvem estimada. Como o arquivo é esparso (sobre Itaquara, 5 cenas desde
  2023, com um buraco de ~17 meses), a busca não se limita aos últimos
  doze meses como a do Sentinel-2: ela olha o arquivo inteiro, e uma cena
  com mais de um ano gera aviso de idade no resumo.
- Q: A cor crua lavada/arroxeada entra como está? → A: Não. A correção
  calibrada no teste aprovado entra embutida, só para a fonte CBERS:
  stretch de percentis 2–98% por canal, depois saturação de 1,6× em torno
  da luminância. As constantes são nomeadas e testadas. Os artefatos de
  fusão (franjas azuladas/magenta em vegetação escura) permanecem — são do
  produto, não da correção — e são declarados na spec e no README.
- Q: Canvas e tiles mudam para aproveitar os 2 m? → A: Não mudam. O canvas
  continua a 1,5 m/px com teto de 10000 px por lado e os tiles PNG de
  zoom 11 até no máximo 17, seguindo a resolução real do canvas — o mesmo
  desenho do Sentinel-2, já mais fino que os 2 m nativos da fonte, então
  nada da imagem é descartado perto do trajeto. Tile continua PNG sem
  perda: trocar para JPEG seria redução de qualidade para economizar
  arquivo, o que a regra do usuário proíbe (tamanho de arquivo não é
  problema). O MBTiles de detalhe CBERS pesa mais que o Sentinel — a
  textura de 2 m tem mais entropia — e isso é aceito e documentado.
- Q: Isso mexe na constituição? → A: Não precisa de emenda. A exceção da
  emenda 1.4.0 já cobre o comando de preparação explicitamente invocado
  baixando dados abertos sem chave nem conta para arquivos locais
  registrados; a imagem CBERS-4A é exatamente isso, de um segundo catálogo
  aberto (INPE, licença CC BY 4.0, atribuição gravada no mapa e na
  procedência). O host novo, `data.inpe.br`, é declarado aqui e no plano.
  Nenhum outro comando acessa a rede e nenhum tile pronto é baixado: a
  janela da cena é dado bruto (COG) lido pelo GDAL via `/vsicurl/`, como a
  do Sentinel-2.

## Cenários de Usuário e Testes *(obrigatório)*

### História de Usuário 1 - Construir o detalhe com imagem CBERS-4A de 2 m (Prioridade: P1)

Como usuário do Sobrevoo no Brasil, quero poder pedir
`geodata build trajeto.gpx --name regiao --imagery cbers` e receber o mapa
de detalhe construído da imagem CBERS-4A de 2 m — ruas, telhados e textura
do terreno resolvidos perto do trajeto — com a cor corrigida, as ruas do
OpenStreetMap desenhadas por cima no estilo `hybrid`, o entorno como sempre,
e tudo registrado com procedência e atribuição verdadeiras.

**Por que esta prioridade**: é o valor central da etapa e a decisão do
usuário sobre o teste real. Sozinha, já entrega a segunda opção completa.

**Teste Independente**: construir, com `--imagery cbers`, o mapa do trajeto
real de Itaquara e conferir: cena escolhida é a limpa de 2026-11-08, quadro
de conferência comparável à prévia aprovada, procedência e atribuição do
INPE no registro e nos metadados, entorno Sentinel-2.

**Cenários de Aceitação**:

1. **Dado** um trajeto dentro da extensão do arquivo com cena CBERS limpa cobrindo a
   área de detalhe, **quando** o usuário constrói com `--imagery cbers`,
   **então** o mapa de detalhe usa a imagem CBERS-4A corrigida, o resumo
   nomeia a cena, a data e a nuvem estimada, e o registro guarda a
   procedência CBERS-4A.
2. **Dado** o mesmo trajeto, **quando** o usuário constrói sem `--imagery`
   (ou com `--imagery sentinel`), **então** o comportamento e a saída são
   os de hoje, Sentinel-2 no detalhe e no entorno.
3. **Dado** `--imagery cbers --style satellite`, **quando** constrói,
   **então** o detalhe é só a imagem CBERS corrigida, sem feições
   desenhadas, como o estilo já faz com o Sentinel-2.

### História de Usuário 2 - Nunca ficar sem mapa nem ser enganado (Prioridade: P1)

Como usuário que pediu CBERS, quero que, se não houver cena utilizável —
fora da extensão que o arquivo declara, arquivo esparso, nuvem acima do limite, catálogo
fora do ar —, a construção ainda entregue o mapa com Sentinel-2, dizendo
claramente no resumo que caiu para o Sentinel e por quê, e registrando a
procedência verdadeira, para eu decidir se repito o build depois.

**Por que esta prioridade**: o arquivo CBERS é esparso por natureza; sem
fallback declarado, a opção nova falharia justamente nos casos comuns e
empurraria o usuário de volta ao padrão sem aprender nada.

**Teste Independente**: construir com `--imagery cbers` um trajeto fora da
extensão que o arquivo declara e conferir o aviso de fallback, a procedência Sentinel-2 com
a nota do pedido, e o mapa construído normalmente.

**Cenários de Aceitação**:

1. **Dado** um trajeto fora da extensão que o arquivo declara, **quando** constrói com
   `--imagery cbers`, **então** o detalhe é Sentinel-2, o resumo avisa o
   fallback e o motivo, e a procedência diz Sentinel-2 com a nota de que
   CBERS foi pedido.
2. **Dado** um trajeto coberto só por cenas CBERS com nuvem estimada acima
   de `--max-cloud`, **quando** constrói com `--imagery cbers`, **então**
   vale o mesmo fallback declarado.
3. **Dado** o catálogo do INPE inacessível, **quando** constrói com
   `--imagery cbers`, **então** vale o mesmo fallback declarado — mas uma
   interrupção do usuário durante a busca continua interrompendo o build,
   sem fallback.
4. **Dado** `--imagery cbers --style map` ou `--only elevation`, **quando**
   o usuário pede, **então** o pedido é recusado antes de baixar qualquer
   coisa, com mensagem que explica que ali não há imagem para a opção
   valer.

### História de Usuário 3 - Saber o que está olhando (Prioridade: P2)

Como usuário, quero que o resumo e o `geodata list` digam de qual fonte,
cena e data cada mapa veio, que a nuvem do CBERS é estimada, quando a cena
é antiga, e que detalhe e entorno são de fontes diferentes — para julgar a
costura de cor e a idade da imagem sem adivinhar.

**Teste Independente**: construir o caso real e ler o resumo e o
`geodata list`: fonte pedida, cena e nuvem estimada do detalhe, imagem do
entorno, aviso de fontes distintas, procedências verdadeiras.

**Cenários de Aceitação**:

1. **Dado** um build com detalhe CBERS e entorno Sentinel-2, **quando** o
   resumo é impresso, **então** ele nomeia as duas fontes e avisa que a cor
   pode mudar na borda do detalhe.
2. **Dado** uma cena CBERS com mais de um ano, **quando** ela é usada,
   **então** o resumo avisa a idade da cena.
3. **Dado** um mapa de detalhe CBERS registrado, **quando** o usuário roda
   `geodata list`, **então** a procedência mostra CBERS-4A, a cena e a data.

### Casos de Borda

- Área de detalhe cruzando a borda de uma cena CBERS: o mosaico guloso de
  sempre combina cenas vizinhas, a de menor nuvem estimada pintando por
  cima; se nem o mosaico cobre, fallback declarado.
- Área parcialmente fora da extensão que o arquivo declara: a busca acontece mesmo assim; a
  cobertura decide — cena que cobre, usa; que não cobre, fallback.
- Miniatura de uma candidata ilegível ou inacessível: a candidata é
  descartada (sem estimativa não há como respeitar `--max-cloud`), com
  timeout próprio por miniatura e parada após três falhas seguidas; se
  nenhuma candidata deu estimativa, o motivo do fallback é o catálogo
  inacessível — nunca "nenhuma cena dentro do limite de nuvem" quando
  nenhuma nuvem foi estimada. O timeout da miniatura é uma falha contada
  como qualquer outra, nunca uma interrupção do build: quem interrompe é
  só o usuário, e só a interrupção dele não cai no fallback.
- Servidor do INPE lento nos range requests da janela: timeout e retry do
  GDAL mais folgados para a fonte CBERS, progresso honesto por estágio
  nomeando a cena sendo lida; a cena inteira (5,44 GB) nunca é baixada —
  só a janela da área, via `/vsicurl/`.
- Cena CBERS muito antiga é a única limpa: usa, com aviso de idade — o
  arquivo esparso não sustenta exigir cena recente.
- `--max-cloud 0` com CBERS: só cena com estimativa zero entra; sem ela,
  fallback declarado, como qualquer outro limite.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O `geodata build` MUST aceitar `--imagery sentinel|cbers`,
  com `sentinel` como padrão vindo da configuração, ao lado das demais
  opções do comando. Valor desconhecido é pedido inválido do domínio
  (`ErrInvalidBuildRequest`, código 59), como estilo ou rótulos
  desconhecidos.
- **FR-002**: Sem `--imagery cbers`, o comportamento, as saídas e os
  arquivos construídos MUST ser os de hoje: Sentinel-2 no detalhe e no
  entorno, mesmas recusas, mesmos códigos de saída — inclusive a escolha
  de cena em empate de nuvem medida, que continua pela ordem de ID; o
  desempate pela cena mais recente vale só para nuvem estimada.
- **FR-003**: `--imagery cbers` com `--style map` ou com alvo que não
  constrói mapa base (`--only elevation`) MUST ser recusado como pedido
  inválido, antes de qualquer download, com mensagem que explica o porquê.
- **FR-004**: Com `--imagery cbers` e estilo com imagem, o mapa de detalhe
  MUST ser construído da imagem CBERS-4A/WPM fusionada (2 m) do catálogo
  STAC do INPE, sem chave nem conta, lida como dado bruto aberto pelo GDAL
  via `/vsicurl/` — só a janela da área, nunca a cena inteira, nunca tile
  pronto de provedor nenhum.
- **FR-005**: O mapa de entorno MUST continuar Sentinel-2 também com
  `--imagery cbers`, e o resumo MUST avisar que detalhe e entorno são de
  fontes distintas e que a cor pode mudar na borda do detalhe.
- **FR-006**: Quando não houver cena CBERS utilizável para a área de
  detalhe — fora da cobertura do arquivo (a extensão que o arquivo declara), nenhuma cena
  cobrindo, nuvem estimada acima de `--max-cloud` em todas, ou catálogo
  inacessível/ilegível —, a construção MUST cair para o Sentinel-2 no
  detalhe, com aviso no resumo nomeando o motivo e procedência registrada
  verdadeira (Sentinel-2, com a nota de que CBERS foi pedido). Interrupção
  do usuário MUST nunca virar fallback. Se nem o Sentinel-2 cobrir, a
  recusa MUST ser a existente (`ErrNoSceneFound`, código 62). O fallback
  cobre a busca, não a leitura da janela da cena escolhida: se ela
  falhar, o build falha com o erro de download de sempre, nomeando que
  `--imagery sentinel` constrói a mesma área de detalhe — tratar a falha
  de leitura como mais um motivo de fallback fica para uma próxima
  etapa.
- **FR-007**: A seleção de cena CBERS MUST não depender de metadado de
  nuvem do catálogo (inexistente): a nuvem de cada candidata é estimada da
  miniatura publicada pelo catálogo, sobre a janela da área de detalhe;
  `--max-cloud` vale sobre a estimativa; o resumo marca o número como
  estimado. Candidata sem miniatura utilizável é descartada.
- **FR-008**: A busca CBERS MUST olhar o arquivo inteiro desde 2023, sem a
  janela de doze meses do Sentinel-2, porque o arquivo fusionado é esparso;
  cena usada com mais de um ano MUST gerar aviso de idade no resumo.
- **FR-009**: Entre candidatas CBERS dentro do limite, a escolha MUST seguir
  a regra existente — menor nuvem (estimada) que cobre a área, par
  complementar, mosaico guloso de até 25 —, com a cena mais recente
  vencendo o empate de nuvem. A cobertura MUST ser julgada pela geometria
  real da pegada, como hoje.
- **FR-010**: A imagem CBERS MUST receber, antes de as feições serem
  desenhadas, a correção de cor calibrada no teste aprovado: stretch de
  percentis 2–98% por canal e saturação de 1,6×, com constantes nomeadas e
  testadas, aplicada só à fonte CBERS. A imagem Sentinel-2 e o hillshade
  MUST sair exatamente como hoje.
- **FR-011**: Canvas, tiles e qualidade MUST não mudar: canvas Web Mercator
  a 1,5 m/px com o teto de sempre, tiles PNG sem perda de zoom 11 até no
  máximo 17 seguindo a resolução do canvas. Nenhuma redução de qualidade
  perto do trajeto em troca da fonte nova; arquivo maior é aceito.
- **FR-012**: A atribuição CC BY 4.0 do INPE/CBERS-4A MUST ir nos
  metadados do MBTiles de detalhe e a procedência (fonte, cena, data) no
  registro, ao lado da atribuição do OpenStreetMap no estilo `hybrid`. No
  fallback, atribuição e procedência MUST ser as do Sentinel-2 realmente
  usado, com a nota do pedido CBERS na procedência.
- **FR-013**: O resumo do build MUST dizer a fonte de imagem pedida, nomear
  cena, data e nuvem (estimada, quando CBERS) do detalhe, nomear a imagem
  do entorno, e trazer os avisos desta etapa: fallback e motivo, fontes
  distintas na costura, idade da cena. O progresso MUST nomear a cena CBERS
  sendo lida, como já nomeia a Sentinel-2.
- **FR-014**: A rede MUST continuar sendo só a do `geodata build`
  explicitamente invocado: o host novo é `data.inpe.br` (catálogo STAC,
  miniaturas e a janela COG via GDAL), sem chave nem conta. Nenhum outro
  comando acessa a rede; nenhuma emenda constitucional é necessária.
- **FR-015**: Timeout e retry da leitura da janela CBERS MUST ser coerentes
  com o servidor lento do INPE (mais folgados que os do Sentinel-2), sem
  afrouxar os das outras fontes.
- **FR-016**: Nenhum código de saída novo: combinações inválidas usam o 59
  existente, falta de cena o 62, download o 61, interrupção o 64, como hoje.
- **FR-017**: README e CLAUDE.md MUST documentar a opção, o padrão
  Sentinel-2, a cobertura limitada à extensão que o arquivo declara, o arquivo esparso, a nuvem
  estimada, a correção de cor, os artefatos de fusão, o fallback declarado
  e o entorno Sentinel-2.

### Entidades-Chave

- **Fonte de imagem (`ImagerySource`)**: de onde a imagem de satélite do
  detalhe vem — `sentinel` (padrão) ou `cbers`. Faz parte do pedido de
  construção e da cena escolhida, para atribuição, procedência e avisos
  dizerem a verdade mesmo no fallback.
- **Cena de satélite (`SatelliteScene`)**: ganha a fonte e a marca de nuvem
  estimada; o resto — identidade, data, pegada, geometria, endereço da
  imagem — é o de sempre, e a seleção/mosaico existentes valem para as
  duas fontes.

## Critérios de Sucesso *(obrigatório)*

### Resultados Mensuráveis

- **SC-001**: `geodata build --imagery cbers` do trajeto real de Itaquara
  constrói o detalhe da cena limpa de 2026-11-08 e o quadro de conferência
  é comparável à prévia aprovada pelo usuário (nitidez de 2 m, cor
  corrigida, ruas legíveis, sem buracos).
- **SC-002**: O mesmo trajeto sem `--imagery` constrói com Sentinel-2 como
  hoje, e a suíte inteira (`go test ./...`, vet, gofmt, race nos pacotes
  tocados) passa sem regressão.
- **SC-003**: Um trajeto fora da extensão que o arquivo declara com `--imagery cbers`
  constrói o mapa com Sentinel-2, com aviso de fallback e procedência
  verdadeira; `--style map --imagery cbers` é recusado antes de baixar.
- **SC-004**: Resumo e `geodata list` permitem dizer, sem adivinhar, fonte,
  cena, data e nuvem estimada de cada mapa, e os avisos de costura, idade
  e fallback aparecem quando devem.

## Premissas

- O catálogo STAC do INPE (`data.inpe.br/bdc/stac/v1`, coleção
  `CB4A-WPM-PCA-FUSED-1`) continua público, sem login, com asset `tci`
  (COG RGB 2 m) e `thumbnail` por cena, licença CC BY 4.0 — conferido ao
  vivo em 2026-12-25/26. Se o INPE mudar o catálogo, o fallback declarado
  mantém o build funcionando com Sentinel-2.
- A estimativa de nuvem pela miniatura é uma heurística declarada, não uma
  medição: ela ordena candidatas e aplica `--max-cloud` aproximadamente,
  e o resumo diz que o número é estimado.
- Fora de escopo: CBERS no entorno, outras coleções do INPE (multiespectral
  8 m, pancromática crua), correção de cor configurável pelo usuário,
  escolha manual de cena/data, e qualquer mudança no render, no plano ou
  no recorte.
