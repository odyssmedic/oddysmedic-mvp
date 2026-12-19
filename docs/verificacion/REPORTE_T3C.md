# Reporte · Tarea 3C — Bienvenida, tutorial mejorado y transiciones

Rama `t3c-onboarding` (desde `t3-experiencia`). Sin push. Decisiones D-48 a D-52 en `docs/DECISIONES.md`.

## Qué se hizo

1. **Bienvenida (D-48).** Tres pantallas a pantalla completa antes del primer inicio (`/bienvenida`): qué es OddysMedic,
   cómo funciona y «Empezar»; se pueden saltar. Sin «evaluación» ni «examen» (lo comprueba un e2e). Una sola vez por
   alumno: `estudiante.bienvenida_vista`, `GET /api/estado-del-alumno`, `POST /api/bienvenida/completar`. «Reiniciar este
   perfil» la reactiva; Bruno no la ve. `/inicio` desvía a la bienvenida si está pendiente.
2. **Tutorial (D-51).** Bloquea todo lo que no es el paso (`inert` sobre `#root` + portal; los atajos 1–4 también). Halo
   con el resto oscurecido, que **pulsa 3 veces** y queda fijo (sin pulso con reduced-motion). Tarjeta anclada al elemento,
   sin taparlo; hoja inferior hasta 520 px; se reacomoda al cambiar de paso, scroll o tamaño. Pasos nuevos: **refuerzo**
   («Si te equivocas, al final puede aparecer una pregunta tipo examen. Te diremos de dónde viene») y **final** («¡Ahora te
   toca a ti! Prueba completando este caso» → «Empezar», que desbloquea). Tras la revisión: **animación entre pasos** (el
   foco y la tarjeta se deslizan; el texto entra con un fundido; sin movimiento con reduced-motion).
3. **Origen del refuerzo (D-49, D-50).** `Parada.origen`: la fuente real si hay (`fuente_opcional`, p. ej. «ENAM 2023») o
   «Práctica basada en el caso de <paciente>» (columna `pregunta_origen`, `pregunta.origen_codigo`, migración `000010`). La
   primera vez se explica qué es el refuerzo (`estudiante.refuerzo_explicado`, `POST /api/refuerzo/explicado`).
4. **Transiciones (D-52).** Fundido de 180 ms al cambiar de pantalla, siluetas grises quietas al cargar, feedback con
   entrada suave (ya existía), sin animar cada clic; todo con `prefers-reduced-motion`.

## Ajustes tras revisar las capturas (observaciones del 18/12)

Hechos:

- **Bruno ya no ve la bienvenida.** Era la base de la demo sin re-sembrar tras la migración `000010`; `preparar_demo.sh` lo
  deja con la bienvenida y la explicación del refuerzo vistas (probado: `bienvenida_pendiente = false`).
- **Refuerzo menos cargado:** la etiqueta y el origen comparten línea; la explicación de la primera vez va **debajo de la
  pregunta**, compacta. El texto viejo «Reformulada de PRE-0009…» venía de la base sin recargar: ahora el origen es corto.
- **Animación entre pasos del tutorial** (ver arriba).
- **Inicio:** saludo más grande; indicador «Conociendo tu nivel» y «Reiniciar este perfil» a la derecha del saludo (ya no
  debajo, restando altura); el reinicio es un botón con icono; «Misiones recientes» va enmarcada en su tarjeta.
- **Resultado:** la ruta ocupa todo su bloque con las paradas repartidas por igual; la barra de tiempo del **refuerzo va de
  otro color** (violeta); en «Tus competencias», sin nivel anterior se lee «Primer nivel · 37 %» en vez de «— → 37 %»; la
  tarjeta «Tu siguiente misión» acompaña el scroll (sticky) en lugar de dejar un hueco.
- **Ficha de la misión:** la ruta se reparte en tantas columnas como paradas, todas centradas (antes estaba hecha para 3);
  «Qué vas a practicar» gana presencia (título, tarjetas más grandes y una frase guía).

## Segunda ronda de ajustes (respuestas del 18/12)

- **«Barra de paradas» → era la ruta de la ficha de la misión**, no la de la sesión: estaba hecha para 3 paradas, así que
  con 4 o 5 las últimas quedaban fuera de la línea. Ya se reparte en tantas columnas como paradas (verificado con 4). La
  ruta de la sesión sí abarca todas las paradas (verde = respondida, gris = pendiente).
- **Pantalla intermedia del refuerzo** (modal «Pregunta de refuerzo» → «Ver la pregunta»), D-53.
- **Cronómetro al pie**, a la derecha (la flecha de tu nota).
- **Explorar:** mapas más compactos (sin espacio vacío) y **filtro Todas / Por hacer / Hechas**.
- **Progreso:** errores resaltados en rojo y sin hueco (las «Decisiones del sistema» pasaron a la columna izquierda).
- **Bienvenida:** queda pendiente hasta que tengas el diseño.

Pendientes (hace falta tu criterio o un rediseño mayor; no los toqué):

- **«Qué pasó en cada parada» (resultado) y la tabla de «Competencias» (progreso)** «muy formato lista».
- **Progreso:** nodos «Por descubrir» más grandes y animados; «Decisiones del sistema» como línea de tiempo oculta/plegable.
- **Resultado:** la ruta quedó más ancha pero sigue alineada a la izquierda del encabezado, no centrada.
- Anotaciones que no pude leer: el círculo «nuevo» sobre la tarjeta «Tu siguiente misión» del inicio.

## Pruebas

- Back: `go vet` y `go test ./...` en verde (nuevas: bienvenida, origen y explicación del refuerzo, `pregunta_origen` X09).
- Front: `tsc` (con el `tsconfig` de `HEAD`), e2e `demo` (2) y `api` (28, incluido `08-onboarding-t3c`: bienvenida una sola
  vez, durante el tutorial no se puede responder, «Saltar» desbloquea, el último paso lleva a la misión activa, la tarjeta
  no tapa lo señalado en 1280 y 375 px, el refuerzo muestra su origen, el halo pulsa 3 veces / fijo con reduced-motion, y el
  foco se desliza entre pasos / sin movimiento con reduced-motion).
- Corregido un error de las pruebas: tras elegir «alumno nuevo», `/inicio` es una parada intermedia antes de la bienvenida; el
  helper `saltarBienvenida` ahora espera el resultado final.

## Capturas (375 / 768 / 1280) — `docs/verificacion/capturas_t3c/`

`bienvenida-1..3`, `tutorial-paso1..7` (cada paso con su halo; el 6 es el aviso del refuerzo y el 7 el mensaje final),
`refuerzo-modal`, `refuerzo-origen`, `skeleton-carga`, `inicio-nuevo`, `ficha-mision`, `resultado-con-refuerzo`,
`sesion-cronometro-abajo`, `explorar-mundos`, `explorar-territorios`, `explorar-filtro-hechas`, `explorar-filtro-por-hacer`,
`progreso` y el video
`tutorial-1280.webm` (tutorial completo a 1280 px). El video es `.webm` (no GIF): se abre en cualquier navegador.

## Notas

- Docker Desktop se colgó durante esta tarea (la compilación de imágenes quedó detenida y `docker ps` dejó de responder);
  se retomó tras reiniciarlo. La demo se preparó al final con `preparar_demo.sh`.
