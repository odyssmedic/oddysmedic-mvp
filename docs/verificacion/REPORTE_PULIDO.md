# Reporte · Pulido de resultado y progreso

Rama `t3d-pulido` (desde `t3c-onboarding`). Sin push. Capturas en 375 / 768 / 1280 px:

- **Antes:** `docs/verificacion/capturas_pulido/antes/` (las de la Tarea 3C: `resultado-con-refuerzo-*`, `progreso-*`).
- **Después:** `docs/verificacion/capturas_pulido/despues/` (mismo tipo de alumno: una misión fallada con refuerzo) y
  `.../bruno/` (Bruno, con muchas decisiones y errores, cerrado y expandido).

Sin tocar (como pediste): la bienvenida, el «P 73 %» de «Decisiones del sistema» y las dos anotaciones pendientes («nuevo» y «Debe tener ícono»).

## Resultado de la misión

| # | Punto | Qué se hizo | Capturas |
| --- | --- | --- | --- |
| 1 | Ruta del encabezado | Sale del encabezado y va en su propia fila, **centrada respecto del contenido** (la prueba mide el centro de la ruta contra el de la página: < 4 px). En 375 px sigue a lo ancho. | `resultado-con-refuerzo-*` |
| 2 | «Tiempo» | Sin gráfico de barras. Una frase: total + «más rápido / más lento / dentro de lo esperado (≈ N min)» (margen de ±20 %) y «Donde más te detuviste: <parada> (<tiempo>)». La tarjeta ya no se estira a la altura del donut. Se retiró `TimeBars` (ya no tenía uso). | `resultado-con-refuerzo-*` |
| 3 | «Qué pasó en cada parada» | Línea de tiempo vertical de tarjetas: punto de color (acierto / error / «No sé»), parada y tiempo, «Tu respuesta», «Correcta» (si falló), «Error probable» (si existe) y «Ver explicación» desplegable, cerrado por defecto. El refuerzo va en una tarjeta distinta (borde punteado violeta, etiqueta «Tipo examen» y su enunciado en texto normal). | `resultado-con-refuerzo-*`, `resultado-explicacion-abierta-*` |
| 4 | «Tu siguiente misión» | `position: sticky` en pantallas anchas (> 1000 px): al hacer scroll queda a la vista (probado). | — |

Detalle: la «marca de color» de la tarjeta usa aguamarina para acierto (significa «correcto» en todo el producto), rojo para error y gris para «No sé».

## Progreso

| # | Punto | Qué se hizo | Capturas |
| --- | --- | --- | --- |
| 5 | Mapa | Los nodos «Por descubrir» miden lo mismo que los de pacientes y llevan una silueta con «?». **Solo el siguiente nodo pulsa** (`nodo-pulso`, 2,6 s, suave); con `prefers-reduced-motion`, sin pulso. | `progreso-*` |
| 6 | «Decisiones del sistema» | Línea de tiempo con **fecha y hora** de cada decisión; decisiones **consecutivas iguales** (mismo tipo, elección y motivo) en una sola entrada con «Se repitió ×N»; las **últimas 5** y «Ver todas (N)». Conserva el «P %». La agrupación es una función pura (`utilidades/decisiones.ts`) con pruebas unitarias. | `bruno/progreso-*`, `bruno/progreso-expandido-*` |
| 7 | Competencias | La tabla pasa a **tarjetas agrupadas por estado**: «Refuerzo sugerido», «En progreso», «Adecuado» y «Sin evidencia suficiente» (los dos primeros en tu orden; «Adecuado» va antes de los que no tienen evidencia). Dentro de cada grupo, de menor a mayor nivel. Cada tarjeta: nombre, anillo de nivel, respuestas y tendencia; «Ver cómo calcula el sistema» sigue mostrando θ, n y σ(θ). | `progreso-*` |
| 8 | «Errores que más se repiten» | Los 5 principales y «Ver más (N)» / «Ver menos». | `bruno/progreso-*`, `bruno/progreso-expandido-*` |

## Pruebas

- `e2e/api/09-pulido.spec.ts`: frase de tiempo sin barras, tarjetas con la explicación plegada y la del refuerzo; ruta centrada y
  tarjeta fija al hacer scroll; nodos del mismo tamaño con silueta y pulso solo en el siguiente (y sin pulso con reduced-motion);
  decisiones (5 + «Ver todas», con fecha), errores (5 + «Ver más») y competencias en orden y por estado.
- `e2e/demo/decisiones.spec.ts`: unitaria de la agrupación (consecutivas, separadas por otra, motivo distinto, vacío).
- `tsc` (con el `tsconfig` de `HEAD`), e2e `api` (34) y `demo` (5) en verde.

## Aparte: la ficha de la misión «con la versión anterior»

La captura que enviaste de «Tu ruta» (5 paradas, 3 arriba y 2 abajo) es de una versión previa a la corrección de la ruta. En el
stack de Docker actual la ruta de 5 paradas sale completa en una fila (verificado a 1780 px). Si ves lo anterior, el navegador o
el servidor que abres no es el de `docker compose` (puerto 5173): recarga a fondo (`Ctrl+F5`) o revisa si hay otro `pnpm dev`
corriendo con código viejo.
