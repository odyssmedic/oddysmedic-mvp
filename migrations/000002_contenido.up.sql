-- =====================================================================================
-- Migración 2 · Contenido clínico (DER v2, parte 1; secciones 6.2 a 6.5)
--
-- Lo que viene del banco del equipo médico: el paciente, su historia en el tiempo, las
-- decisiones, las preguntas con sus opciones y variantes, los recursos y las misiones.
--
-- Dos familias de tablas:
--   * Versionadas (caso, recurso, pregunta, variante, mision): una fila por revisión.
--     Llevan codigo + version únicos, clave_excel única y estado editorial (decisión D1).
--   * No versionadas (evento, nodo, opcion, variante_dato, ...): pertenecen a una revisión
--     concreta de su padre y solo llevan id + clave_excel.
--
-- «Privado» en un comentario significa que la columna NUNCA se envía al navegador del
-- alumno (decisión D13: contrato de visibilidad).
--
-- Extensión al DER (docs/DECISIONES.md, D-11): la columna `huella` de las tablas versionadas
-- guarda un hash del contenido importado, para saber si una revisión cambió (regla K15).
-- =====================================================================================

-- -------------------------------------------------------------------------------------
-- caso: el paciente completo y reutilizable. No pertenece a ninguna misión ni territorio.
-- -------------------------------------------------------------------------------------
CREATE TABLE caso (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo           text NOT NULL,                   -- identidad lógica: CAS-0001
    version          int  NOT NULL CHECK (version >= 1),
    clave_excel      text NOT NULL UNIQUE,            -- clave de revisión del banco: CAS-0001-v01
    estado_editorial text NOT NULL
        CHECK (estado_editorial IN ('Borrador', 'Listo para revisión', 'Observado', 'Validado', 'Retirado')),
    es_demo          boolean NOT NULL,                -- true = nunca en producción ni analítica
    creado_en        date NOT NULL DEFAULT CURRENT_DATE,
    modificado_en    date NOT NULL DEFAULT CURRENT_DATE,
    huella           text NOT NULL,                   -- hash del contenido (D-11)

    titulo_interno       text NOT NULL,               -- privado: suele nombrar el diagnóstico
    alias_paciente       text,                        -- nombre ficticio (Elena)
    edad                 numeric,
    estado_edad          text NOT NULL
        CHECK (estado_edad IN ('Definido', 'No aplica', 'Pendiente', 'No definido')),
    unidad_edad          text CHECK (unidad_edad IN ('Años', 'Meses', 'Días')),
    sexo                 text NOT NULL
        CHECK (sexo IN ('Femenino', 'Masculino', 'Intersexual', 'No definido', 'Pendiente', 'No aplica')),
    motivo_consulta      text NOT NULL,
    historia_actual      text NOT NULL,
    antecedentes         text NOT NULL,
    alergias             text NOT NULL,
    contexto_asistencial text NOT NULL,
    contexto_geografico  text NOT NULL,
    idioma               text NOT NULL CHECK (idioma IN ('es', 'en', 'pt')),
    tema_codigo          text NOT NULL REFERENCES catalogo (codigo),  -- privado: revela el diagnóstico
    origen               text,                        -- privado (metadato editorial)
    autor                text,                        -- privado
    notas_editoriales    text,                        -- privado
    fuente               text,                        -- privado

    UNIQUE (codigo, version),
    -- Regla K03: con edad «Definido» hacen falta número ≥ 0 y unidad; con cualquier otro
    -- estado, edad y unidad van vacías.
    CONSTRAINT caso_edad_coherente CHECK (
        (estado_edad = 'Definido' AND edad IS NOT NULL AND edad >= 0 AND unidad_edad IS NOT NULL)
        OR (estado_edad <> 'Definido' AND edad IS NULL AND unidad_edad IS NULL)
    )
);

-- caso_etiqueta: etiquetas secundarias del caso. La clave es compuesta (no hay id propio).
CREATE TABLE caso_etiqueta (
    caso_id         uuid NOT NULL REFERENCES caso (id) ON DELETE CASCADE,
    etiqueta_codigo text NOT NULL REFERENCES catalogo (codigo),
    PRIMARY KEY (caso_id, etiqueta_codigo)
);

