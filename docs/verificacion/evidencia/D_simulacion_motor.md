# Simulación del motor · banco real · misiones MIS-0001-v01, MIS-0017-v01, MIS-0031-v01

## Alumno «acierta todo»

| misión | parada | competencia | variante elegida | P esperada | respuesta | θ antes → después | n alumno | d antes → después | n variante |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MIS-0001-v01 | 1 | COM-0003 | Guiada | 0.8632 | acierta | 0.0000 → 0.1368 | 0 → 1 | -1.5000 → -1.6368 | 0 → 1 |
| MIS-0001-v01 | 2 | COM-0009 | Estándar | 0.7983 | acierta | 0.0000 → 0.2017 | 0 → 1 | -1.0000 → -1.2017 | 0 → 1 |
| MIS-0001-v01 | 3 | COM-0005 | Estándar | 0.6250 | acierta | 0.0000 → 0.3750 | 0 → 1 | 0.0000 → -0.3750 | 0 → 1 |
| MIS-0017-v01 | 1 | COM-0005 | Estándar | 0.6945 | acierta | 0.3750 → 0.6660 | 1 → 2 | 0.0000 → -0.3055 | 0 → 1 |
| MIS-0017-v01 | 2 | COM-0004 | Estándar | 0.6250 | acierta | 0.0000 → 0.3750 | 0 → 1 | 0.0000 → -0.3750 | 0 → 1 |
| MIS-0017-v01 | 3 | COM-0009 | Estándar | 0.4828 | acierta | 0.2017 → 0.6943 | 1 → 2 | 1.0000 → 0.4828 | 0 → 1 |
| MIS-0017-v01 | 4 | COM-0008 | Guiada | 0.7168 | acierta | 0.0000 → 0.2832 | 0 → 1 | -0.5000 → -0.7832 | 0 → 1 |
| MIS-0031-v01 | 1 | COM-0002 | Guiada | 0.8632 | acierta | 0.0000 → 0.1368 | 0 → 1 | -1.5000 → -1.6368 | 0 → 1 |
| MIS-0031-v01 | 2 | COM-0008 | Estándar | 0.6777 | acierta | 0.2832 → 0.5901 | 1 → 2 | 0.0000 → -0.3223 | 0 → 1 |
| MIS-0031-v01 | 3 | COM-0009 | Estándar | 0.7502 | acierta | 0.6943 → 0.9214 | 2 → 3 | 0.0000 → -0.2498 | 0 → 1 |
| MIS-0031-v01 | 4 | COM-0008 | Estándar | 0.7325 | acierta | 0.5901 → 0.8332 | 2 → 3 | 0.0000 → -0.2675 | 0 → 1 |

Errores repetidos al terminar (veces por código): map[]

Recomendación tras cada misión (regla · misión · P · motivo):
- tras MIS-0001-v01 → regla «cercana_a_tu_nivel» → **MIS-0002** (P = 81 %) · es la más cercana a tu nivel
- tras MIS-0017-v01 → regla «cercana_a_tu_nivel» → **MIS-0013** (P = 77 %) · es la más cercana a tu nivel
- tras MIS-0031-v01 → regla «cercana_a_tu_nivel» → **MIS-0026** (P = 76 %) · es la más cercana a tu nivel

## Alumno «falla todo»

