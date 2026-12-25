# Especificação de Funcionalidade: Construção de Dados Geográficos (`geodata build`)

**Branch da Funcionalidade**: `018-geo-data-build`

**Criado em**: 2026-12-24

**Status**: Implementada; testes automatizados verdes e elevação validada com GDAL/rede reais (2026-12-24); quickstart completo pendente de aprovação de rede para Earth Search/Overpass/Sentinel COGs nesta máquina

**Entrada**: Descrição do usuário: "Décima oitava etapa do Sobrevoo. Até aqui, para voar sobre um trajeto, o usuário precisa ele mesmo baixar um mapa base e dados de relevo da região, em algum site ou ferramenta externa, e registrá-los com `geodata register` (etapa 2) — a parte mais trabalhosa e menos guiada do fluxo inteiro, e a que mais afasta quem só quer ver o vídeo do próprio passeio. Esta etapa acrescenta um comando de preparação, `geodata build`, que o usuário invoca explicitamente com um trajeto GPS e um nome: a ferramenta calcula a área em volta do trajeto, baixa somente dados abertos dessa área (imagem de satélite Sentinel-2, ruas e lugares do OpenStreetMap, relevo Copernicus DEM), monta localmente um mapa base e um arquivo de elevação nos mesmos formatos que o registro já aceita, e registra os dois com a procedência anotada — prontos para `geodata check`, `geodata slice` e `fly`, sem nenhum passo manual no meio. É a única exceção ao funcionamento offline do Sobrevoo: um comando de preparação, explicitamente invocado, que baixa dados abertos para arquivos locais registrados; todo o processamento continua offline, nenhum dado geográfico vem embutido na ferramenta, e nenhum outro comando acessa a rede (emenda constitucional 1.4.0, Princípios IV e V). O comando depende de uma ferramenta externa instalada pelo usuário (GDAL, como o `ffmpeg` da etapa 6); quem nunca usa `geodata build` não precisa dela. Fora de escopo: baixar ou usar tiles prontos de qualquer provedor (Google, Esri, o servidor de tiles do OpenStreetMap); qualquer chave de API ou conta; atualizar automaticamente dados já construídos; construir dados para uma área que não venha de um trajeto; e qualquer mudança no processamento, no recorte, no desenho ou no vídeo."

## Clarifications

### Session 2026-12-24

- Q: De onde vêm os dados que o `build` baixa — pode usar tiles prontos de
  um provedor (Google, Esri, OpenStreetMap)? → A: Não. Só fontes abertas,
  baixadas na forma bruta e compostas localmente: imagem Sentinel-2 L2A
  (Copernicus), vetores do OpenStreetMap (ruas, água, lugares) desenhados
  pela própria ferramenta, e relevo Copernicus DEM GLO-30. Tiles prontos
  de qualquer provedor são proibidos — pelos termos de uso deles e porque
  o mapa precisa ser composto pela ferramenta, não copiado de um serviço.
- Q: O `build` quebra o funcionamento offline (Princípio V) e a
  neutralidade geográfica (Princípio IV)? → A: Não, com emenda
  constitucional MINOR (1.3.2 → 1.4.0): o processamento continua offline e
  sem nenhum dado embutido; a única exceção é um comando de preparação
  explicitamente invocado pelo usuário, que baixa dados abertos para
  arquivos locais registrados. Nenhum outro comando acessa a rede, e o
  comportamento continua idêntico para qualquer trajeto, em qualquer
  lugar do mundo.
- Q: A ferramenta passa a embutir ou baixar sozinha o GDAL? → A: Não. O
  GDAL é uma ferramenta externa que o usuário instala, detectada em tempo
  de execução exatamente como o `ffmpeg` (etapa 6): quem não usa `build`
  não precisa dele; quem usa e não tem recebe, antes de qualquer
  download, um erro acionável com a dica de instalação do seu sistema.
- Q: Qual é a área construída, e com que margem? → A: A caixa envolvente
  do trajeto limpo expandida por uma margem em quilômetros (padrão 6 km,
  ajustável). Trajeto que cruza o antimeridiano é recusado nesta etapa
  (limitação documentada), em vez de construído errado.
- Q: O que acontece se o nome já estiver usado, ou se já houver cobertura
  registrada da área? → A: Sem `--force`, o `build` recusa antes de baixar
  qualquer coisa — nome já usado e cobertura existente dos tipos pedidos
  são recusas distintas, com mensagens distintas. Com `--force`, os
  arquivos são sobrescritos (publicação atômica) e as entradas do
  registro, substituídas.