-- -------------------------------------------------------------------------------------
-- evento: un dato clínico que aparece en un momento de la historia (un laboratorio, un
-- signo, un diagnóstico, un tratamiento). `orden_clinico` dice cuándo aparece.
-- -------------------------------------------------------------------------------------
CREATE TABLE evento (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel           text NOT NULL UNIQUE,       -- EVE-0007
    caso_id               uuid NOT NULL REFERENCES caso (id) ON DELETE CASCADE,
    orden_clinico         int  NOT NULL CHECK (orden_clinico >= 0),
    momento_clinico       text NOT NULL REFERENCES catalogo (codigo),  -- fase: Pruebas, Tratamiento...
    tipo_evento           text NOT NULL REFERENCES catalogo (codigo),  -- Laboratorio, Signo...
    minuto_relativo       numeric,
    dato                  text NOT NULL,              -- nombre del dato: TSH, levotiroxina
    estado_dato           text NOT NULL
        CHECK (estado_dato IN ('Definido', 'No aplica', 'Pendiente', 'No definido')),
    valor_numero          numeric,
    valor_texto           text,
    unidad                text,
    ref_inferior          numeric,
    ref_superior          numeric,
    referencia_texto      text,
    interpretacion_dato   text,                       -- privado: Alto, Bajo, Normal...
    presencia             text CHECK (presencia IN ('Presente', 'Ausente')),
    rol_problema          text CHECK (rol_problema IN ('Principal', 'Secundario', 'Diferencial')),  -- privado
    evento_relacionado_id uuid,
    via                   text,
    frecuencia            text,
    duracion              text,
    nota_editorial        text,                       -- privado

    -- Esta pareja única existe solo para poder declarar la clave foránea de abajo.
    UNIQUE (id, caso_id),
    -- «El evento relacionado es del mismo caso» (K04) como clave foránea compuesta: al
    -- incluir caso_id, Postgres rechaza una relación entre eventos de casos distintos.
    CONSTRAINT evento_relacionado_mismo_caso
        FOREIGN KEY (evento_relacionado_id, caso_id) REFERENCES evento (id, caso_id),
    -- K04: «Definido» exige exactamente un valor (número o texto); los demás estados, ninguno.
    CONSTRAINT evento_un_valor CHECK (
        (estado_dato = 'Definido' AND (valor_numero IS NULL) <> (valor_texto IS NULL))
        OR (estado_dato <> 'Definido' AND valor_numero IS NULL AND valor_texto IS NULL)
    ),
    -- K04: un número sin unidad no se puede interpretar.
    CONSTRAINT evento_numero_con_unidad CHECK (valor_numero IS NULL OR unidad IS NOT NULL),
    -- K27: si hay los dos límites, el inferior no supera al superior.
    CONSTRAINT evento_rango_coherente CHECK (
        ref_inferior IS NULL OR ref_superior IS NULL OR ref_inferior <= ref_superior
    )
);

CREATE INDEX evento_caso_orden_idx ON evento (caso_id, orden_clinico);

-- -------------------------------------------------------------------------------------
-- nodo: un punto de decisión en la historia. `corte` es la barrera temporal: en este nodo
-- solo son elegibles los eventos con orden_clinico <= corte.
-- -------------------------------------------------------------------------------------
CREATE TABLE nodo (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel        text NOT NULL UNIQUE,          -- NOD-0001
    caso_id            uuid NOT NULL REFERENCES caso (id) ON DELETE CASCADE,
    tipo_decision      text NOT NULL REFERENCES catalogo (codigo),  -- Diagnóstico, Tratamiento...
    objetivo           text NOT NULL,                 -- privado: capacidad que evalúa
    corte              int  NOT NULL CHECK (corte >= 0),
    grupo_equivalencia text REFERENCES catalogo (codigo)
);

CREATE INDEX nodo_caso_idx ON nodo (caso_id);

