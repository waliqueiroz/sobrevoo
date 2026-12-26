# Quickstart: validar a imagem CBERS-4A ao vivo (etapa 021)

Validação manual com o binário real, rede de verdade e o trajeto real de
Itaquara/BA. Precisa do GDAL instalado, como qualquer `geodata build`.

## 1. Build CBERS do caso real

```sh
export HOME=$(mktemp -d)   # registro e dados isolados
sobrevoo geodata build ~/workspace/user/files/20261225_100033_0_s37t.gpx \
  --name itaquara-cbers --imagery cbers
sobrevoo geodata list
```

Esperado:

- progresso nomeando a cena CBERS sendo lida
  (`CBERS4A_WPM_PCA_RGB321_20261108_197_130`, a limpa de 2026-11-08 — ou
  outra mais recente e limpa, se o arquivo tiver crescido);
- resumo com `Imagery: cbers`, cena com nuvem **estimada**, entorno
  Sentinel-2 nomeado, e o aviso de fontes distintas na costura;
- `geodata list` mostrando a procedência CBERS-4A com cena e data no
  detalhe, e Sentinel-2 no entorno;
- nenhum buraco de mapa ao desenhar um quadro do voo com essas bases.

Quadro de conferência (comparar com a prévia aprovada
`conferencia-cbers-quadro-623.png`, mesmo quadro e escala):

```sh
sobrevoo plan ~/workspace/user/files/20261225_100033_0_s37t.gpx \
  --distance high --export plano.json
sobrevoo geodata slice plano.json --export recorte.zip
TZ=America/Bahia sobrevoo render frame plano.json recorte.zip \
  --number 623 --resolution 540x960 --output quadro-623.png \
  --photos ~/workspace/sobrevoo-video/fotos-20261225
```

Esperado: nitidez de 2 m perto do trajeto, cor corrigida (sem véu
rosa/lavanda), ruas legíveis, pino agrupado e cartão íntegros — comparável
à prévia, admitindo a diferença de canvas (1,5 m/px aqui, 1,25 na prévia).

## 2. Padrão intacto (Sentinel-2)

```sh
export HOME=$(mktemp -d)
sobrevoo geodata build ~/workspace/user/files/20261225_100033_0_s37t.gpx \
  --name itaquara-sentinel
```

Esperado: resumo como o de hoje, com `Imagery: sentinel`, cena Sentinel-2
no detalhe e no entorno, nenhum aviso novo.

## 3. Fallback declarado fora da extensão que o arquivo declara

Com um GPX sintético curto perto de Lisboa (lat ~38,72, lon ~-9,14):

```sh
export HOME=$(mktemp -d)
sobrevoo geodata build lisboa.gpx --name lisboa --imagery cbers \
  --style satellite --only base-map --margin 1
sobrevoo geodata list
```

Esperado: build concluído com código 0, aviso de fallback nomeando a
cobertura do arquivo, detalhe Sentinel-2, procedência verdadeira com a
nota de que CBERS foi pedido.

## 4. Combinações inválidas recusam antes de baixar

```sh
sobrevoo geodata build trajeto.gpx --name x --imagery cbers --style map
echo $?   # 59, mensagem explicando que o estilo map não usa imagem
sobrevoo geodata build trajeto.gpx --name x --imagery cbers --only elevation
echo $?   # 59
sobrevoo geodata build trajeto.gpx --name x --imagery landsat
echo $?   # 59, nomeando sentinel e cbers
```

## 5. Suíte

```sh
go test ./... -count=1
go vet ./...
gofmt -l .
go test -race ./internal/domain/... ./internal/application/... \
  ./internal/infra/outbound/inpe/... ./internal/infra/outbound/stac/... \
  ./internal/infra/outbound/basemapcomposer/... \
  ./internal/infra/inbound/cli/... ./cmd/...
```