- Q: E se uma das duas metades (elevação, mapa base) falhar no meio? → A:
  Cada arquivo é registrado assim que fica pronto, na ordem elevação
  primeiro, mapa base depois. Se a segunda etapa falhar, a primeira fica
  registrada e utilizável, e o erro diz isso explicitamente — nunca um
  meio-resultado silencioso nem um registro apontando para arquivo
  incompleto.
- Q: Como a cena de satélite é escolhida, e o que acontece com nuvem? → A:
  Entre as cenas recentes (últimos 12 meses) abaixo de um teto de nuvem
  (padrão 20%, ajustável), vence a de menor nuvem cujo footprint cobre a
  área inteira; se nenhuma cobre sozinha, até duas cenas complementares
  são combinadas, e se nem assim, até 25 cenas em mosaico (correção
  posterior, 2026-12-25); se nem o mosaico cobre, o `build` recusa sem
  registrar mapa base. Cena com mais de 10% de nuvem, e área com poucas vias mapeadas no
  OpenStreetMap, geram avisos no resumo — nunca recusas silenciosas nem
  sucesso sem aviso.
- Q: Quais estilos de mapa base existem? → A: Três: `hybrid` (padrão —
  satélite com ruas, água e nomes de lugares desenhados por cima),
  `satellite` (só a imagem) e `map` (ruas e nomes sobre um relevo
  sombreado, sem satélite). Os nomes de lugares podem ser desligados
  (`--labels none`); no estilo `satellite` não há desenho por cima, então
  a opção de rótulos não tem efeito.
- Q: Dá para construir só metade (só o mapa, ou só a elevação)? → A: Sim,
  com `--only base-map|elevation` (padrão: os dois). No estilo `map` com
  `--only base-map`, o relevo ainda é baixado como intermediário para o
  sombreamento, mas não é registrado nem guardado como arquivo final.
- Q: De onde veio cada fonte construída fica anotado? → A: Sim. Cada
  entrada registrada pelo `build` carrega a procedência (cena, data,
  estilo, fontes), visível em `geodata list`, e o mapa base carrega a
  atribuição exigida pelas licenças das fontes. Fontes registradas à mão
  continuam sem procedência, como hoje.

### Session 2026-12-25 (review do PR)

- Q: Os dez comentários de review do PR foram todos pertinentes; o que
  mudou de comportamento? → A: (1) o recorte de elevação descarta os
  metadados `PixelIsPoint` do DEM (`-nomd`), para a extensão registrada
  ser exata e a recusa FR-009 disparar; (2) a cobertura de cena é julgada
  pela geometria real do footprint, com a caixa só como pré-filtro
  (FR-010); (3) no mosaico, a cena menos nublada pinta por cima;
  (4) área acima de 25.000 km² (depois 100.000 km², ver abaixo) é
  recusada antes de baixar (FR-017) e o
  zoom máximo dos tiles segue a resolução do canvas (FR-013); (5) o
  catálogo de cenas ganha a mesma nova tentativa do Overpass em 429/5xx;
  (6) água como relação entra pelos anéis externos (ilhas não recortadas,
  limitação anotada nas Suposições); (7) o canvas decodificado não é
  copiado à toa; (8) arquivo de destino já existente é recusado sem
  `--force` (FR-009); (9) o resumo de `--only elevation` não mostra
  estilo; (10) a pirâmide de tiles amostra de nível igual ou mais fino,
  nunca mais grosso.

## Cenários de Usuário e Testes *(obrigatório)*

### História de Usuário 1 - Do trajeto ao mapa pronto, num comando (Prioridade: P1)

Como usuário do Sobrevoo, tenho um trajeto GPS de um passeio e nenhum dado
geográfico registrado daquela região. Quero um único comando que, a partir
do trajeto e de um nome que eu escolho, prepare e registre o mapa base
(híbrido: satélite com ruas e lugares) e a elevação da área em volta do
trajeto — para eu poder rodar `fly` em seguida, sem baixar arquivo nenhum
na mão, sem procurar site de download e sem descobrir sozinho em que
formato o registro aceita cada coisa.

**Por que esta prioridade**: é o valor central da etapa e o que destrava
o fluxo inteiro para quem nunca registrou dado nenhum — hoje essa é a
parte manual mais difícil do Sobrevoo. Sozinha, já entrega um MVP
completo: trajeto → `geodata build` → `fly`.

