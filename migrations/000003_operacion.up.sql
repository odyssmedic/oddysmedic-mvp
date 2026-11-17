-- =====================================================================================
-- Migración 3 · Operación (DER v2, parte 2; sección 7)
--
-- Lo que genera la plataforma mientras el alumno juega. Nada de esto viene del Excel.
--
-- Regla de oro del DER: desde cualquier intento se recorre
--     intento → variante → pregunta → nodo → caso
-- y se reconstruye exactamente qué vio el alumno.
--
-- Extensiones al DER, explicadas en docs/DECISIONES.md:
--   D-09  decision_adaptativa: tipo, posicion_id, variante_elegida_id, detalle
--   D-10  intento: probabilidad_estimada, theta_antes, theta_despues
-- =====================================================================================

-- estudiante: quién juega. Hoy se crea anónimo; la autenticación llegará después.
CREATE TABLE estudiante (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    universidad_codigo text REFERENCES catalogo (codigo),
    etapa_academica    text CHECK (etapa_academica IN (
        '1.º año', '2.º año', '3.º año', '4.º año', '5.º año', '6.º año', '7.º año',
        'Internado', 'Residente', 'Otro'
    )),
    creado_en          timestamptz NOT NULL DEFAULT now()
);

-- sesion: una exposición de un estudiante a una misión (revisión exacta).
CREATE TABLE sesion (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    estudiante_id        uuid NOT NULL REFERENCES estudiante (id),
    mision_id            uuid NOT NULL REFERENCES mision (id),
    inicio               timestamptz NOT NULL DEFAULT now(),
    fin                  timestamptz,
    estado               text NOT NULL DEFAULT 'En curso'
        CHECK (estado IN ('En curso', 'Finalizada', 'Abandonada')),
    modo                 text NOT NULL DEFAULT 'Aprendizaje'
        CHECK (modo IN ('Aprendizaje', 'Examen')),
    proposito_exposicion text REFERENCES catalogo (codigo),  -- por qué se le dio esta misión
    no_se_habilitado     boolean NOT NULL DEFAULT true,
    es_demo              boolean NOT NULL DEFAULT false,

    CONSTRAINT sesion_fin_posterior CHECK (fin IS NULL OR fin >= inicio)       -- K17
);

CREATE INDEX sesion_estudiante_idx ON sesion (estudiante_id, inicio DESC);
CREATE INDEX sesion_mision_idx ON sesion (mision_id);

-- -------------------------------------------------------------------------------------
-- intento: la tabla más importante para el tutor. Un paso mostrado y su respuesta.
--
-- Ciclo de vida (D-21): nace «Pendiente» cuando el servidor muestra la parada
-- (mostrado_en) y se completa UNA sola vez cuando el alumno responde. Después no se toca.
-- -------------------------------------------------------------------------------------
CREATE TABLE intento (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sesion_id   uuid NOT NULL REFERENCES sesion (id),
    posicion_id uuid NOT NULL,
    variante_id uuid NOT NULL,
    -- Copia de la pregunta, igual que en posicion_variante: permite que las claves foráneas
    -- compuestas garanticen que la variante y la opción son de la pregunta que se mostró.
    pregunta_id uuid NOT NULL,
    opcion_id   uuid,                                 -- vacío si «No sé», omisión o pendiente
    tipo_respuesta text NOT NULL DEFAULT 'Pendiente'
        CHECK (tipo_respuesta IN ('Opción', 'No sé', 'Omisión', 'Pendiente')),
    resultado      text CHECK (resultado IN ('Correcta', 'Incorrecta', 'No sé')),
    mostrado_en    timestamptz NOT NULL DEFAULT now(),
    respondido_en  timestamptz,
    tiempo_inactivo_s int CHECK (tiempo_inactivo_s >= 0),       -- pestaña oculta
    confianza      text NOT NULL DEFAULT 'No recogida'
        CHECK (confianza IN ('Poco', 'Algo', 'Mucho', 'No recogida')),
    cambio_respuesta boolean NOT NULL DEFAULT false,
    ayuda_recibida text NOT NULL DEFAULT 'Ninguna'
        CHECK (ayuda_recibida IN ('Ninguna', 'Pista', 'Guiada')),
    n_intento      int NOT NULL DEFAULT 1 CHECK (n_intento >= 1),  -- veces que vio esa pregunta

    -- Fotos del motor en el momento de calificar (D-10). Vacías si no hubo evidencia.
    probabilidad_estimada numeric,                    -- P que el motor esperaba
    theta_antes           numeric,                    -- θ del alumno antes de responder
    theta_despues         numeric,                    -- θ del alumno después

    -- Un intento por posición dentro de una sesión.
    UNIQUE (sesion_id, posicion_id),
    -- «La variante es de esa posición»: tiene que existir como fila autorizada.
    FOREIGN KEY (posicion_id, variante_id) REFERENCES posicion_variante (posicion_id, variante_id),
    FOREIGN KEY (variante_id, pregunta_id) REFERENCES variante (id, pregunta_id),
    -- «La opción elegida pertenece a la pregunta que el alumno realmente vio» (K18).
    FOREIGN KEY (opcion_id, pregunta_id) REFERENCES opcion (id, pregunta_id),

    CONSTRAINT intento_respuesta_posterior CHECK (respondido_en IS NULL OR respondido_en >= mostrado_en),  -- K17
    -- K18: solo el tipo «Opción» lleva opción.
    CONSTRAINT intento_opcion_segun_tipo CHECK ((tipo_respuesta = 'Opción') = (opcion_id IS NOT NULL)),
    -- Cada tipo de respuesta tiene su resultado posible. «Pendiente» y «Omisión» no se califican.
    CONSTRAINT intento_resultado_segun_tipo CHECK (
        (tipo_respuesta = 'Opción' AND resultado IN ('Correcta', 'Incorrecta'))
        OR (tipo_respuesta = 'No sé' AND resultado = 'No sé')
        OR (tipo_respuesta IN ('Omisión', 'Pendiente') AND resultado IS NULL)
    ),
    CONSTRAINT intento_pendiente_sin_respuesta CHECK ((tipo_respuesta = 'Pendiente') = (respondido_en IS NULL)),
    -- K17: el tiempo inactivo no puede superar al tiempo de respuesta (se redondea hacia arriba).
    CONSTRAINT intento_inactivo_acotado CHECK (
        tiempo_inactivo_s IS NULL OR respondido_en IS NULL
        OR tiempo_inactivo_s <= ceil(extract(epoch FROM (respondido_en - mostrado_en)))
    )
);

