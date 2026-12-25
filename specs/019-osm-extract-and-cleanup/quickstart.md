# Quickstart (verificação manual): etapa 19

Pré-requisitos: GDAL instalado, rede para `download.geofabrik.de` e as fontes da etapa 18.

1. `sobrevoo cache clear --confirm` — começa sem recorte.
2. `sobrevoo geodata build trajeto.gpx --name teste --force` — confira as etapas `Finding the OpenStreetMap region: Nordeste (nordeste)`, o download com tamanho, velocidade e tempo restante, e a leitura. O mapa `teste` deve ter ruas e nomes reais.
3. `sobrevoo cache list` — deve listar `OpenStreetMap extract: nordeste` com o tamanho e o índice.
4. Rode o passo 2 de novo — sem download; a leitura diz `cached on`.
5. Interrompa um download com Ctrl+C e rode de novo — o download continua de onde parou (`unfinished download` aparece no `cache list` entre as duas execuções).
6. `sobrevoo geodata remove teste --delete-files` — apaga `~/.sobrevoo/data/teste.mbtiles`; registre um arquivo de fora e confira que `--delete-files` o mantém, dizendo por quê.
7. `sobrevoo cache clear` sem `--confirm` — sai com 66 sem apagar; com `--confirm`, `cache list` fica vazio e `geodata list` continua igual.