**Teste Independente**: pode ser totalmente testado com um registro vazio
e um trajeto qualquer: rodar o `build` com um nome, conferir que
`geodata list` mostra as duas entradas novas (mapa base e elevação)
cobrindo a área do trajeto com margem, que `geodata check` relata
cobertura completa para o mesmo trajeto, e que os arquivos gerados existem
no diretório de dados da ferramenta.

**Cenários de Aceitação**:

1. **Dado** um registro vazio e um trajeto GPS válido, **Quando** o
   usuário roda `geodata build <trajeto> --name passeio`, **Então** a
   ferramenta mostra o progresso por estágio, registra um mapa base
   híbrido chamado `passeio` e uma elevação chamada `passeio-elevation`,
   cobrindo a área do trajeto expandida pela margem padrão, e imprime um
   resumo com a área, a cena de satélite usada e os dois arquivos
   registrados.
2. **Dado** o mesmo cenário, **Quando** o usuário roda em seguida
   `geodata check <trajeto>`, **Então** a cobertura é completa nos dois
   tipos, sem nenhum passo manual entre o `build` e a conferência.
3. **Dado** um ambiente sem a ferramenta externa de processamento raster
   (GDAL) instalada, **Quando** o usuário roda o `build`, **Então** a
   ferramenta recusa antes de baixar qualquer coisa, com uma mensagem que
   nomeia o que falta e como instalar — e nenhum outro comando do
   Sobrevoo é afetado pela ausência.
4. **Dado** um nome já usado no registro, **Quando** o usuário roda o
   `build` com esse nome sem `--force`, **Então** a ferramenta recusa
   antes de qualquer download, dizendo que o nome já está em uso.
5. **Dado** cobertura já registrada (de qualquer origem) que cobre a área
   inteira nos tipos pedidos, **Quando** o usuário roda o `build` sem
   `--force`, **Então** a ferramenta recusa antes de qualquer download,
   dizendo que a área já está coberta e qual fonte a cobre — construir de
   novo seria baixar o que já existe.
6. **Dado** um trajeto que cruza o antimeridiano, **Quando** o usuário
   roda o `build`, **Então** a ferramenta recusa com uma mensagem clara
   de limitação, sem baixar nem registrar nada.
7. **Dado** uma falha depois que a elevação já ficou pronta (por exemplo,
   nenhuma cena de satélite cobre a área), **Quando** o `build` termina
   em erro, **Então** a elevação permanece registrada e utilizável, o
   mapa base não é registrado, e a mensagem de erro diz exatamente isso.

---

### História de Usuário 2 - Escolher o estilo e construir só o que falta (Prioridade: P2)

Como usuário do Sobrevoo, nem sempre quero o mapa híbrido completo: às
vezes prefiro só a imagem de satélite limpa, às vezes um mapa de ruas
sobre o relevo sombreado (mais leve e legível em área urbana), às vezes
já tenho a elevação registrada e só falta o mapa — ou quero reconstruir
por cima do que existe, com uma margem maior ou aceitando mais nuvem.
Quero ajustar estilo, rótulos, margem, teto de nuvem e qual metade
construir, sem que isso mude o comportamento padrão de quem não pede
nada.

**Por que esta prioridade**: o padrão da História 1 resolve o caso comum;
esta história resolve os casos reais em volta dele (gosto visual, metade
já existente, reconstrução) reusando exatamente o mesmo encanamento — não
é um segundo produto, são as opções do mesmo comando.

**Teste Independente**: pode ser totalmente testado rodando o `build` com
cada estilo e cada `--only` sobre o mesmo trajeto (com `--force` ou nomes
distintos) e conferindo, em `geodata list` e no resumo, que só o que foi
pedido foi construído e registrado, no estilo pedido.

**Cenários de Aceitação**:

1. **Dado** um trajeto válido, **Quando** o usuário roda o `build` com
   `--style satellite`, **Então** o mapa base registrado é só a imagem de
   satélite, sem ruas nem rótulos desenhados por cima.
2. **Dado** o mesmo trajeto, **Quando** o usuário roda o `build` com
   `--style map`, **Então** o mapa base registrado é ruas, água e nomes
   de lugares sobre o relevo sombreado, sem imagem de satélite — e nenhuma
   cena é procurada.
3. **Dado** o mesmo trajeto, **Quando** o usuário roda o `build` com
   `--only elevation`, **Então** só a elevação é construída e registrada;
   nenhuma cena nem vetor é baixado. Com `--only base-map`, só o mapa é
   construído e registrado.
4. **Dado** o estilo `map` com `--only base-map`, **Quando** o `build`
   roda, **Então** o relevo é usado só como intermediário do
   sombreamento: nenhum arquivo de elevação é registrado nem guardado
   como final.