-- -------------------------------------------------------------------------------------
-- recurso: competencias, errores probables, prerrequisitos, perlas y FAQ. Reutilizables.
-- -------------------------------------------------------------------------------------
CREATE TABLE recurso (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo           text NOT NULL,                   -- COM-0003, ERR-0001, PER-0002
    version          int  NOT NULL CHECK (version >= 1),
    clave_excel      text NOT NULL UNIQUE,            -- COM-0003-v01
    estado_editorial text NOT NULL
        CHECK (estado_editorial IN ('Borrador', 'Listo para revisión', 'Observado', 'Validado', 'Retirado')),
    es_demo          boolean NOT NULL,
    creado_en        date NOT NULL DEFAULT CURRENT_DATE,
    modificado_en    date NOT NULL DEFAULT CURRENT_DATE,
    huella           text NOT NULL,

    tipo      text NOT NULL CHECK (tipo IN ('Competencia', 'Error', 'Prerrequisito', 'Perla', 'FAQ')),
    titulo    text NOT NULL,
    contenido text NOT NULL,
    gravedad  text CHECK (gravedad IN ('No aplica', 'Habitual', 'Crítico potencial')),
    fuente    text,

    UNIQUE (codigo, version),
    -- La gravedad solo tiene sentido en los errores.
    CONSTRAINT recurso_gravedad_solo_error CHECK (
        tipo = 'Error' OR gravedad IS NULL OR gravedad = 'No aplica'
    )
);

CREATE INDEX recurso_tipo_codigo_idx ON recurso (tipo, codigo);

-- -------------------------------------------------------------------------------------
-- pregunta: la formulación concreta con la que se evalúa un nodo.
-- Decisión D2: la competencia NO va aquí, va en vinculo_recurso.
-- -------------------------------------------------------------------------------------
CREATE TABLE pregunta (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo           text NOT NULL,                   -- PRE-0001
    version          int  NOT NULL CHECK (version >= 1),
    clave_excel      text NOT NULL UNIQUE,            -- PRE-0001-v01
    estado_editorial text NOT NULL
        CHECK (estado_editorial IN ('Borrador', 'Listo para revisión', 'Observado', 'Validado', 'Retirado')),
    es_demo          boolean NOT NULL,
    creado_en        date NOT NULL DEFAULT CURRENT_DATE,
    modificado_en    date NOT NULL DEFAULT CURRENT_DATE,
    huella           text NOT NULL,

    nodo_id           uuid NOT NULL REFERENCES nodo (id),
    enunciado         text NOT NULL,
    formato           text NOT NULL CHECK (formato IN ('SBA')),  -- una sola mejor respuesta
    explicacion       text NOT NULL,                  -- solo se envía tras responder
    retroalimentacion text,
    modo_datos        text NOT NULL CHECK (modo_datos IN ('Manual cerrada', 'Reglas avanzadas')),
    responsable       text,
    fuente            text,

    UNIQUE (codigo, version)
);

CREATE INDEX pregunta_nodo_idx ON pregunta (nodo_id);

-- -------------------------------------------------------------------------------------
-- opcion: una alternativa de la pregunta. `es_correcta` nunca se envía antes de responder.
-- -------------------------------------------------------------------------------------
CREATE TABLE opcion (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel         text NOT NULL UNIQUE,         -- OPC-0001
    pregunta_id         uuid NOT NULL REFERENCES pregunta (id) ON DELETE CASCADE,
    orden               int  NOT NULL,
    texto               text NOT NULL,
    es_correcta         boolean NOT NULL,
    explicacion         text,                         -- solo se envía tras responder
    error_principal_id  uuid REFERENCES recurso (id),
    error_secundario_id uuid REFERENCES recurso (id),

    UNIQUE (pregunta_id, orden),
    -- Pareja única para la clave foránea compuesta de intento («la opción elegida es de la
    -- pregunta que el alumno vio»).
    UNIQUE (id, pregunta_id),
    -- K06: los errores probables solo van en los distractores y no pueden ser el mismo.
    CONSTRAINT opcion_errores_solo_en_distractores CHECK (
        NOT es_correcta OR (error_principal_id IS NULL AND error_secundario_id IS NULL)
    ),
    CONSTRAINT opcion_errores_distintos CHECK (
        error_principal_id IS NULL OR error_principal_id IS DISTINCT FROM error_secundario_id
    )
);

