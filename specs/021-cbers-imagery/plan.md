# Plano de Implementação: Imagem CBERS-4A no `geodata build` (etapa 021)

**Branch**: `021-cbers-imagery` | **Data**: 2026-12-26 | **Spec**: [spec.md](spec.md)

## Resumo

Acrescentar ao `geodata build` a opção `--imagery sentinel|cbers` (padrão
`sentinel`, vindo da configuração). Com `cbers`, o mapa de detalhe é
construído da imagem CBERS-4A/WPM fusionada de 2 m do catálogo STAC do INPE
(`data.inpe.br`, coleção `CB4A-WPM-PCA-FUSED-1`, CC BY 4.0), com nuvem
estimada pela miniatura da cena, correção de cor embutida (stretch de
percentis 2–98% por canal + saturação 1,6×) e atribuição/procedência
verdadeiras; o entorno continua Sentinel-2. Sem cena CBERS utilizável, o
detalhe cai para o Sentinel-2 com aviso e procedência honesta. Sem a opção,
nada muda.

## Contexto Técnico

**Linguagem/Versão**: Go 1.26 (módulo existente)

**Dependências**: nenhuma nova. GDAL externo como hoje; STAC via HTTP da
stdlib; miniatura PNG decodificada pela stdlib.

**Armazenamento**: os mesmos arquivos registrados de hoje
(`~/.sobrevoo/data/<nome>.mbtiles`, `<nome>-surroundings.mbtiles`,
`<nome>-elevation.tif`); nenhum formato novo.

**Testes**: testify + mocks gerados, given/when/then sem tabelas, como o
projeto já faz; adapters com `httptest`; validação ao vivo pelo
[quickstart.md](quickstart.md).

**Plataforma**: CLI multiplataforma, como hoje.

**Metas de desempenho**: nenhuma regressão no caminho Sentinel-2; a busca
CBERS baixa no máximo algumas dezenas de miniaturas de ~350 KB; a janela da
cena é lida via `/vsicurl/` como a do Sentinel-2.

**Restrições**: constituição (hexagonal, portas, offline com a exceção do
comando de preparação, erros sentinela, testes por camada); qualidade perto
do trajeto é piso — sem redução em troca da fonte nova; tamanho de arquivo
não é problema.

## Constitution Check

- **I. Arquitetura Hexagonal**: o núcleo ganha só tipos e regras
  (`ImagerySource`, validação do pedido, atribuição/procedência/avisos,
  seleção existente reaproveitada); HTTP e desenho ficam nos adapters.
  Nenhum import de infra no núcleo. ✅
- **II. Portas para Dependência Externa**: o catálogo do INPE é um segundo
  adapter da porta existente `SceneCatalog` (pacote `inpe`, ao lado de
  `earthsearch`); a correção de cor é desenho sobre o canvas, dentro do
  adapter `basemapcomposer` que já compõe o mapa; a leitura da janela
  continua atrás de `RasterProcessor` (GDAL). Nenhuma porta nova é
  necessária — a porta já diz "cenas que podem cobrir uma área". ✅
- **III. Entrypoints Descartáveis**: a flag é da CLI; a regra (combinações
  inválidas, fallback, avisos) é do domínio/aplicação. ✅
- **IV. Neutralidade Geográfica**: nenhum dado de região embutido e
  nenhuma caixa de coordenadas fixa: quem decide se há cena para uma área
  é o catálogo do INPE, consultado para qualquer trajeto — fora da
  extensão que o arquivo declara, ele responde sem cenas e vale o mesmo
  fallback declarado de arquivo esparso. (A primeira versão embutia a
  extensão declarada como caixa no domínio só para economizar uma
  consulta; o review do PR apontou o Princípio IV e a caixa saiu.) A
  imagem é construída localmente do dado bruto aberto,
  sob invocação explícita, como a exceção da emenda 1.4.0 prevê. ✅