5. **Dado** um nome já usado ou cobertura já existente, **Quando** o
   usuário roda o `build` com `--force`, **Então** os arquivos são
   sobrescritos por inteiro (nunca um arquivo meio-escrito no lugar do
   antigo) e as entradas do registro são substituídas, com a procedência
   nova.
6. **Dado** `--labels none` num estilo com desenho (`hybrid` ou `map`),
   **Quando** o `build` roda, **Então** ruas e água são desenhadas, mas
   nenhum nome de lugar. No estilo `satellite`, `--labels` não tem
   efeito, porque nada é desenhado por cima da imagem.
7. **Dado** `--margin` e `--max-cloud` diferentes dos padrões, **Quando**
   o `build` roda, **Então** a área construída e o teto de nuvem da
   busca de cena seguem os valores pedidos; valores inválidos (estilo,
   `--only` ou `--labels` desconhecidos, margem negativa, teto de nuvem
   fora de 0–100, nome inutilizável como nome de arquivo) são recusados
   antes de qualquer download, com o detalhe do que está errado.

---

### História de Usuário 3 - Procedência, avisos e reaproveitamento (Prioridade: P3)

Como usuário do Sobrevoo, quando construo dados para vários trajetos da
mesma região, ou reconstruo depois de um erro, não quero baixar de novo o
que já baixei; quero saber, olhando o registro, de onde veio cada fonte
construída (qual cena, de quando, em que estilo); e quero ser avisado —
sem o comando falhar — quando a melhor cena disponível está nublada ou a
área tem poucas ruas mapeadas, para eu decidir se aceito ou tento de novo
com outros parâmetros.

**Por que esta prioridade**: é a rede de confiança das Histórias 1 e 2 —
sem procedência e avisos, o usuário não sabe o que está usando nem por
que o mapa saiu lavado ou vazio; sem cache, cada tentativa custa os
mesmos downloads de novo. Vem depois porque só há o que anotar, avisar e
reaproveitar depois que o `build` existe.

**Teste Independente**: pode ser totalmente testado construindo uma vez,
conferindo a procedência em `geodata list`, construindo de novo a mesma
área (com `--force`) e conferindo que os vetores vêm do cache local, e
construindo uma área cuja melhor cena passa de 10% de nuvem e conferindo
o aviso no resumo, com o comando terminando em sucesso.

**Cenários de Aceitação**:

1. **Dado** um `build` concluído, **Quando** o usuário roda
   `geodata list`, **Então** cada entrada construída mostra a sua
   procedência (fontes, cena e data quando houver, estilo), enquanto
   entradas registradas à mão continuam listadas como hoje, sem
   procedência.
2. **Dado** uma cena escolhida com mais de 10% de nuvem (dentro do teto
   pedido), **Quando** o `build` conclui, **Então** o resumo traz um
   aviso nomeando a nuvem da cena — e o comando termina em sucesso, com
   os dois arquivos registrados.
3. **Dado** uma área com poucas vias mapeadas no OpenStreetMap (menos de
   20), **Quando** o `build` conclui num estilo com desenho, **Então** o
   resumo traz um aviso de que as ruas podem sair esparsas — também sem
   falhar o comando.
4. **Dado** uma área já construída antes, **Quando** o usuário constrói de
   novo a mesma área, **Então** os vetores já baixados são reaproveitados
   do cache local em vez de pedidos de novo ao serviço, e o resultado é o
   mesmo.
5. **Dado** um `build` interrompido pelo usuário no meio (Ctrl+C),
   **Quando** o comando termina, **Então** ele sai com o código próprio
   de interrupção, nenhum arquivo incompleto fica registrado, e o que já
   tinha sido registrado antes da interrupção permanece válido.

---

### Casos Extremos

- O que acontece se nenhuma cena abaixo do teto de nuvem cobre a área,
  nem com o mosaico de até 25 cenas? O `build` recusa o mapa base com um
  erro próprio que sugere aumentar `--max-cloud`; a elevação, construída
  antes, fica registrada (História 1, cenário 7). Nos estilos `map` e
  `--only elevation`, cena nenhuma é procurada, então esse erro não
  existe.
- O que acontece se um serviço de dados abertos está fora do ar, lento ou
  limitando pedidos? A falha vira um erro próprio de download, nomeando o
  serviço; o que já foi registrado fica, e rodar de novo reaproveita o
  cache do que já desceu.