-- K06: como mucho una opción correcta por pregunta. Un índice único parcial lo garantiza:
-- solo indexa las filas correctas, así que dos correctas en la misma pregunta chocan.
-- (Que haya AL MENOS una lo comprueba el importador: una base no puede exigirlo fila a fila.)
CREATE UNIQUE INDEX opcion_una_correcta_idx ON opcion (pregunta_id) WHERE es_correcta;

-- -------------------------------------------------------------------------------------
-- variante: una configuración de qué información se muestra para una pregunta
-- (Estándar, Guiada). Decisión D3: la dificultad vive aquí.
-- -------------------------------------------------------------------------------------
CREATE TABLE variante (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo           text NOT NULL,                   -- VAR-0001
    version          int  NOT NULL CHECK (version >= 1),
    clave_excel      text NOT NULL UNIQUE,            -- VAR-0001-v01
    estado_editorial text NOT NULL
        CHECK (estado_editorial IN ('Borrador', 'Listo para revisión', 'Observado', 'Validado', 'Retirado')),
    es_demo          boolean NOT NULL,
    creado_en        date NOT NULL DEFAULT CURRENT_DATE,
    modificado_en    date NOT NULL DEFAULT CURRENT_DATE,
    huella           text NOT NULL,

    pregunta_id          uuid NOT NULL REFERENCES pregunta (id),
    nombre               text NOT NULL,               -- Estándar, Guiada
    dificultad_editorial text NOT NULL
        CHECK (dificultad_editorial IN ('Básica', 'Intermedia', 'Avanzada')),
    -- d[v] del motor Elo. Empieza en el valor que da el médico y el motor lo va moviendo.
    dificultad_motor     numeric,
    -- n[v] del motor: respuestas de todos los alumnos a esta variante. Extensión al DER (D-08).
    n_respuestas         int NOT NULL DEFAULT 0 CHECK (n_respuestas >= 0),
    tiempo_estimado_s    int CHECK (tiempo_estimado_s > 0),
    pide_confianza       boolean NOT NULL,
    permite_no_se        boolean NOT NULL,

    UNIQUE (codigo, version),
    UNIQUE (id, pregunta_id)                          -- para claves foráneas compuestas
);

CREATE INDEX variante_pregunta_idx ON variante (pregunta_id);

-- -------------------------------------------------------------------------------------
-- variante_dato: la LISTA BLANCA. Cada fila autoriza un dato visible para una variante:
-- o un campo estable del caso (edad, antecedentes...) o un evento. Lo no listado, no se ve.
-- -------------------------------------------------------------------------------------
CREATE TABLE variante_dato (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel  text NOT NULL UNIQUE,                -- VDA-0001
    variante_id  uuid NOT NULL REFERENCES variante (id) ON DELETE CASCADE,
    tipo_dato    text NOT NULL CHECK (tipo_dato IN ('Campo caso', 'Evento')),
    campo_caso   text,
    evento_id    uuid REFERENCES evento (id),
    funcion      text NOT NULL CHECK (funcion IN ('Esencial', 'Complementario')),
    orden_visual int  NOT NULL,

    UNIQUE (variante_id, orden_visual),
    -- K09: «Campo caso» lleva campo y no evento; «Evento» lleva evento y no campo.
    CONSTRAINT variante_dato_campo_o_evento CHECK (
        (tipo_dato = 'Campo caso' AND campo_caso IS NOT NULL AND evento_id IS NULL)
        OR (tipo_dato = 'Evento' AND evento_id IS NOT NULL AND campo_caso IS NULL)
    ),
    -- Solo los campos del caso que pueden mostrarse. Los privados (titulo_interno,
    -- tema_codigo, notas...) no están en la lista, así que ni siquiera pueden autorizarse.
    CONSTRAINT variante_dato_campo_permitido CHECK (
        campo_caso IS NULL OR campo_caso IN (
            'alias_paciente', 'edad', 'sexo', 'motivo_consulta', 'historia_actual',
            'antecedentes', 'alergias', 'contexto_asistencial', 'contexto_geografico'
        )
    )
);

