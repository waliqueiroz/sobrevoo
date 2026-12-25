# Especificação de Funcionalidade: Recorte da Geofabrik e limpeza do cache e dos dados

**Branch da Funcionalidade**: `019-osm-extract-and-cleanup`

**Criado em**: 2026-12-25

**Status**: Implementada; testes automatizados verdes; teste ao vivo com a Geofabrik descrito no PR

**Entrada**: Descrição do usuário (conversa de 2026-12-25): o Overpass público derrubou as conexões o dia todo e o `geodata build` não conseguiu desenhar ruas reais. As ruas, águas e nomes do OpenStreetMap passam a vir de um recorte `.osm.pbf` da Geofabrik, que o `build` baixa sozinho, "sem gerar fricções para o usuário final": o primeiro download grande é aceitável "desde que o CLI mostre o progresso de tudo". O recorte fica no cache, separado dos arquivos registrados. E "seria interessante ter um comando para limpar esse data também": `cache list`, `cache clear --confirm` e `--delete-files` em `geodata remove` e `geodata clear`, no padrão do `geodata clear` (nunca pergunta, exige `--confirm`).

## Clarifications

### Session 2026-12-25

- Q: O usuário precisa escolher ou conhecer a região da Geofabrik? → A: Não. O `build` lê o índice de regiões que a Geofabrik publica e escolhe sozinho a menor região cujo contorno cobre a área.
- Q: Onde fica o recorte baixado? → A: Em `~/.sobrevoo/cache/geofabrik/`, ao lado do que o `build` já guardava em cache, nunca em `~/.sobrevoo/data/`: nenhum registro aponta para ele, e `geodata remove` não mexe nele.
- Q: O que o `--delete-files` pode apagar? → A: Só arquivos dentro de `~/.sobrevoo/data/` que nenhum outro registro use. Um arquivo do usuário registrado de outro lugar fica, e o resumo diz por quê.
- Q: Sem as flags novas, algo muda para quem já usa? → A: Não. `remove` e `clear` sem `--delete-files` continuam sem apagar arquivo.

## Cenários de Usuário e Testes

### História 1 — Ruas reais sem depender do Overpass (P1)

O usuário roda `geodata build trajeto.gpx --name x` e recebe o híbrido com ruas, águas e nomes reais, sem nenhum serviço de consulta precisar responder.

**Teste independente**: com um servidor de teste no papel da Geofabrik, `Features` devolve as feições da área filtradas do recorte.

1. **Dado** um trajeto no interior da Bahia, **quando** o build roda pela primeira vez, **então** escolhe a região Nordeste (a menor que cobre a área, não o Brasil), baixa o recorte para o cache e desenha as ruas.
2. **Dado** o recorte já em cache há menos de 30 dias, **quando** o build roda de novo na mesma região, **então** não baixa nada e diz que usou o recorte do cache.
3. **Dado** um download interrompido, **quando** o build roda de novo, **então** retoma de onde parou.
4. **Dado** um recorte que não bate com o MD5 publicado, **quando** o download termina, **então** recusa com o código 61 e não guarda nada.

### História 2 — Ver o progresso de tudo (P1)

Durante o download e a leitura do recorte, o CLI mostra tamanho, quanto já foi, velocidade e tempo restante; a escolha da região, o download e a leitura aparecem como etapas próprias.

### História 3 — Limpar o cache e os dados (P2)

1. `cache list` mostra cada coisa do cache e o tamanho.
2. `cache clear` sem `--confirm` não apaga nada e sai com o código 66; com `--confirm`, apaga tudo do cache, nunca o registro nem arquivos registrados.
3. `geodata remove x --delete-files` remove o registro e apaga o arquivo se ele estiver em `~/.sobrevoo/data/` e nenhum outro registro o usar; senão, mantém e diz por quê.
4. `geodata clear --confirm --delete-files` faz o mesmo para todos os registros.

### Casos de borda

- Nenhuma região da Geofabrik cobre a área (mar aberto): erro 61, dizendo isso.
- Recorte em cache vencido e a Geofabrik fora do ar: usa o antigo e o progresso avisa.
- Recorte em cache corrompido: erro 61, sugerindo `cache clear --confirm`.
- Vias que saem da área e voltam: desenhadas em trechos, sem linha falsa ligando as pontas.
- Dois registros apontando para o mesmo arquivo: `remove` de um mantém o arquivo; `clear --delete-files` apaga uma vez.
- Área que cruza a divisa de duas sub-regiões (Bahia e Minas): o build lê as duas vizinhas (Nordeste e Sudeste) e junta as feições, cada via, relação e lugar uma vez só. O país inteiro só quando nenhum conjunto de até três regiões menores cobre a área, com o tamanho do recorte avisado antes do download.
- Download que para de receber dados por 60 s: erro 61, com o `.part` guardado para o build seguinte retomar.
- A Geofabrik publica um recorte novo durante o download: o MD5 é pedido de novo antes de recusar.
- Sem trava de cache: dois builds na mesma região ao mesmo tempo, ou um `cache clear` durante um build, podem disputar o mesmo arquivo — o mesmo nível de proteção do registro.

## Requisitos

- **FR-001**: As feições do OpenStreetMap do `build` MUST vir de um recorte `.osm.pbf` da Geofabrik, filtrado localmente; o Overpass deixa de ser usado.
- **FR-002**: As regiões MUST ser escolhidas automaticamente pelo índice da Geofabrik: o conjunto de menor contorno somado que cobre a área inteira — em geral uma região só, duas vizinhas numa divisa —, e o recorte de um país ou continente inteiro só quando nenhum conjunto menor cobre, avisando o tamanho antes de baixar.
- **FR-003**: O recorte MUST ficar em `~/.sobrevoo/cache/geofabrik/`, ser publicado inteiro ou não ser publicado (temporário `.part` renomeado), ser retomado depois de uma interrupção, ser conferido pelo MD5 da Geofabrik quando houver e ser reaproveitado por 30 dias.
- **FR-004**: O CLI MUST mostrar, como etapas próprias, a escolha da região, o download e a leitura do recorte, com tamanho, progresso, velocidade e tempo restante; num terminal, uma linha reescrita; num log, uma linha a cada décimo.
- **FR-005**: `cache list` MUST listar o que o cache guarda e o tamanho de cada coisa; `cache clear` MUST exigir `--confirm` (sem ele, `ErrCacheClearNotConfirmed`, código 66) e nunca tocar no registro nem em arquivos registrados.
- **FR-006**: `--delete-files` em `geodata remove` e `geodata clear` MUST apagar só arquivos dentro do diretório de dados que nenhum outro registro use, e o resumo MUST dizer, para cada um, se foi apagado ou por que ficou. Sem a flag, nada muda.
- **FR-007**: A atribuição (`© OpenStreetMap contributors`) e o desenho das feições MUST continuar como na etapa 18.

## Dívidas conhecidas

- Cada build lê o recorte inteiro (centenas de MB) de novo; um cache das feições filtradas por área evitaria isso.

## Fora de escopo

- Protomaps/PMTiles e Overpass próprio (alternativas discutidas e não escolhidas).
- Atualização automática diária do recorte.
- Cortar ilhas dos lagos (o modelo de feições continua sem buracos, como na etapa 18).