- O que acontece com um trajeto muito longo, cuja área com margem é
  enorme? Até 100.000 km² (FR-017), a imagem do mapa é construída com um
  teto de tamanho (a resolução cai para caber, e o zoom máximo dos tiles
  cai junto — FR-013), em vez de crescer sem limite ou estourar a
  memória; a área coberta continua sendo a pedida. Acima disso, o pedido
  é recusado antes de baixar qualquer coisa.
- O que acontece perto dos polos, onde a margem empurraria a área para
  além do que o mapa representa? A área é recusada como pedido inválido,
  com o detalhe — nunca construída cortada em silêncio.
- O que acontece se o nome pedido termina em `-elevation`, colidindo com
  o nome que a elevação de outro `build` usaria? A checagem de nome já
  usado cobre os dois nomes que o `build` registraria (o do mapa e o da
  elevação); qualquer colisão, de qualquer tipo, recusa sem `--force` e é
  substituída com `--force`.
- O que acontece se já existe cobertura de um tipo só (por exemplo, só
  elevação) e o pedido é dos dois? Sem `--force`, a recusa por cobertura
  existente vale para o conjunto pedido e nomeia o tipo já coberto;
  `--only base-map` constrói só o que falta, sem precisar de `--force`.
- O que acontece com os arquivos gerados quando o usuário remove a
  entrada do registro (`geodata remove`/`clear`)? Nada — como hoje,
  remover só apaga o ponteiro do registro, nunca o arquivo; os arquivos
  construídos continuam no diretório de dados e podem ser registrados de
  novo à mão.
- O que acontece se o usuário roda qualquer outro comando sem rede e sem
  GDAL? Exatamente o que acontece hoje: nenhum outro comando acessa a
  rede nem precisa do GDAL (emenda constitucional 1.4.0).
- O que acontece se a área cai numa região sem dados de relevo (oceano,
  por exemplo)? O arquivo de elevação é construído com "sem valor" onde
  não há dado, do mesmo jeito que um arquivo registrado à mão se
  comportaria — o desenho já sabe lidar com elevação ausente.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: O usuário DEVE poder construir, com um único comando
  explicitamente invocado (`geodata build <trajeto> --name <nome>`), o
  mapa base e a elevação da área em volta de um trajeto GPS, registrados
  sob `<nome>` (mapa base) e `<nome>-elevation` (elevação), prontos para
  os comandos existentes sem nenhum passo manual.
- **FR-002**: Os dados baixados DEVEM vir somente de fontes abertas,
  compostas localmente pela ferramenta: imagem Sentinel-2 L2A, vetores do
  OpenStreetMap e relevo Copernicus DEM GLO-30. Tiles prontos de qualquer
  provedor (Google, Esri, servidor de tiles do OpenStreetMap ou outro)
  NUNCA devem ser baixados ou usados. Nenhuma chave de API, conta ou
  credencial pode ser exigida.
- **FR-003**: Nenhum comando além do `geodata build` pode acessar a rede,
  e o `build` só acessa a rede quando explicitamente invocado. Nenhum
  dado geográfico de nenhuma região pode vir embutido na ferramenta; o
  comportamento é idêntico para qualquer trajeto, em qualquer lugar do
  mundo (Princípios IV e V, emenda 1.4.0).
- **FR-004**: O processamento raster externo (GDAL) DEVE ser detectado em
  tempo de execução, como o `ffmpeg`: ausente ou velho demais, o `build`
  recusa antes de qualquer download, com erro acionável que nomeia o que
  falta e como instalar. Quem não usa `build` NÃO precisa do GDAL, e
  nenhum outro comando pode passar a depender dele.
- **FR-005**: A área construída DEVE ser a caixa envolvente do trajeto
  limpo expandida por uma margem em quilômetros (padrão 6, ajustável por
  `--margin`), somada à área que o `fly` com os seus padrões enxerga (a
  área de interesse do plano de câmera padrão), para que um único `build`
  baste ao `fly` padrão. A qualidade perto do trajeto NUNCA pode ser menor
  que a de um build só da área da margem: o mapa base é construído em
  duas fontes, o de detalhe (`<nome>`), só da área da margem, com as suas
  cenas, o seu canvas e as feições — a mesma resolução e o mesmo zoom de
  antes —, e o de entorno (`<nome>-surroundings`), da área inteira, mais
  grosso e sem feições; o recorte escolhe por região a fonte menor
  (FR-016 da etapa 2), então o detalhe vale onde ele cobre. A elevação
  cobre a área inteira na resolução nativa. Os vetores do OpenStreetMap
  são pedidos e desenhados só na área da margem, onde a câmera chega
  perto: na abertura e no fechamento, vistos de longe, as ruas e os nomes
  aparecem só num retângulo em volta do trajeto (comportamento esperado). Trajeto que cruza o antimeridiano, ou área que a margem
  empurra para além dos polos, DEVE ser recusado como pedido inválido,
  antes de qualquer download.