-- -------------------------------------------------------------------------------------
-- regla_dato: políticas avanzadas por pregunta (Obligatorio, Permitido, Prohibido).
-- Opcional en el MVP; «Prohibido» siempre gana.
-- -------------------------------------------------------------------------------------
CREATE TABLE regla_dato (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel text NOT NULL UNIQUE,                 -- RDA-0001
    pregunta_id uuid NOT NULL REFERENCES pregunta (id) ON DELETE CASCADE,
    tipo_dato   text NOT NULL CHECK (tipo_dato IN ('Campo caso', 'Evento')),
    campo_caso  text,
    evento_id   uuid REFERENCES evento (id),
    permiso     text NOT NULL CHECK (permiso IN ('Obligatorio', 'Permitido', 'Prohibido')),
    motivo      text,

    CONSTRAINT regla_dato_campo_o_evento CHECK (
        (tipo_dato = 'Campo caso' AND campo_caso IS NOT NULL AND evento_id IS NULL)
        OR (tipo_dato = 'Evento' AND evento_id IS NOT NULL AND campo_caso IS NULL)
    )
);

CREATE INDEX regla_dato_pregunta_idx ON regla_dato (pregunta_id);

-- -------------------------------------------------------------------------------------
-- vinculo_recurso: une un recurso con UN destino. Decisión D4: una columna por tipo de
-- destino (en vez de objeto_tipo + objeto_id) para tener claves foráneas de verdad.
-- Aquí vive la competencia de cada pregunta: rol = 'Principal'.
-- -------------------------------------------------------------------------------------
CREATE TABLE vinculo_recurso (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel        text NOT NULL UNIQUE,          -- VIN-0001
    recurso_id         uuid NOT NULL REFERENCES recurso (id),
    rol                text NOT NULL CHECK (rol IN ('Principal', 'Secundaria', 'Prerrequisito', 'Apoyo')),
    pregunta_id        uuid REFERENCES pregunta (id) ON DELETE CASCADE,
    nodo_id            uuid REFERENCES nodo (id) ON DELETE CASCADE,
    caso_id            uuid REFERENCES caso (id) ON DELETE CASCADE,
    tema_codigo        text REFERENCES catalogo (codigo),
    recurso_destino_id uuid REFERENCES recurso (id),
    momento_uso        text CHECK (momento_uso IN (
        'Tras acierto', 'Tras error', 'Fin de misión', 'Refuerzo', 'Disponible para IA', 'Bajo solicitud'
    )),
    uso_automatico     boolean NOT NULL DEFAULT false,

    -- K08: exactamente un destino lleno. num_nonnulls cuenta cuántos argumentos no son NULL.
    CONSTRAINT vinculo_un_destino CHECK (
        num_nonnulls(pregunta_id, nodo_id, caso_id, tema_codigo, recurso_destino_id) = 1
    ),
    CONSTRAINT vinculo_sin_autorreferencia CHECK (
        recurso_destino_id IS NULL OR recurso_destino_id <> recurso_id
    )
);

CREATE INDEX vinculo_recurso_pregunta_idx ON vinculo_recurso (pregunta_id, rol);
CREATE INDEX vinculo_recurso_recurso_idx ON vinculo_recurso (recurso_id);

-- -------------------------------------------------------------------------------------
-- mision: una experiencia que usa un tramo de un caso. Varias misiones comparten caso.
-- -------------------------------------------------------------------------------------
CREATE TABLE mision (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    codigo           text NOT NULL,                   -- MIS-0001
    version          int  NOT NULL CHECK (version >= 1),
    clave_excel      text NOT NULL UNIQUE,            -- MIS-0001-v01
    estado_editorial text NOT NULL
        CHECK (estado_editorial IN ('Borrador', 'Listo para revisión', 'Observado', 'Validado', 'Retirado')),
    es_demo          boolean NOT NULL,
    creado_en        date NOT NULL DEFAULT CURRENT_DATE,
    modificado_en    date NOT NULL DEFAULT CURRENT_DATE,
    huella           text NOT NULL,

    territorio_codigo        text NOT NULL REFERENCES territorio (codigo),
    caso_id                  uuid NOT NULL REFERENCES caso (id),
    titulo_publico           text NOT NULL,           -- sin diagnóstico ni pistas
    objetivo                 text,                    -- privado: propósito educativo
    orden_inicio             int  NOT NULL,
    orden_fin                int  NOT NULL,
    nivel_progresion         int  NOT NULL CHECK (nivel_progresion >= 1),
    feedback_aprendizaje     text NOT NULL CHECK (feedback_aprendizaje IN ('Tras confirmar', 'Al finalizar')),
    tiempo_lectura_inicial_s int  NOT NULL DEFAULT 0 CHECK (tiempo_lectura_inicial_s >= 0),
    tiempo_transiciones_s    int  NOT NULL DEFAULT 0 CHECK (tiempo_transiciones_s >= 0),

    UNIQUE (codigo, version),
    CONSTRAINT mision_tramo_coherente CHECK (orden_inicio <= orden_fin)
);