CREATE INDEX intento_pregunta_idx ON intento (pregunta_id);
CREATE INDEX intento_variante_idx ON intento (variante_id);

-- -------------------------------------------------------------------------------------
-- estado_competencia: la memoria del tutor. Es θ[s, c] y n[s, c] del pseudocódigo.
-- Decisión D9: por CÓDIGO lógico de competencia (COM-0003), no por id de revisión, para
-- que una nueva versión de la competencia no borre lo aprendido.
-- -------------------------------------------------------------------------------------
CREATE TABLE estado_competencia (
    estudiante_id      uuid NOT NULL REFERENCES estudiante (id),
    competencia_codigo text NOT NULL,
    theta              numeric NOT NULL DEFAULT 0,
    n                  int     NOT NULL DEFAULT 0 CHECK (n >= 0),
    estado             text    NOT NULL DEFAULT 'Sin evidencia suficiente'
        CHECK (estado IN ('Sin evidencia suficiente', 'En progreso', 'Refuerzo sugerido', 'Adecuado')),
    actualizado_en     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (estudiante_id, competencia_codigo)
);

-- regla_adaptacion: reglas «si pasa esto, haz esto». La edita el equipo técnico.
CREATE TABLE regla_adaptacion (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo        text NOT NULL,                      -- RAD-0001 (banco) o MOT-0001 (motor)
    version       int  NOT NULL CHECK (version >= 1),
    clave_excel   text NOT NULL UNIQUE,
    prioridad     int  NOT NULL,
    disparador    text NOT NULL,                      -- Antes de misión, Después de misión
    condicion     text NOT NULL,
    accion        text NOT NULL,
    parametros    jsonb NOT NULL DEFAULT '{}'::jsonb,
    habilitada    boolean NOT NULL DEFAULT false,
    version_motor text NOT NULL,
    UNIQUE (codigo, version)
);