- **FR-006**: O estilo do mapa base DEVE ser escolhível entre `hybrid`
  (padrão: satélite com ruas, água e nomes de lugares por cima),
  `satellite` (só a imagem) e `map` (ruas, água e nomes sobre relevo
  sombreado, sem satélite). Os nomes de lugares DEVEM poder ser
  desligados (`--labels none`; padrão `places`); no estilo `satellite`
  nada é desenhado por cima e `--labels` não tem efeito.
- **FR-007**: O usuário DEVE poder construir só o mapa base ou só a
  elevação (`--only base-map|elevation`; padrão: os dois). Só o que foi
  pedido é baixado, construído e registrado — com uma exceção interna:
  no estilo `map` com `--only base-map`, o relevo é baixado só como
  intermediário do sombreamento, sem ser registrado nem guardado como
  arquivo final.
- **FR-008**: Sem `--force`, um nome já usado no registro (qualquer um
  dos dois nomes que o `build` registraria) DEVE ser recusado antes de
  qualquer download, com o erro de nome já usado que o registro já tem.
- **FR-009**: Sem `--force`, se já existe cobertura registrada e
  disponível que cobre a área inteira para algum dos tipos pedidos, o
  `build` DEVE recusar antes de qualquer download, nomeando a fonte e o
  tipo já cobertos. O mesmo vale para o arquivo de destino já existente
  no diretório de dados (por exemplo, deixado por um `build` cuja entrada
  foi removida do registro, que nenhuma checagem de nome ou cobertura
  enxerga): sem `--force`, ele nunca é sobrescrito em silêncio, e a
  recusa — antes de qualquer download — nomeia o arquivo. Com `--force`,
  os arquivos são sobrescritos com publicação atômica (nunca um arquivo
  parcial no lugar do antigo) e as entradas do registro são substituídas.
- **FR-010**: A cena de satélite DEVE ser a de menor nuvem, entre as dos
  últimos 12 meses abaixo do teto pedido (`--max-cloud`, padrão 20%),
  cujo footprint cobre a área inteira; se nenhuma cobre sozinha, até duas
  cenas complementares DEVEM ser combinadas (o par é procurado entre as 50
  menos nubladas), e se nem assim, um mosaico de até 25 cenas, escolhidas
  uma a uma pela que mais cobre do que falta; se nem assim a área é
  coberta, o mapa base é recusado com erro próprio que sugere aumentar o
  teto de nuvem. A cobertura DEVE ser julgada pela geometria real do
  footprint (a faixa rotacionada da cena, `Polygon`/`MultiPolygon` do
  catálogo), nunca só pela sua caixa envolvente — os cantos da caixa podem
  não ter imagem nenhuma; a caixa serve apenas como pré-filtro. A
  cobertura é testada numa grade de pontos de ~250 m de passo (entre 128
  e 1024 intervalos por lado, ~310 m no teto de área): uma falha mais
  estreita que um passo, na borda da imagem, é o que pode escapar. A busca
  no catálogo segue as páginas até 20 de 500 cenas, para nenhum tile ficar
  de fora por ser mais nublado. No mosaico, onde as cenas se sobrepõem
  vale a imagem da menos nublada; um mosaico de datas com mais de 90 dias
  de distância gera aviso de costura entre estações.
- **FR-011**: Cada arquivo construído DEVE ser registrado pelo mesmo fluxo
  interno do registro manual (mesma inspeção de conteúdo, mesma área
  detectada do arquivo), assim que fica pronto, na ordem elevação
  primeiro e mapa base depois. Se uma etapa posterior falhar, o que já
  foi registrado permanece, e o erro diz o que ficou registrado.
- **FR-012**: Os arquivos gerados DEVEM viver no diretório de dados da
  ferramenta (`~/.sobrevoo/data/<nome>.mbtiles` e
  `<nome>-elevation.tif`), nos formatos que o registro já aceita (MBTiles
  para o mapa base, GeoTIFF geográfico para a elevação), de modo que
  `check`, `slice`, `fly` e `geodata elevation` os usem sem nenhuma
  mudança. Remover a entrada do registro nunca apaga o arquivo.