CREATE INDEX mision_territorio_idx ON mision (territorio_codigo);
CREATE INDEX mision_caso_idx ON mision (caso_id);

-- posicion: un paso (puesto) de la misión. En el Excel no existe como hoja: se obtiene
-- agrupando MISION_PREGUNTAS por misión y puesto (decisión D6).
CREATE TABLE posicion (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    mision_id   uuid NOT NULL REFERENCES mision (id) ON DELETE CASCADE,
    orden       int  NOT NULL CHECK (orden >= 1),
    pregunta_id uuid NOT NULL REFERENCES pregunta (id),

    UNIQUE (mision_id, orden),
    UNIQUE (id, pregunta_id)                          -- para la clave foránea compuesta de abajo
);

-- posicion_variante: qué variantes se permiten en cada paso. El motor solo puede elegir
-- entre estas filas, nunca una variante cualquiera del banco.
CREATE TABLE posicion_variante (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel text NOT NULL UNIQUE,                 -- MIT-0001 (mision_item_id del Excel)
    posicion_id uuid NOT NULL,
    variante_id uuid NOT NULL,
    -- Copia de la pregunta. No aporta información nueva: existe para que las dos claves
    -- foráneas compuestas de abajo garanticen, sin código, que la variante autorizada en un
    -- paso es de la MISMA pregunta que ese paso (regla K13).
    pregunta_id uuid NOT NULL,
    por_defecto boolean NOT NULL,

    UNIQUE (posicion_id, variante_id),
    FOREIGN KEY (posicion_id, pregunta_id) REFERENCES posicion (id, pregunta_id) ON DELETE CASCADE,
    FOREIGN KEY (variante_id, pregunta_id) REFERENCES variante (id, pregunta_id)
);

-- K13: una sola variante por defecto en cada posición (índice único parcial).
CREATE UNIQUE INDEX posicion_variante_un_defecto_idx ON posicion_variante (posicion_id) WHERE por_defecto;
CREATE INDEX posicion_variante_variante_idx ON posicion_variante (variante_id);

-- -------------------------------------------------------------------------------------
-- validacion: el dictamen de un especialista sobre UNA revisión de un objeto.
-- -------------------------------------------------------------------------------------
CREATE TABLE validacion (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    clave_excel          text NOT NULL UNIQUE,        -- VAL-0001
    caso_id              uuid REFERENCES caso (id) ON DELETE CASCADE,
    pregunta_id          uuid REFERENCES pregunta (id) ON DELETE CASCADE,
    variante_id          uuid REFERENCES variante (id) ON DELETE CASCADE,
    mision_id            uuid REFERENCES mision (id) ON DELETE CASCADE,
    recurso_id           uuid REFERENCES recurso (id) ON DELETE CASCADE,
    revisor_id           text NOT NULL,
    especialidad_revisor text NOT NULL,
    fecha                date NOT NULL,
    decision             text NOT NULL
        CHECK (decision IN ('Aprobado', 'Requiere cambios', 'Rechazado', 'Pendiente')),
    alcance              text NOT NULL,
    observaciones        text NOT NULL,
    es_simulada          boolean NOT NULL,            -- true nunca habilita «Validado»

    CONSTRAINT validacion_un_objeto CHECK (
        num_nonnulls(caso_id, pregunta_id, variante_id, mision_id, recurso_id) = 1
    )
);
