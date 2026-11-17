# Arquitectura de OddysMedic (modelo C4)

Documentada a partir del código real: migraciones, repositorio Go y front. Cada diagrama vive en un `.mmd` (Mermaid) y está embebido en el `.md` de su nivel.

## Recorrido

| # | Nivel | Documento | Diagramas |
| --- | --- | --- | --- |
| 1 | C1 · Contexto | [01_contexto.md](01_contexto.md) | `01_contexto.mmd` |
| 2 | C2 · Contenedores | [02_contenedores.md](02_contenedores.md) | `02_contenedores.mmd`, `02b_despliegue.mmd` |
| 3 | C3 · Componentes de la API | [03_componentes_api.md](03_componentes_api.md) | `03a_api_peticion.mmd`, `03b_api_servicios.mmd`, `03c_api_repositorios.mmd`, `03d_api_importacion.mmd` |
| 4 | C3 · Componentes del front | [03_componentes_front.md](03_componentes_front.md) | `03e_front_capas.mmd`, `03f_front_rutas.mmd`, `03g_front_datos.mmd` |
| 5 | C4 · Datos, vista general | [04_datos.md](04_datos.md) | `04_datos_general.mmd` |
| 6 | C4 · Datos, por módulo | [04_datos.md](04_datos.md) | `04_m1_navegacion.mmd` a `04_m8_motor.mmd` |
| 7 | Divergencias | [05_divergencias.md](05_divergencias.md) | — |

El esquema volcado de la base está en [schema.sql](schema.sql).

## Leyenda

**Notación pata de gallo** (diagramas por módulo), leída desde la tabla padre hacia la hija:

| Símbolo | Significa |
| --- | --- |
| `\|\|` | exactamente uno |
| `\|o` | cero o uno |
| `o{` | cero o muchos |
| `\|{` | uno o muchos |
| línea continua / punteada | relación con FK / referencia lógica sin FK |
| `PK`, `FK`, `UK` | clave primaria, foránea, única |

**Módulos de datos** (relleno claro, borde del color del módulo; los stubs tienen borde discontinuo del color de su módulo de origen):

| Módulo | Color | Tablas |
| --- | --- | --- |
| M1 Navegación y catálogos | azul `#1E88E5` | mundo, territorio, catalogo |
| M2 Caso clínico | verde `#43A047` | caso, caso_etiqueta, evento, nodo |
| M3 Preguntas | ámbar `#F9A825` | pregunta, opcion, variante, variante_dato, regla_dato |
| M4 Recursos pedagógicos | púrpura `#8E24AA` | recurso, vinculo_recurso |
| M5 Misiones | turquesa `#00897B` | mision, posicion, posicion_variante |
| M6 Validación y carga | marrón `#6D4C41` | validacion, importacion |
| M7 Alumno y sesiones | naranja `#EF6C00` | estudiante, sesion, intento, feedback_sesion |
| M8 Motor adaptativo | índigo `#3949AB` | estado_competencia, regla_adaptacion, decision_adaptativa, vista evidencia |

**Capas de la API** (relleno sólido, texto blanco):

| Capa | Color |
| --- | --- |
| arranque / CLI | gris azulado `#455A64` |
| http (router, middleware) | azul `#0277BD` |
| controller | cian oscuro `#00838F` |
| service | verde `#558B2F` |
| motor | violeta `#6A1B9A` |
| importer | magenta `#AD1457` |
| repository | naranja oscuro `#E65100` |
| soporte (dto, config) | gris `#757575` |

**Capas del front:**

| Capa | Color |
| --- | --- |
| arranque (`main`, `App`) | gris azulado `#455A64` |
| pages | índigo `#283593` |
| components | cian `#0097A7` |
| hooks | oliva `#827717` |
| datos (contexto, fuente) | marrón `#4E342E` |
| fuentes (Api / Mock) | ámbar `#F9A825` (texto oscuro) |
| cliente API | verde azulado `#00695C` |
| utilidades | gris `#757575` |

**C1 y C2:** persona `#08427B`, sistema `#1168BD`, contenedor `#438DD5`, externo gris claro con borde discontinuo.

**Rojo `#D32F2F`:** reservado para dependencias que rompen las capas (marcadas con ⚠) y para lo que falta definir. Ningún módulo ni capa usa ese color.

## Regenerar

- Los `.mmd` se validan con `mmdc` (`@mermaid-js/mermaid-cli`).
- `schema.sql` se obtiene con el comando de [04_datos.md](04_datos.md).