- **FR-013**: O mapa base construído DEVE cobrir a área pedida nos níveis
  de detalhe que o recorte já usa (zooms 11 até no máximo 17), com a
  extensão declarada igual à extensão real dos tiles do zoom máximo
  escrito, e carregar a atribuição exigida pelas licenças das fontes
  usadas naquele estilo. O zoom máximo escrito segue a resolução real do
  canvas: uma área grande é deformada num canvas mais grosso (teto de
  tamanho), e escrever tiles de zoom 17 dela só ampliaria os mesmos
  pixels em muito mais tiles — o mapa para no primeiro zoom cujos pixels
  já são tão finos quanto os do canvas. O recorte lê os níveis que o
  arquivo oferece e limita a escolha a eles, então um mapa que para antes
  do 17 é lido como qualquer outro.
- **FR-014**: Cada entrada registrada pelo `build` DEVE carregar a sua
  procedência (fontes usadas, cena e data quando houver, estilo), e
  `geodata list` DEVE mostrá-la. Entradas registradas à mão continuam sem
  procedência e listadas como hoje; registros antigos continuam legíveis.
- **FR-015**: O `build` DEVE mostrar progresso por estágio enquanto roda
  e, ao concluir, um resumo com a área, a(s) cena(s) usada(s), os arquivos
  registrados e os avisos. Cena com nuvem acima de 10% e área com menos
  de 20 vias mapeadas DEVEM gerar avisos no resumo, sem falhar o comando.
- **FR-016**: Downloads repetidos da mesma área DEVEM ser reaproveitados
  de um cache local (`~/.sobrevoo/cache`), de modo que reconstruir ou
  repetir depois de um erro não baixe de novo o que já desceu. O cache é
  só um acelerador: apagá-lo nunca quebra nada, só custa baixar de novo.
- **FR-017**: Pedidos inválidos — estilo, `--only` ou `--labels`
  desconhecidos, margem negativa ou não finita, teto de nuvem fora de
  0–100, nome vazio ou inutilizável como nome de arquivo — DEVEM ser
  recusados antes de qualquer download, com o detalhe do que está errado.
  O mesmo vale para a área: uma área de construção acima de 100.000 km²
  DEVE ser recusada como pedido inválido, antes de qualquer download,
  dizendo o tamanho da área e a saída (trajeto dividido). O começo do
  build mostra o tamanho da área. Perto do teto o custo é grande — o relevo
  sozinho passa de 400 MB e o mosaico lê até 25 cenas remotas —, e o teto
  existe para recusar o que custaria ainda mais. A área inclui o
  que o `fly` padrão enxerga, que cresce com o trajeto: um pedal cuja
  caixa tem uns 18 km de lado já pede uns 30.000 km², porque a abertura
  enquadra o trajeto inteiro de longe. O teto (antes 25.000 km², subido
  para 100.000 km² em 2026-12-25) cobre as corridas e os pedais para que
  a ferramenta existe e recusa o que baixaria um país pequeno.
- **FR-018**: Falha de download (serviço fora do ar, erro HTTP, limite de
  pedidos após nova tentativa), ausência de cena que cubra a área, GDAL
  ausente, pedido inválido, área já coberta, interrupção pelo usuário e
  falha de construção DEVEM ser erros distintos, cada um com o seu código
  de saída, seguindo a convenção de erros sentinela do projeto.
- **FR-019**: Interromper o `build` (Ctrl+C) DEVE encerrar o trabalho em
  andamento (inclusive processos externos), sair com o código próprio de
  interrupção e nunca deixar arquivo incompleto registrado.
- **FR-020**: Os comandos existentes (`register`, `list`, `remove`,
  `check`, `slice`, `clear`, `elevation`, `plan`, `render`, `video`,
  `fly`, `inspect`) DEVEM continuar com o comportamento de hoje para quem
  não usa o `build` — a única mudança visível fora dele é a procedência
  opcional em `geodata list` (FR-014).

### Entidades-Chave

- **Pedido de construção**: o que o usuário pediu — nome, estilo, o que
  construir (mapa, elevação ou os dois), rótulos, margem, teto de nuvem e
  se pode sobrescrever. Validado por inteiro antes de qualquer download.
- **Área de construção**: a caixa envolvente do trajeto limpo expandida
  pela margem; é ela que a cobertura existente, a cena, os vetores e o
  relevo precisam cobrir.
- **Cena de satélite**: uma imagem Sentinel-2 candidata — identificador,
  data, nuvem e footprint; uma ou duas compõem o mapa nos estilos com
  satélite.
- **Fonte de Dados Geográficos** (existente): a entrada do registro; esta
  etapa acrescenta a ela a procedência opcional de quem a construiu, sem
  mudar o que ela é para o resto da ferramenta.