- **V. Funcionamento Offline**: a rede continua só no `geodata build`
  explicitamente invocado, sem chave nem conta, host novo declarado
  (`data.inpe.br`); nenhum tile pronto é baixado — a janela COG é dado
  bruto lido pelo GDAL, e a miniatura é o metadado visual que o próprio
  catálogo publica para a cena, não tile de mapa. Nenhum outro comando
  acessa a rede. Sem emenda constitucional. ✅
- **VI. Testes no Núcleo**: domínio e aplicação testados com portas
  mockadas; adapters com `httptest` e canvas sintético. ✅
- **VII. Erros Sentinela**: nenhum sentinela novo; combinações inválidas
  reusam `ErrInvalidBuildRequest` (59), falta de cena o
  `ErrNoSceneFound` (62), download o 61, interrupção o 64. ✅
- **VIII. Configuração Injetada**: o padrão da fonte vem de
  `config.BuildDefaults` (tipo próprio da config), mapeado no composition
  root para o tipo do domínio, como estilo e rótulos já são. ✅
- **IX. Organização**: adapter novo `inpe` com `NewCatalog()` (pacote pela
  tecnologia/catálogo, construtor pela porta, como `earthsearch`); regra de
  negócio (fallback, avisos, atribuição, procedência, idade, costura) no
  domínio; o serviço só orquestra a escolha do catálogo e o fallback.
  Mocks regenerados pela diretiva existente da porta. ✅
- **X. Testes Given/When/Then**: cenários novos no mesmo formato, sem
  tabelas, builders onde já existem. ✅

## Estrutura do Projeto

### Documentação (esta etapa)

```text
specs/021-cbers-imagery/
├── spec.md
├── plan.md              # este arquivo
├── research.md          # fatos conferidos ao vivo
├── data-model.md
├── quickstart.md        # validação manual ao vivo
├── contracts/
│   └── geodata-build.md # delta do contrato do comando
├── checklists/
│   └── requirements.md
└── tasks.md
```

### Código

```text
internal/domain/
└── geo_data_build.go        # ImagerySource, pedido, cena, atribuição,
                             # procedência, avisos, fallback, idade, costura
internal/application/
└── geo_data_service.go      # escolha do catálogo por parte do mapa,
                             # fallback declarado do detalhe
internal/infra/outbound/
├── inpe/catalog.go          # NOVO: SceneCatalog do STAC do INPE,
│                            # nuvem estimada pela miniatura
├── stac/                    # NOVO: leitura compartilhada de feature/
│                            # geometria STAC (earthsearch + inpe)
├── earthsearch/catalog.go   # passa a usar o pacote stac, mesmo comportamento
├── gdal/processor.go        # timeout/retry folgados para cenas CBERS
├── basemapcomposer/         # correção de cor CBERS sobre o canvas
└── config/config.go         # BuildDefaults.Imagery (padrão sentinel)
internal/infra/inbound/cli/
└── geodata_build.go         # flag --imagery, resumo com fonte/estimativa
cmd/sobrevoo/
├── main.go                  # fia o catálogo do INPE nas dependências
└── config_mapping.go        # domainImagerySource
README.md, CLAUDE.md         # documentação da opção e da etapa
```

**Decisão de estrutura**: nenhuma porta nova. `SceneCatalog` já abstrai
"achar cenas para uma área dentro do limite de nuvem"; o INPE é outro
adapter dela, e as dependências do build ganham o segundo catálogo
(`CbersSceneCatalog`) ao lado do atual. A leitura de feature/geometria STAC,
hoje privada do `earthsearch`, vira pacote compartilhado `stac` para os dois
catálogos julgarem cobertura do mesmo jeito, sem duplicar o parser.

## Complexity Tracking

Nenhum desvio da constituição. A caixa de extensão que a primeira versão
embutia no domínio saiu no review do PR (Princípio IV): o catálogo decide,
sem coordenada de região no código.