| misión | parada | competencia | variante elegida | P esperada | respuesta | θ antes → después | n alumno | d antes → después | n variante |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MIS-0001-v01 | 1 | COM-0003 | Estándar | 0.6250 | falla | 0.0000 → -0.6250 | 0 → 1 | 0.0000 → 0.6250 | 0 → 1 |
| MIS-0001-v01 | 2 | COM-0009 | Estándar | 0.8266 | falla | 0.0000 → -0.8266 | 0 → 1 | -1.2017 → -0.4144 | 1 → 2 |
| MIS-0001-v01 | 3 | COM-0005 | Estándar | 0.6945 | falla | 0.0000 → -0.6945 | 0 → 1 | -0.3750 → 0.2864 | 1 → 2 |
| MIS-0017-v01 | 1 | COM-0005 | Guiada | 0.7684 | falla | -0.6945 → -1.4263 | 1 → 2 | -1.5000 → -0.7316 | 0 → 1 |
| MIS-0017-v01 | 2 | COM-0004 | Estándar | 0.6945 | falla | 0.0000 → -0.6945 | 0 → 1 | -0.3750 → 0.2864 | 1 → 2 |
| MIS-0017-v01 | 3 | COM-0009 | Estándar | 0.4094 | falla | -0.8266 → -1.2166 | 1 → 2 | 0.4828 → 0.8727 | 1 → 2 |
| MIS-0017-v01 | 4 | COM-0008 | Guiada | 0.7648 | falla | 0.0000 → -0.7648 | 0 → 1 | -0.7832 → -0.0548 | 1 → 2 |
| MIS-0031-v01 | 1 | COM-0002 | Estándar | 0.6250 | falla | 0.0000 → -0.6250 | 0 → 1 | 0.0000 → 0.6250 | 0 → 1 |
| MIS-0031-v01 | 2 | COM-0008 | Estándar | 0.5434 | falla | -0.7648 → -1.2823 | 1 → 2 | -0.3223 → 0.1952 | 1 → 2 |
| MIS-0031-v01 | 3 | COM-0009 | Guiada | 0.6778 | falla | -1.2166 → -1.8327 | 2 → 3 | -1.5000 → -0.8222 | 0 → 1 |
| MIS-0031-v01 | 4 | COM-0008 | Estándar | 0.4495 | falla | -1.2823 → -1.6909 | 2 → 3 | -0.2675 → 0.1607 | 1 → 2 |

Errores repetidos al terminar (veces por código): map[ERR-0001:1 ERR-0003:1 ERR-0004:1 ERR-0005:1 ERR-0007:3 ERR-0017:1]

Recomendación tras cada misión (regla · misión · P · motivo):
- tras MIS-0001-v01 → regla «cercana_a_tu_nivel» → **MIS-0031** (P = 68 %) · es la más cercana a tu nivel
- tras MIS-0017-v01 → regla «error_repetido» → **MIS-0024** (P = 76 %) · repetiste el error «Ignora una condición que modifica el tratamiento» y esta misión refuerza esa competencia
- tras MIS-0031-v01 → regla «error_repetido» → **MIS-0024** (P = 59 %) · repetiste el error «Ignora una condición que modifica el tratamiento» y esta misión refuerza esa competencia

## Elección de versión según θ (MIS-0001 · parada 1 · COM-0003)

| θ | P «Guiada» (d = -1.64) | P «Estándar» (d = 0.62) | elegida por el motor | elegida por el pseudocódigo |
| --- | --- | --- | --- | --- |
| -3 | 0.4028 | 0.2695 | Guiada | Guiada |
| -1 | 0.7405 | 0.3734 | Guiada | Guiada |
| +0 | 0.8778 | 0.5115 | Guiada | Guiada |
| +1 | 0.9499 | 0.6945 | Estándar | Estándar |
| +3 | 0.9928 | 0.9362 | Estándar | Estándar |

## Comparación de recomendaciones

- «acierta todo» recibe **MIS-0026** (regla «cercana_a_tu_nivel», P = 76 %).
- «falla todo» recibe **MIS-0024** (regla «error_repetido», competencia COM-0008, P = 59 %): repetiste el error «Ignora una condición que modifica el tratamiento» y esta misión refuerza esa competencia

## Competencias

- Filas de recurso tipo Competencia: **21**; códigos distintos: **11**; nombres distintos: **11**.
- «acierta todo»: n por competencia en estado_competencia = map[COM-0002:1 COM-0003:1 COM-0004:1 COM-0005:2 COM-0008:3 COM-0009:3] (coincide con sus respuestas)
- «falla todo»: n por competencia en estado_competencia = map[COM-0002:1 COM-0003:1 COM-0004:1 COM-0005:2 COM-0008:3 COM-0009:3] (coincide con sus respuestas)
- Insertar `COM-9999` en estado_competencia se rechaza: `ERROR: la competencia COM-9999 no existe en el banco (ningún recurso de tipo Competencia tiene ese código) (SQLSTATE 23503)`

## Registros guardados

- `intento` con respuesta: **22** · `decision_adaptativa` tipo Variante: **37** · tipo Misión: **6**

## Reimportar no pisa lo aprendido

- Mismo archivo otra vez: estado «Cargada»; dificultad_motor y n_respuestas de las 128 variantes idénticos.
- Cambiar `dificultad_estimada` de VAR-0001-v01 (Básica → Avanzada) estando usada: estado «Con bloqueos» (regla K15) y la calibración sigue igual.