## Critérios de Sucesso *(obrigatório)*

### Resultados Mensuráveis

- **SC-001**: Um usuário com registro vazio e um trajeto qualquer sai de
  "nenhum dado registrado" para "cobertura completa em `geodata check`"
  com um único comando, sem baixar nem registrar arquivo nenhum na mão.
- **SC-002**: Sem a ferramenta externa (GDAL), com nome já usado, com
  área já coberta ou com pedido inválido, a recusa acontece antes de
  qualquer download — nenhum byte é baixado para um pedido que vai ser
  recusado por essas razões.
- **SC-003**: Nenhum comando além do `geodata build` acessa a rede, e o
  `build` só baixa de fontes abertas, sem chave de API e sem tiles
  prontos de provedor nenhum.
- **SC-004**: Cada estilo (`hybrid`, `satellite`, `map`) e cada `--only`
  constrói e registra exatamente o que foi pedido — nada a mais baixado,
  nada a mais registrado.
- **SC-005**: Quando uma etapa falha depois de outra ter ficado pronta, o
  que ficou pronto está registrado e utilizável, e a mensagem de erro diz
  isso; nenhum arquivo incompleto jamais aparece registrado.
- **SC-006**: Toda fonte construída mostra a procedência em
  `geodata list`, e o mapa base carrega a atribuição das fontes do seu
  estilo; fontes registradas à mão e registros antigos continuam
  funcionando como hoje.
- **SC-007**: Cena nublada (acima de 10%) e área com poucas vias geram
  aviso visível no resumo, com o comando terminando em sucesso.
- **SC-008**: Reconstruir a mesma área reaproveita o cache local em vez
  de baixar os vetores de novo; apagar o cache só custa baixar de novo.
- **SC-009**: Quem nunca usa o `build` — inclusive sem GDAL e sem rede —
  obtém em todo comando existente exatamente o comportamento de antes
  desta etapa.

## Suposições

- O comando é `geodata build`, filho do grupo `geodata` ao lado de
  `register|list|remove|check|slice|clear|elevation`, e o nome é
  obrigatório (`--name`), porque é ele que nomeia as duas entradas e os
  dois arquivos gerados.
- Os padrões (estilo `hybrid`, os dois tipos, rótulos `places`, margem de
  6 km, teto de nuvem de 20%) vivem na configuração da ferramenta, como os
  padrões dos outros comandos, e as flags os sobrescrevem por execução.
- A margem padrão de 6 km sozinha não cobria o que a câmera do `fly`
  padrão enxerga: num teste ao vivo com um trajeto de 1,4 km, o `fly`
  pediu uns 9 km. Por isso a área passou a somar a área de interesse do
  plano padrão (FR-005). Quem voa mais longe ou mais inclinado que o
  padrão ainda pode precisar de `--margin` maior.
- O GDAL é pré-requisito só do `build`, documentado como o `ffmpeg` já é
  para o `video`: instalado pelo usuário, detectado em execução, nunca
  baixado nem embutido pela ferramenta.
- A janela de busca de cena (últimos 12 meses) e os limiares de aviso
  (nuvem acima de 10%, menos de 20 vias) são constantes internas desta
  etapa, não flags — as flags são o teto de nuvem e a margem, que são as
  decisões do usuário.
- Atualizar dados já construídos é rodar o `build` de novo com
  `--force`; não há atualização automática, agendada ou em segundo plano.
- Construir para uma área arbitrária (sem trajeto) está fora de escopo: a
  área sempre nasce de um trajeto, que é o que o usuário tem na mão.
- A elevação construída sai com `AREA_OR_POINT=Area` (o recorte descarta os
  metadados copiados do DEM, que é `PixelIsPoint`): sem isso a extensão
  registrada ficaria deslocada de meio pixel e a recusa por área já coberta
  (FR-009) não dispararia num segundo `build` da mesma área. Limitação
  conhecida, fora desta etapa: o inspetor de arquivos registrados à mão
  ainda não respeita `RasterPixelIsPoint`, então um GeoTIFF `PixelIsPoint`
  registrado manualmente pode ter a extensão lida meio pixel deslocada.
- Corpos de água mapeados no OpenStreetMap como relação
  (`relation[natural=water]`, o caso comum de lago e rio largo) são
  desenhados pelos seus anéis externos, costurados dos segmentos membros.
  Limitação conhecida: os anéis internos (ilhas) não são recortados — o
  modelo de feição desenhada não tem buracos —, então uma ilha num lago
  sai pintada como água.