-- -------------------------------------------------------------------------------------
-- decision_adaptativa: explica por qué el alumno vio lo que vio. Una fila por decisión.
--
-- Es REGISTRAR-DECISIÓN del pseudocódigo, que se usa para dos cosas (D-09):
--   tipo = 'Misión'   → una recomendación de RECOMENDAR-MISIÓN
--   tipo = 'Variante' → la variante que ELEGIR-VARIANTE fijó para una posición.
--                       Las filas «Variante» de una sesión son, juntas, su PLAN.
-- -------------------------------------------------------------------------------------
CREATE TABLE decision_adaptativa (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    estudiante_id         uuid NOT NULL REFERENCES estudiante (id),
    sesion_origen_id      uuid REFERENCES sesion (id),      -- sesión que dio la evidencia
    regla_id              uuid NOT NULL REFERENCES regla_adaptacion (id),
    mision_elegida_id     uuid NOT NULL REFERENCES mision (id),
    sesion_destino_id     uuid REFERENCES sesion (id),      -- sesión en la que se aplicó
    probabilidad_estimada numeric,
    motivo                text NOT NULL,
    fecha                 timestamptz NOT NULL DEFAULT now(),
    es_demo               boolean NOT NULL DEFAULT false,

    tipo                text NOT NULL CHECK (tipo IN ('Misión', 'Variante')),
    posicion_id         uuid REFERENCES posicion (id),
    variante_elegida_id uuid REFERENCES variante (id),
    detalle             jsonb NOT NULL DEFAULT '{}'::jsonb,  -- P de cada candidata, error, distancia

    -- Una decisión de variante siempre dice en qué posición, qué variante y en qué sesión.
    CONSTRAINT decision_variante_completa CHECK (
        (tipo = 'Variante' AND posicion_id IS NOT NULL AND variante_elegida_id IS NOT NULL
            AND sesion_destino_id IS NOT NULL)
        OR (tipo = 'Misión' AND posicion_id IS NULL AND variante_elegida_id IS NULL)
    )
);

-- El plan de una sesión tiene una sola variante por posición.
CREATE UNIQUE INDEX decision_plan_idx ON decision_adaptativa (sesion_destino_id, posicion_id)
    WHERE tipo = 'Variante';
CREATE INDEX decision_estudiante_idx ON decision_adaptativa (estudiante_id, fecha DESC);

-- feedback_sesion: la opinión del alumno al cerrar el caso (1 a 5 y un comentario).
CREATE TABLE feedback_sesion (
    sesion_id    uuid PRIMARY KEY REFERENCES sesion (id),
    calificacion int  NOT NULL CHECK (calificacion BETWEEN 1 AND 5),
    comentario   text,
    creado_en    timestamptz NOT NULL DEFAULT now()
);

-- -------------------------------------------------------------------------------------
-- evidencia (VISTA): cruza cada intento calificado con las etiquetas del contenido.
-- No se guarda: se calcula al consultarla, así nunca queda desactualizada.
-- Una fila por intento y por competencia de la pregunta (principal y secundarias).
-- -------------------------------------------------------------------------------------
CREATE VIEW evidencia AS
SELECT
    i.id                         AS intento_id,
    s.estudiante_id              AS estudiante_id,
    competencia.codigo           AS competencia_codigo,
    vr.rol                       AS rol,
    (i.resultado = 'Correcta')   AS correcta,
    error.codigo                 AS error_codigo,
    c.codigo                     AS caso_codigo,
    -- Sesiones anteriores del mismo alumno sobre el mismo caso lógico (cualquier versión).
    (SELECT count(*)
       FROM sesion s2
       JOIN mision m2 ON m2.id = s2.mision_id
       JOIN caso c2 ON c2.id = m2.caso_id
      WHERE s2.estudiante_id = s.estudiante_id
        AND c2.codigo = c.codigo
        AND s2.inicio < s.inicio)                    AS previas_caso,
    -- Veces que ya se le había mostrado la misma pregunta lógica (K21: se cuenta por «mostrado»).
    (SELECT count(*)
       FROM intento i2
       JOIN sesion s2 ON s2.id = i2.sesion_id
       JOIN pregunta p2 ON p2.id = i2.pregunta_id
      WHERE s2.estudiante_id = s.estudiante_id
        AND p2.codigo = p.codigo
        AND i2.mostrado_en < i.mostrado_en)          AS previas_pregunta
FROM intento i
JOIN sesion s ON s.id = i.sesion_id
JOIN pregunta p ON p.id = i.pregunta_id
JOIN nodo n ON n.id = p.nodo_id
JOIN caso c ON c.id = n.caso_id
JOIN vinculo_recurso vr ON vr.pregunta_id = p.id AND vr.rol IN ('Principal', 'Secundaria')
JOIN recurso competencia ON competencia.id = vr.recurso_id AND competencia.tipo = 'Competencia'
LEFT JOIN opcion o ON o.id = i.opcion_id
LEFT JOIN recurso error ON error.id = o.error_principal_id
-- Solo aportan evidencia las respuestas calificadas: una omisión o un pendiente, no.
WHERE i.tipo_respuesta IN ('Opción', 'No sé');
