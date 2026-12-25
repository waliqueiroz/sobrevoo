# Contrato da CLI: etapa 19

## `geodata build` (saída de erro, progresso)

Etapas novas, na ordem em que aparecem quando há ruas a desenhar:

```text
Getting the map features
Finding the OpenStreetMap region
Finding the OpenStreetMap region: downloading the region index: 1.2 MiB of 2.1 MiB (57%), 1.0 MiB/s, 00:00:01 left
Finding the OpenStreetMap region: Nordeste (nordeste)
Downloading the OpenStreetMap extract: Nordeste: 120.0 MiB of 612.0 MiB (20%), 8.1 MiB/s, 00:01:00 left
Reading the OpenStreetMap extract: Nordeste: 300.0 MiB of 612.0 MiB (49%), 95.0 MiB/s, 00:00:03 left
```

Com o recorte em cache, não há linha de download, e a leitura diz `Nordeste, cached on 2026-12-25`. Num terminal, cada transferência é uma linha reescrita; num log, uma linha a cada décimo.

## `cache list`

```text
Cache: /home/voce/.sobrevoo/cache
OpenStreetMap extract: nordeste, 612.4 MiB
unfinished download: sul, 30.0 MiB
OpenStreetMap region index: Geofabrik, 2.1 MiB
Overpass answers (no longer used): overpass-*.json, 1.3 MiB (12 files)
Total: 646.0 MiB in 15 files
```

Cache vazio: `The cache is empty.`

## `cache clear [--confirm]`

| Situação | Saída | Código |
|---|---|---|
| Sem `--confirm` | erro dizendo quantos arquivos e bytes seriam apagados | 66 (`ErrCacheClearNotConfirmed`) |
| Com `--confirm` | `Cleared the cache: 2 files deleted, 614.5 MiB freed.` | 0 |

## `geodata remove <nome> [--delete-files]` e `geodata clear --confirm [--delete-files]`

Sem `--delete-files`, a saída e os códigos são os de antes. Com a flag, uma linha por registro removido:

```text
Removed "itaquara".
Deleted /home/voce/.sobrevoo/data/itaquara.mbtiles
```

```text
Kept /home/voce/mapas/meu.mbtiles ("meu-mapa"): it is outside the data directory, so it is not the tool's to delete
Kept /home/voce/.sobrevoo/data/x.mbtiles ("x"): it is still registered as "y"
Kept /home/voce/.sobrevoo/data/x.mbtiles ("x"): it was already missing
```

Se o arquivo não puder ser apagado, o registro já saiu e o erro diz isso (código 4).
