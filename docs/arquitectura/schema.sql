--
-- PostgreSQL database dump
--

\restrict ibZaGlIZ20xpx0C5Zz31QeQpooRojIcXrvFSu6H65CDL1rumNKLcp0HUrpgkQag

-- Dumped from database version 16.16
-- Dumped by pg_dump version 16.16

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: exigir_competencia_existente(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.exigir_competencia_existente() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM recurso WHERE tipo = 'Competencia' AND codigo = NEW.competencia_codigo) THEN
        RAISE EXCEPTION 'la competencia % no existe en el banco (ningún recurso de tipo Competencia tiene ese código)',
            NEW.competencia_codigo
            USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'estado_competencia_competencia_codigo_fkey';
    END IF;
    RETURN NEW;
END
$$;


--
-- Name: proteger_competencia_con_estado(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.proteger_competencia_con_estado() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.tipo = 'Competencia'
       AND EXISTS (SELECT 1 FROM estado_competencia WHERE competencia_codigo = OLD.codigo)
       AND NOT EXISTS (SELECT 1 FROM recurso WHERE tipo = 'Competencia' AND codigo = OLD.codigo AND id <> OLD.id) THEN
        RAISE EXCEPTION 'no se puede borrar la competencia %: hay alumnos con estado guardado para ella', OLD.codigo
            USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'estado_competencia_competencia_codigo_fkey';
    END IF;
    RETURN OLD;
END
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: caso; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.caso (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    estado_editorial text NOT NULL,
    es_demo boolean NOT NULL,
    creado_en date DEFAULT CURRENT_DATE NOT NULL,
    modificado_en date DEFAULT CURRENT_DATE NOT NULL,
    huella text NOT NULL,
    titulo_interno text NOT NULL,
    alias_paciente text,
    edad numeric,
    estado_edad text NOT NULL,
    unidad_edad text,
    sexo text NOT NULL,
    motivo_consulta text NOT NULL,
    historia_actual text NOT NULL,
    antecedentes text NOT NULL,
    alergias text NOT NULL,
    contexto_asistencial text NOT NULL,
    contexto_geografico text NOT NULL,
    idioma text NOT NULL,
    tema_codigo text NOT NULL,
    origen text,
    autor text,
    notas_editoriales text,
    fuente text,
    CONSTRAINT caso_edad_coherente CHECK ((((estado_edad = 'Definido'::text) AND (edad IS NOT NULL) AND (edad >= (0)::numeric) AND (unidad_edad IS NOT NULL)) OR ((estado_edad <> 'Definido'::text) AND (edad IS NULL) AND (unidad_edad IS NULL)))),
    CONSTRAINT caso_estado_edad_check CHECK ((estado_edad = ANY (ARRAY['Definido'::text, 'No aplica'::text, 'Pendiente'::text, 'No definido'::text]))),
    CONSTRAINT caso_estado_editorial_check CHECK ((estado_editorial = ANY (ARRAY['Borrador'::text, 'Listo para revisión'::text, 'Observado'::text, 'Validado'::text, 'Retirado'::text]))),
    CONSTRAINT caso_idioma_check CHECK ((idioma = ANY (ARRAY['es'::text, 'en'::text, 'pt'::text]))),
    CONSTRAINT caso_sexo_check CHECK ((sexo = ANY (ARRAY['Femenino'::text, 'Masculino'::text, 'Intersexual'::text, 'No definido'::text, 'Pendiente'::text, 'No aplica'::text]))),
    CONSTRAINT caso_unidad_edad_check CHECK ((unidad_edad = ANY (ARRAY['Años'::text, 'Meses'::text, 'Días'::text]))),
    CONSTRAINT caso_version_check CHECK ((version >= 1))
);


--
-- Name: caso_etiqueta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.caso_etiqueta (
    caso_id uuid NOT NULL,
    etiqueta_codigo text NOT NULL
);


--
-- Name: catalogo; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.catalogo (
    codigo text NOT NULL,
    grupo text NOT NULL,
    etiqueta text NOT NULL,
    padre_codigo text,
    definicion text,
    activo boolean DEFAULT true NOT NULL
);


--
-- Name: decision_adaptativa; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.decision_adaptativa (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    estudiante_id uuid NOT NULL,
    sesion_origen_id uuid,
    regla_id uuid NOT NULL,
    mision_elegida_id uuid NOT NULL,
    sesion_destino_id uuid,
    probabilidad_estimada numeric,
    motivo text NOT NULL,
    fecha timestamp with time zone DEFAULT now() NOT NULL,
    es_demo boolean DEFAULT false NOT NULL,
    tipo text NOT NULL,
    posicion_id uuid,
    variante_elegida_id uuid,
    detalle jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT decision_adaptativa_tipo_check CHECK ((tipo = ANY (ARRAY['Misión'::text, 'Variante'::text]))),
    CONSTRAINT decision_variante_completa CHECK ((((tipo = 'Variante'::text) AND (posicion_id IS NOT NULL) AND (variante_elegida_id IS NOT NULL) AND (sesion_destino_id IS NOT NULL)) OR ((tipo = 'Misión'::text) AND (posicion_id IS NULL) AND (variante_elegida_id IS NULL))))
);


--
-- Name: estado_competencia; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.estado_competencia (
    estudiante_id uuid NOT NULL,
    competencia_codigo text NOT NULL,
    theta numeric DEFAULT 0 NOT NULL,
    n integer DEFAULT 0 NOT NULL,
    estado text DEFAULT 'Sin evidencia suficiente'::text NOT NULL,
    actualizado_en timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT estado_competencia_estado_check CHECK ((estado = ANY (ARRAY['Sin evidencia suficiente'::text, 'En progreso'::text, 'Refuerzo sugerido'::text, 'Adecuado'::text]))),
    CONSTRAINT estado_competencia_n_check CHECK ((n >= 0))
);


--
-- Name: estudiante; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.estudiante (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    universidad_codigo text,
    etapa_academica text,
    creado_en timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT estudiante_etapa_academica_check CHECK ((etapa_academica = ANY (ARRAY['1.º año'::text, '2.º año'::text, '3.º año'::text, '4.º año'::text, '5.º año'::text, '6.º año'::text, '7.º año'::text, 'Internado'::text, 'Residente'::text, 'Otro'::text])))
);


--
-- Name: evento; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.evento (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    caso_id uuid NOT NULL,
    orden_clinico integer NOT NULL,
    momento_clinico text NOT NULL,
    tipo_evento text NOT NULL,
    minuto_relativo numeric,
    dato text NOT NULL,
    estado_dato text NOT NULL,
    valor_numero numeric,
    valor_texto text,
    unidad text,
    ref_inferior numeric,
    ref_superior numeric,
    referencia_texto text,
    interpretacion_dato text,
    presencia text,
    rol_problema text,
    evento_relacionado_id uuid,
    via text,
    frecuencia text,
    duracion text,
    nota_editorial text,
    CONSTRAINT evento_estado_dato_check CHECK ((estado_dato = ANY (ARRAY['Definido'::text, 'No aplica'::text, 'Pendiente'::text, 'No definido'::text]))),
    CONSTRAINT evento_numero_con_unidad CHECK (((valor_numero IS NULL) OR (unidad IS NOT NULL))),
    CONSTRAINT evento_orden_clinico_check CHECK ((orden_clinico >= 0)),
    CONSTRAINT evento_presencia_check CHECK ((presencia = ANY (ARRAY['Presente'::text, 'Ausente'::text]))),
    CONSTRAINT evento_rol_problema_check CHECK ((rol_problema = ANY (ARRAY['Principal'::text, 'Secundario'::text, 'Diferencial'::text]))),
    CONSTRAINT evento_un_valor CHECK ((((estado_dato = 'Definido'::text) AND ((valor_numero IS NULL) <> (valor_texto IS NULL))) OR ((estado_dato <> 'Definido'::text) AND (valor_numero IS NULL) AND (valor_texto IS NULL))))
);


--
-- Name: intento; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.intento (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    sesion_id uuid NOT NULL,
    posicion_id uuid NOT NULL,
    variante_id uuid NOT NULL,
    pregunta_id uuid NOT NULL,
    opcion_id uuid,
    tipo_respuesta text DEFAULT 'Pendiente'::text NOT NULL,
    resultado text,
    mostrado_en timestamp with time zone DEFAULT now() NOT NULL,
    respondido_en timestamp with time zone,
    tiempo_inactivo_s integer,
    confianza text DEFAULT 'No recogida'::text NOT NULL,
    cambio_respuesta boolean DEFAULT false NOT NULL,
    ayuda_recibida text DEFAULT 'Ninguna'::text NOT NULL,
    n_intento integer DEFAULT 1 NOT NULL,
    probabilidad_estimada numeric,
    theta_antes numeric,
    theta_despues numeric,
    CONSTRAINT intento_ayuda_recibida_check CHECK ((ayuda_recibida = ANY (ARRAY['Ninguna'::text, 'Pista'::text, 'Guiada'::text]))),
    CONSTRAINT intento_confianza_check CHECK ((confianza = ANY (ARRAY['Poco'::text, 'Algo'::text, 'Mucho'::text, 'No recogida'::text]))),
    CONSTRAINT intento_inactivo_acotado CHECK (((tiempo_inactivo_s IS NULL) OR (respondido_en IS NULL) OR ((tiempo_inactivo_s)::numeric <= ceil(EXTRACT(epoch FROM (respondido_en - mostrado_en)))))),
    CONSTRAINT intento_n_intento_check CHECK ((n_intento >= 1)),
    CONSTRAINT intento_opcion_segun_tipo CHECK (((tipo_respuesta = 'Opción'::text) = (opcion_id IS NOT NULL))),
    CONSTRAINT intento_pendiente_sin_respuesta CHECK (((tipo_respuesta = 'Pendiente'::text) = (respondido_en IS NULL))),
    CONSTRAINT intento_respuesta_posterior CHECK (((respondido_en IS NULL) OR (respondido_en >= mostrado_en))),
    CONSTRAINT intento_resultado_check CHECK ((resultado = ANY (ARRAY['Correcta'::text, 'Incorrecta'::text, 'No sé'::text]))),
    CONSTRAINT intento_resultado_segun_tipo CHECK ((((tipo_respuesta = 'Opción'::text) AND (resultado = ANY (ARRAY['Correcta'::text, 'Incorrecta'::text]))) OR ((tipo_respuesta = 'No sé'::text) AND (resultado = 'No sé'::text)) OR ((tipo_respuesta = ANY (ARRAY['Omisión'::text, 'Pendiente'::text])) AND (resultado IS NULL)))),
    CONSTRAINT intento_tiempo_inactivo_s_check CHECK ((tiempo_inactivo_s >= 0)),
    CONSTRAINT intento_tipo_respuesta_check CHECK ((tipo_respuesta = ANY (ARRAY['Opción'::text, 'No sé'::text, 'Omisión'::text, 'Pendiente'::text])))
);


--
-- Name: mision; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mision (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    estado_editorial text NOT NULL,
    es_demo boolean NOT NULL,
    creado_en date DEFAULT CURRENT_DATE NOT NULL,
    modificado_en date DEFAULT CURRENT_DATE NOT NULL,
    huella text NOT NULL,
    territorio_codigo text NOT NULL,
    caso_id uuid NOT NULL,
    titulo_publico text NOT NULL,
    objetivo text,
    orden_inicio integer NOT NULL,
    orden_fin integer NOT NULL,
    nivel_progresion integer NOT NULL,
    feedback_aprendizaje text NOT NULL,
    tiempo_lectura_inicial_s integer DEFAULT 0 NOT NULL,
    tiempo_transiciones_s integer DEFAULT 0 NOT NULL,
    CONSTRAINT mision_estado_editorial_check CHECK ((estado_editorial = ANY (ARRAY['Borrador'::text, 'Listo para revisión'::text, 'Observado'::text, 'Validado'::text, 'Retirado'::text]))),
    CONSTRAINT mision_feedback_aprendizaje_check CHECK ((feedback_aprendizaje = ANY (ARRAY['Tras confirmar'::text, 'Al finalizar'::text]))),
    CONSTRAINT mision_nivel_progresion_check CHECK ((nivel_progresion >= 1)),
    CONSTRAINT mision_tiempo_lectura_inicial_s_check CHECK ((tiempo_lectura_inicial_s >= 0)),
    CONSTRAINT mision_tiempo_transiciones_s_check CHECK ((tiempo_transiciones_s >= 0)),
    CONSTRAINT mision_tramo_coherente CHECK ((orden_inicio <= orden_fin)),
    CONSTRAINT mision_version_check CHECK ((version >= 1))
);


--
-- Name: nodo; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.nodo (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    caso_id uuid NOT NULL,
    tipo_decision text NOT NULL,
    objetivo text NOT NULL,
    corte integer NOT NULL,
    grupo_equivalencia text,
    CONSTRAINT nodo_corte_check CHECK ((corte >= 0))
);


--
-- Name: opcion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.opcion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    pregunta_id uuid NOT NULL,
    orden integer NOT NULL,
    texto text NOT NULL,
    es_correcta boolean NOT NULL,
    explicacion text,
    error_principal_id uuid,
    error_secundario_id uuid,
    CONSTRAINT opcion_errores_distintos CHECK (((error_principal_id IS NULL) OR (error_principal_id IS DISTINCT FROM error_secundario_id))),
    CONSTRAINT opcion_errores_solo_en_distractores CHECK (((NOT es_correcta) OR ((error_principal_id IS NULL) AND (error_secundario_id IS NULL))))
);


--
-- Name: pregunta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.pregunta (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    estado_editorial text NOT NULL,
    es_demo boolean NOT NULL,
    creado_en date DEFAULT CURRENT_DATE NOT NULL,
    modificado_en date DEFAULT CURRENT_DATE NOT NULL,
    huella text NOT NULL,
    nodo_id uuid NOT NULL,
    enunciado text NOT NULL,
    formato text NOT NULL,
    explicacion text NOT NULL,
    retroalimentacion text,
    modo_datos text NOT NULL,
    responsable text,
    fuente text,
    CONSTRAINT pregunta_estado_editorial_check CHECK ((estado_editorial = ANY (ARRAY['Borrador'::text, 'Listo para revisión'::text, 'Observado'::text, 'Validado'::text, 'Retirado'::text]))),
    CONSTRAINT pregunta_formato_check CHECK ((formato = 'SBA'::text)),
    CONSTRAINT pregunta_modo_datos_check CHECK ((modo_datos = ANY (ARRAY['Manual cerrada'::text, 'Reglas avanzadas'::text]))),
    CONSTRAINT pregunta_version_check CHECK ((version >= 1))
);


--
-- Name: recurso; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.recurso (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    estado_editorial text NOT NULL,
    es_demo boolean NOT NULL,
    creado_en date DEFAULT CURRENT_DATE NOT NULL,
    modificado_en date DEFAULT CURRENT_DATE NOT NULL,
    huella text NOT NULL,
    tipo text NOT NULL,
    titulo text NOT NULL,
    contenido text NOT NULL,
    gravedad text,
    fuente text,
    CONSTRAINT recurso_estado_editorial_check CHECK ((estado_editorial = ANY (ARRAY['Borrador'::text, 'Listo para revisión'::text, 'Observado'::text, 'Validado'::text, 'Retirado'::text]))),
    CONSTRAINT recurso_gravedad_check CHECK ((gravedad = ANY (ARRAY['No aplica'::text, 'Habitual'::text, 'Crítico potencial'::text]))),
    CONSTRAINT recurso_gravedad_solo_error CHECK (((tipo = 'Error'::text) OR (gravedad IS NULL) OR (gravedad = 'No aplica'::text))),
    CONSTRAINT recurso_tipo_check CHECK ((tipo = ANY (ARRAY['Competencia'::text, 'Error'::text, 'Prerrequisito'::text, 'Perla'::text, 'FAQ'::text]))),
    CONSTRAINT recurso_version_check CHECK ((version >= 1))
);


--
-- Name: sesion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sesion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    estudiante_id uuid NOT NULL,
    mision_id uuid NOT NULL,
    inicio timestamp with time zone DEFAULT now() NOT NULL,
    fin timestamp with time zone,
    estado text DEFAULT 'En curso'::text NOT NULL,
    modo text DEFAULT 'Aprendizaje'::text NOT NULL,
    proposito_exposicion text,
    no_se_habilitado boolean DEFAULT true NOT NULL,
    es_demo boolean DEFAULT false NOT NULL,
    CONSTRAINT sesion_estado_check CHECK ((estado = ANY (ARRAY['En curso'::text, 'Finalizada'::text, 'Abandonada'::text]))),
    CONSTRAINT sesion_fin_posterior CHECK (((fin IS NULL) OR (fin >= inicio))),
    CONSTRAINT sesion_modo_check CHECK ((modo = ANY (ARRAY['Aprendizaje'::text, 'Examen'::text])))
);


--
-- Name: vinculo_recurso; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vinculo_recurso (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    recurso_id uuid NOT NULL,
    rol text NOT NULL,
    pregunta_id uuid,
    nodo_id uuid,
    caso_id uuid,
    tema_codigo text,
    recurso_destino_id uuid,
    momento_uso text,
    uso_automatico boolean DEFAULT false NOT NULL,
    CONSTRAINT vinculo_recurso_momento_uso_check CHECK ((momento_uso = ANY (ARRAY['Tras acierto'::text, 'Tras error'::text, 'Fin de misión'::text, 'Refuerzo'::text, 'Disponible para IA'::text, 'Bajo solicitud'::text]))),
    CONSTRAINT vinculo_recurso_rol_check CHECK ((rol = ANY (ARRAY['Principal'::text, 'Secundaria'::text, 'Prerrequisito'::text, 'Apoyo'::text]))),
    CONSTRAINT vinculo_sin_autorreferencia CHECK (((recurso_destino_id IS NULL) OR (recurso_destino_id <> recurso_id))),
    CONSTRAINT vinculo_un_destino CHECK ((num_nonnulls(pregunta_id, nodo_id, caso_id, tema_codigo, recurso_destino_id) = 1))
);


--
-- Name: evidencia; Type: VIEW; Schema: public; Owner: -
--

CREATE VIEW public.evidencia AS
 SELECT i.id AS intento_id,
    s.estudiante_id,
    competencia.codigo AS competencia_codigo,
    vr.rol,
    (i.resultado = 'Correcta'::text) AS correcta,
    error.codigo AS error_codigo,
    c.codigo AS caso_codigo,
    ( SELECT count(*) AS count
           FROM ((public.sesion s2
             JOIN public.mision m2 ON ((m2.id = s2.mision_id)))
             JOIN public.caso c2 ON ((c2.id = m2.caso_id)))
          WHERE ((s2.estudiante_id = s.estudiante_id) AND (c2.codigo = c.codigo) AND (s2.inicio < s.inicio))) AS previas_caso,
    ( SELECT count(*) AS count
           FROM ((public.intento i2
             JOIN public.sesion s2 ON ((s2.id = i2.sesion_id)))
             JOIN public.pregunta p2 ON ((p2.id = i2.pregunta_id)))
          WHERE ((s2.estudiante_id = s.estudiante_id) AND (p2.codigo = p.codigo) AND (i2.mostrado_en < i.mostrado_en))) AS previas_pregunta
   FROM ((((((((public.intento i
     JOIN public.sesion s ON ((s.id = i.sesion_id)))
     JOIN public.pregunta p ON ((p.id = i.pregunta_id)))
     JOIN public.nodo n ON ((n.id = p.nodo_id)))
     JOIN public.caso c ON ((c.id = n.caso_id)))
     JOIN public.vinculo_recurso vr ON (((vr.pregunta_id = p.id) AND (vr.rol = ANY (ARRAY['Principal'::text, 'Secundaria'::text])))))
     JOIN public.recurso competencia ON (((competencia.id = vr.recurso_id) AND (competencia.tipo = 'Competencia'::text))))
     LEFT JOIN public.opcion o ON ((o.id = i.opcion_id)))
     LEFT JOIN public.recurso error ON ((error.id = o.error_principal_id)))
  WHERE (i.tipo_respuesta = ANY (ARRAY['Opción'::text, 'No sé'::text]));


--
-- Name: feedback_sesion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.feedback_sesion (
    sesion_id uuid NOT NULL,
    calificacion integer NOT NULL,
    comentario text,
    creado_en timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT feedback_sesion_calificacion_check CHECK (((calificacion >= 1) AND (calificacion <= 5)))
);


--
-- Name: importacion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.importacion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    archivo text NOT NULL,
    entorno text NOT NULL,
    estado text NOT NULL,
    resumen jsonb DEFAULT '{}'::jsonb NOT NULL,
    creado_en timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT importacion_entorno_check CHECK ((entorno = ANY (ARRAY['demo'::text, 'prod'::text]))),
    CONSTRAINT importacion_estado_check CHECK ((estado = ANY (ARRAY['Sin bloqueos'::text, 'Con bloqueos'::text, 'Cargada'::text, 'Fallida'::text])))
);


--
-- Name: mundo; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mundo (
    codigo text NOT NULL,
    nombre text NOT NULL,
    estado text DEFAULT 'Próximamente'::text NOT NULL,
    orden integer DEFAULT 0 NOT NULL,
    CONSTRAINT mundo_estado_check CHECK ((estado = ANY (ARRAY['Disponible'::text, 'Próximamente'::text])))
);


--
-- Name: posicion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.posicion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    mision_id uuid NOT NULL,
    orden integer NOT NULL,
    pregunta_id uuid NOT NULL,
    CONSTRAINT posicion_orden_check CHECK ((orden >= 1))
);


--
-- Name: posicion_variante; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.posicion_variante (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    posicion_id uuid NOT NULL,
    variante_id uuid NOT NULL,
    pregunta_id uuid NOT NULL,
    por_defecto boolean NOT NULL
);


--
-- Name: regla_adaptacion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.regla_adaptacion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    prioridad integer NOT NULL,
    disparador text NOT NULL,
    condicion text NOT NULL,
    accion text NOT NULL,
    parametros jsonb DEFAULT '{}'::jsonb NOT NULL,
    habilitada boolean DEFAULT false NOT NULL,
    version_motor text NOT NULL,
    CONSTRAINT regla_adaptacion_version_check CHECK ((version >= 1))
);


--
-- Name: regla_dato; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.regla_dato (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    pregunta_id uuid NOT NULL,
    tipo_dato text NOT NULL,
    campo_caso text,
    evento_id uuid,
    permiso text NOT NULL,
    motivo text,
    CONSTRAINT regla_dato_campo_o_evento CHECK ((((tipo_dato = 'Campo caso'::text) AND (campo_caso IS NOT NULL) AND (evento_id IS NULL)) OR ((tipo_dato = 'Evento'::text) AND (evento_id IS NOT NULL) AND (campo_caso IS NULL)))),
    CONSTRAINT regla_dato_permiso_check CHECK ((permiso = ANY (ARRAY['Obligatorio'::text, 'Permitido'::text, 'Prohibido'::text]))),
    CONSTRAINT regla_dato_tipo_dato_check CHECK ((tipo_dato = ANY (ARRAY['Campo caso'::text, 'Evento'::text])))
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version bigint NOT NULL,
    dirty boolean NOT NULL
);


--
-- Name: territorio; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.territorio (
    codigo text NOT NULL,
    mundo_codigo text NOT NULL,
    nombre text NOT NULL,
    estado text DEFAULT 'Próximamente'::text NOT NULL,
    icono text,
    orden integer DEFAULT 0 NOT NULL,
    CONSTRAINT territorio_estado_check CHECK ((estado = ANY (ARRAY['Disponible'::text, 'Próximamente'::text])))
);


--
-- Name: validacion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.validacion (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    caso_id uuid,
    pregunta_id uuid,
    variante_id uuid,
    mision_id uuid,
    recurso_id uuid,
    revisor_id text NOT NULL,
    especialidad_revisor text NOT NULL,
    fecha date NOT NULL,
    decision text NOT NULL,
    alcance text NOT NULL,
    observaciones text NOT NULL,
    es_simulada boolean NOT NULL,
    CONSTRAINT validacion_decision_check CHECK ((decision = ANY (ARRAY['Aprobado'::text, 'Requiere cambios'::text, 'Rechazado'::text, 'Pendiente'::text]))),
    CONSTRAINT validacion_un_objeto CHECK ((num_nonnulls(caso_id, pregunta_id, variante_id, mision_id, recurso_id) = 1))
);


--
-- Name: variante; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.variante (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    version integer NOT NULL,
    clave_excel text NOT NULL,
    estado_editorial text NOT NULL,
    es_demo boolean NOT NULL,
    creado_en date DEFAULT CURRENT_DATE NOT NULL,
    modificado_en date DEFAULT CURRENT_DATE NOT NULL,
    huella text NOT NULL,
    pregunta_id uuid NOT NULL,
    nombre text NOT NULL,
    dificultad_editorial text NOT NULL,
    dificultad_motor numeric,
    n_respuestas integer DEFAULT 0 NOT NULL,
    tiempo_estimado_s integer,
    pide_confianza boolean NOT NULL,
    permite_no_se boolean NOT NULL,
    CONSTRAINT variante_dificultad_editorial_check CHECK ((dificultad_editorial = ANY (ARRAY['Básica'::text, 'Intermedia'::text, 'Avanzada'::text]))),
    CONSTRAINT variante_estado_editorial_check CHECK ((estado_editorial = ANY (ARRAY['Borrador'::text, 'Listo para revisión'::text, 'Observado'::text, 'Validado'::text, 'Retirado'::text]))),
    CONSTRAINT variante_n_respuestas_check CHECK ((n_respuestas >= 0)),
    CONSTRAINT variante_tiempo_estimado_s_check CHECK ((tiempo_estimado_s > 0)),
    CONSTRAINT variante_version_check CHECK ((version >= 1))
);


--
-- Name: variante_dato; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.variante_dato (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    clave_excel text NOT NULL,
    variante_id uuid NOT NULL,
    tipo_dato text NOT NULL,
    campo_caso text,
    evento_id uuid,
    funcion text NOT NULL,
    orden_visual integer NOT NULL,
    CONSTRAINT variante_dato_campo_o_evento CHECK ((((tipo_dato = 'Campo caso'::text) AND (campo_caso IS NOT NULL) AND (evento_id IS NULL)) OR ((tipo_dato = 'Evento'::text) AND (evento_id IS NOT NULL) AND (campo_caso IS NULL)))),
    CONSTRAINT variante_dato_campo_permitido CHECK (((campo_caso IS NULL) OR (campo_caso = ANY (ARRAY['alias_paciente'::text, 'edad'::text, 'sexo'::text, 'motivo_consulta'::text, 'historia_actual'::text, 'antecedentes'::text, 'alergias'::text, 'contexto_asistencial'::text, 'contexto_geografico'::text])))),
    CONSTRAINT variante_dato_funcion_check CHECK ((funcion = ANY (ARRAY['Esencial'::text, 'Complementario'::text]))),
    CONSTRAINT variante_dato_tipo_dato_check CHECK ((tipo_dato = ANY (ARRAY['Campo caso'::text, 'Evento'::text])))
);


--
-- Name: caso caso_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso
    ADD CONSTRAINT caso_clave_excel_key UNIQUE (clave_excel);


--
-- Name: caso caso_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso
    ADD CONSTRAINT caso_codigo_version_key UNIQUE (codigo, version);


--
-- Name: caso_etiqueta caso_etiqueta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso_etiqueta
    ADD CONSTRAINT caso_etiqueta_pkey PRIMARY KEY (caso_id, etiqueta_codigo);


--
-- Name: caso caso_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso
    ADD CONSTRAINT caso_pkey PRIMARY KEY (id);


--
-- Name: catalogo catalogo_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalogo
    ADD CONSTRAINT catalogo_pkey PRIMARY KEY (codigo);


--
-- Name: decision_adaptativa decision_adaptativa_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_pkey PRIMARY KEY (id);


--
-- Name: estado_competencia estado_competencia_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.estado_competencia
    ADD CONSTRAINT estado_competencia_pkey PRIMARY KEY (estudiante_id, competencia_codigo);


--
-- Name: estudiante estudiante_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.estudiante
    ADD CONSTRAINT estudiante_pkey PRIMARY KEY (id);


--
-- Name: evento evento_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_clave_excel_key UNIQUE (clave_excel);


--
-- Name: evento evento_id_caso_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_id_caso_id_key UNIQUE (id, caso_id);


--
-- Name: evento evento_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_pkey PRIMARY KEY (id);


--
-- Name: feedback_sesion feedback_sesion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feedback_sesion
    ADD CONSTRAINT feedback_sesion_pkey PRIMARY KEY (sesion_id);


--
-- Name: importacion importacion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.importacion
    ADD CONSTRAINT importacion_pkey PRIMARY KEY (id);


--
-- Name: intento intento_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_pkey PRIMARY KEY (id);


--
-- Name: intento intento_sesion_id_posicion_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_sesion_id_posicion_id_key UNIQUE (sesion_id, posicion_id);


--
-- Name: mision mision_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mision
    ADD CONSTRAINT mision_clave_excel_key UNIQUE (clave_excel);


--
-- Name: mision mision_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mision
    ADD CONSTRAINT mision_codigo_version_key UNIQUE (codigo, version);


--
-- Name: mision mision_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mision
    ADD CONSTRAINT mision_pkey PRIMARY KEY (id);


--
-- Name: mundo mundo_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mundo
    ADD CONSTRAINT mundo_pkey PRIMARY KEY (codigo);


--
-- Name: nodo nodo_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.nodo
    ADD CONSTRAINT nodo_clave_excel_key UNIQUE (clave_excel);


--
-- Name: nodo nodo_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.nodo
    ADD CONSTRAINT nodo_pkey PRIMARY KEY (id);


--
-- Name: opcion opcion_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_clave_excel_key UNIQUE (clave_excel);


--
-- Name: opcion opcion_id_pregunta_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_id_pregunta_id_key UNIQUE (id, pregunta_id);


--
-- Name: opcion opcion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_pkey PRIMARY KEY (id);


--
-- Name: opcion opcion_pregunta_id_orden_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_pregunta_id_orden_key UNIQUE (pregunta_id, orden);


--
-- Name: posicion posicion_id_pregunta_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion
    ADD CONSTRAINT posicion_id_pregunta_id_key UNIQUE (id, pregunta_id);


--
-- Name: posicion posicion_mision_id_orden_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion
    ADD CONSTRAINT posicion_mision_id_orden_key UNIQUE (mision_id, orden);


--
-- Name: posicion posicion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion
    ADD CONSTRAINT posicion_pkey PRIMARY KEY (id);


--
-- Name: posicion_variante posicion_variante_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion_variante
    ADD CONSTRAINT posicion_variante_clave_excel_key UNIQUE (clave_excel);


--
-- Name: posicion_variante posicion_variante_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion_variante
    ADD CONSTRAINT posicion_variante_pkey PRIMARY KEY (id);


--
-- Name: posicion_variante posicion_variante_posicion_id_variante_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion_variante
    ADD CONSTRAINT posicion_variante_posicion_id_variante_id_key UNIQUE (posicion_id, variante_id);


--
-- Name: pregunta pregunta_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pregunta
    ADD CONSTRAINT pregunta_clave_excel_key UNIQUE (clave_excel);


--
-- Name: pregunta pregunta_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pregunta
    ADD CONSTRAINT pregunta_codigo_version_key UNIQUE (codigo, version);


--
-- Name: pregunta pregunta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pregunta
    ADD CONSTRAINT pregunta_pkey PRIMARY KEY (id);


--
-- Name: recurso recurso_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recurso
    ADD CONSTRAINT recurso_clave_excel_key UNIQUE (clave_excel);


--
-- Name: recurso recurso_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recurso
    ADD CONSTRAINT recurso_codigo_version_key UNIQUE (codigo, version);


--
-- Name: recurso recurso_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recurso
    ADD CONSTRAINT recurso_pkey PRIMARY KEY (id);


--
-- Name: regla_adaptacion regla_adaptacion_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_adaptacion
    ADD CONSTRAINT regla_adaptacion_clave_excel_key UNIQUE (clave_excel);


--
-- Name: regla_adaptacion regla_adaptacion_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_adaptacion
    ADD CONSTRAINT regla_adaptacion_codigo_version_key UNIQUE (codigo, version);


--
-- Name: regla_adaptacion regla_adaptacion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_adaptacion
    ADD CONSTRAINT regla_adaptacion_pkey PRIMARY KEY (id);


--
-- Name: regla_dato regla_dato_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_dato
    ADD CONSTRAINT regla_dato_clave_excel_key UNIQUE (clave_excel);


--
-- Name: regla_dato regla_dato_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_dato
    ADD CONSTRAINT regla_dato_pkey PRIMARY KEY (id);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: sesion sesion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sesion
    ADD CONSTRAINT sesion_pkey PRIMARY KEY (id);


--
-- Name: territorio territorio_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.territorio
    ADD CONSTRAINT territorio_pkey PRIMARY KEY (codigo);


--
-- Name: validacion validacion_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_clave_excel_key UNIQUE (clave_excel);


--
-- Name: validacion validacion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_pkey PRIMARY KEY (id);


--
-- Name: variante variante_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante
    ADD CONSTRAINT variante_clave_excel_key UNIQUE (clave_excel);


--
-- Name: variante variante_codigo_version_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante
    ADD CONSTRAINT variante_codigo_version_key UNIQUE (codigo, version);


--
-- Name: variante_dato variante_dato_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante_dato
    ADD CONSTRAINT variante_dato_clave_excel_key UNIQUE (clave_excel);


--
-- Name: variante_dato variante_dato_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante_dato
    ADD CONSTRAINT variante_dato_pkey PRIMARY KEY (id);


--
-- Name: variante_dato variante_dato_variante_id_orden_visual_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante_dato
    ADD CONSTRAINT variante_dato_variante_id_orden_visual_key UNIQUE (variante_id, orden_visual);


--
-- Name: variante variante_id_pregunta_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante
    ADD CONSTRAINT variante_id_pregunta_id_key UNIQUE (id, pregunta_id);


--
-- Name: variante variante_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante
    ADD CONSTRAINT variante_pkey PRIMARY KEY (id);


--
-- Name: vinculo_recurso vinculo_recurso_clave_excel_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_clave_excel_key UNIQUE (clave_excel);


--
-- Name: vinculo_recurso vinculo_recurso_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_pkey PRIMARY KEY (id);


--
-- Name: catalogo_grupo_etiqueta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX catalogo_grupo_etiqueta_idx ON public.catalogo USING btree (grupo, etiqueta);


--
-- Name: decision_estudiante_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX decision_estudiante_idx ON public.decision_adaptativa USING btree (estudiante_id, fecha DESC);


--
-- Name: decision_plan_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX decision_plan_idx ON public.decision_adaptativa USING btree (sesion_destino_id, posicion_id) WHERE (tipo = 'Variante'::text);


--
-- Name: evento_caso_orden_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX evento_caso_orden_idx ON public.evento USING btree (caso_id, orden_clinico);


--
-- Name: importacion_creado_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX importacion_creado_idx ON public.importacion USING btree (creado_en DESC);


--
-- Name: intento_pregunta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX intento_pregunta_idx ON public.intento USING btree (pregunta_id);


--
-- Name: intento_variante_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX intento_variante_idx ON public.intento USING btree (variante_id);


--
-- Name: mision_caso_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX mision_caso_idx ON public.mision USING btree (caso_id);


--
-- Name: mision_territorio_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX mision_territorio_idx ON public.mision USING btree (territorio_codigo);


--
-- Name: nodo_caso_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX nodo_caso_idx ON public.nodo USING btree (caso_id);


--
-- Name: opcion_una_correcta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX opcion_una_correcta_idx ON public.opcion USING btree (pregunta_id) WHERE es_correcta;


--
-- Name: posicion_variante_un_defecto_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX posicion_variante_un_defecto_idx ON public.posicion_variante USING btree (posicion_id) WHERE por_defecto;


--
-- Name: posicion_variante_variante_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX posicion_variante_variante_idx ON public.posicion_variante USING btree (variante_id);


--
-- Name: pregunta_nodo_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX pregunta_nodo_idx ON public.pregunta USING btree (nodo_id);


--
-- Name: recurso_tipo_codigo_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX recurso_tipo_codigo_idx ON public.recurso USING btree (tipo, codigo);


--
-- Name: regla_dato_pregunta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX regla_dato_pregunta_idx ON public.regla_dato USING btree (pregunta_id);


--
-- Name: sesion_estudiante_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX sesion_estudiante_idx ON public.sesion USING btree (estudiante_id, inicio DESC);


--
-- Name: sesion_mision_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX sesion_mision_idx ON public.sesion USING btree (mision_id);


--
-- Name: territorio_mundo_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX territorio_mundo_idx ON public.territorio USING btree (mundo_codigo);


--
-- Name: variante_pregunta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX variante_pregunta_idx ON public.variante USING btree (pregunta_id);


--
-- Name: vinculo_recurso_pregunta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX vinculo_recurso_pregunta_idx ON public.vinculo_recurso USING btree (pregunta_id, rol);


--
-- Name: vinculo_recurso_recurso_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX vinculo_recurso_recurso_idx ON public.vinculo_recurso USING btree (recurso_id);


--
-- Name: estado_competencia estado_competencia_codigo_existe; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER estado_competencia_codigo_existe BEFORE INSERT OR UPDATE OF competencia_codigo ON public.estado_competencia FOR EACH ROW EXECUTE FUNCTION public.exigir_competencia_existente();


--
-- Name: recurso recurso_competencia_con_estado; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER recurso_competencia_con_estado BEFORE DELETE ON public.recurso FOR EACH ROW EXECUTE FUNCTION public.proteger_competencia_con_estado();


--
-- Name: caso_etiqueta caso_etiqueta_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso_etiqueta
    ADD CONSTRAINT caso_etiqueta_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id) ON DELETE CASCADE;


--
-- Name: caso_etiqueta caso_etiqueta_etiqueta_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso_etiqueta
    ADD CONSTRAINT caso_etiqueta_etiqueta_codigo_fkey FOREIGN KEY (etiqueta_codigo) REFERENCES public.catalogo(codigo);


--
-- Name: caso caso_tema_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.caso
    ADD CONSTRAINT caso_tema_codigo_fkey FOREIGN KEY (tema_codigo) REFERENCES public.catalogo(codigo);


--
-- Name: catalogo catalogo_padre_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalogo
    ADD CONSTRAINT catalogo_padre_codigo_fkey FOREIGN KEY (padre_codigo) REFERENCES public.catalogo(codigo);


--
-- Name: decision_adaptativa decision_adaptativa_estudiante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_estudiante_id_fkey FOREIGN KEY (estudiante_id) REFERENCES public.estudiante(id);


--
-- Name: decision_adaptativa decision_adaptativa_mision_elegida_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_mision_elegida_id_fkey FOREIGN KEY (mision_elegida_id) REFERENCES public.mision(id);


--
-- Name: decision_adaptativa decision_adaptativa_posicion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_posicion_id_fkey FOREIGN KEY (posicion_id) REFERENCES public.posicion(id);


--
-- Name: decision_adaptativa decision_adaptativa_regla_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_regla_id_fkey FOREIGN KEY (regla_id) REFERENCES public.regla_adaptacion(id);


--
-- Name: decision_adaptativa decision_adaptativa_sesion_destino_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_sesion_destino_id_fkey FOREIGN KEY (sesion_destino_id) REFERENCES public.sesion(id);


--
-- Name: decision_adaptativa decision_adaptativa_sesion_origen_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_sesion_origen_id_fkey FOREIGN KEY (sesion_origen_id) REFERENCES public.sesion(id);


--
-- Name: decision_adaptativa decision_adaptativa_variante_elegida_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.decision_adaptativa
    ADD CONSTRAINT decision_adaptativa_variante_elegida_id_fkey FOREIGN KEY (variante_elegida_id) REFERENCES public.variante(id);


--
-- Name: estado_competencia estado_competencia_estudiante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.estado_competencia
    ADD CONSTRAINT estado_competencia_estudiante_id_fkey FOREIGN KEY (estudiante_id) REFERENCES public.estudiante(id);


--
-- Name: estudiante estudiante_universidad_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.estudiante
    ADD CONSTRAINT estudiante_universidad_codigo_fkey FOREIGN KEY (universidad_codigo) REFERENCES public.catalogo(codigo);


--
-- Name: evento evento_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id) ON DELETE CASCADE;


--
-- Name: evento evento_momento_clinico_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_momento_clinico_fkey FOREIGN KEY (momento_clinico) REFERENCES public.catalogo(codigo);


--
-- Name: evento evento_relacionado_mismo_caso; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_relacionado_mismo_caso FOREIGN KEY (evento_relacionado_id, caso_id) REFERENCES public.evento(id, caso_id);


--
-- Name: evento evento_tipo_evento_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.evento
    ADD CONSTRAINT evento_tipo_evento_fkey FOREIGN KEY (tipo_evento) REFERENCES public.catalogo(codigo);


--
-- Name: feedback_sesion feedback_sesion_sesion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feedback_sesion
    ADD CONSTRAINT feedback_sesion_sesion_id_fkey FOREIGN KEY (sesion_id) REFERENCES public.sesion(id);


--
-- Name: intento intento_opcion_id_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_opcion_id_pregunta_id_fkey FOREIGN KEY (opcion_id, pregunta_id) REFERENCES public.opcion(id, pregunta_id);


--
-- Name: intento intento_posicion_id_variante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_posicion_id_variante_id_fkey FOREIGN KEY (posicion_id, variante_id) REFERENCES public.posicion_variante(posicion_id, variante_id);


--
-- Name: intento intento_sesion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_sesion_id_fkey FOREIGN KEY (sesion_id) REFERENCES public.sesion(id);


--
-- Name: intento intento_variante_id_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.intento
    ADD CONSTRAINT intento_variante_id_pregunta_id_fkey FOREIGN KEY (variante_id, pregunta_id) REFERENCES public.variante(id, pregunta_id);


--
-- Name: mision mision_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mision
    ADD CONSTRAINT mision_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id);


--
-- Name: mision mision_territorio_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mision
    ADD CONSTRAINT mision_territorio_codigo_fkey FOREIGN KEY (territorio_codigo) REFERENCES public.territorio(codigo);


--
-- Name: nodo nodo_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.nodo
    ADD CONSTRAINT nodo_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id) ON DELETE CASCADE;


--
-- Name: nodo nodo_grupo_equivalencia_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.nodo
    ADD CONSTRAINT nodo_grupo_equivalencia_fkey FOREIGN KEY (grupo_equivalencia) REFERENCES public.catalogo(codigo);


--
-- Name: nodo nodo_tipo_decision_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.nodo
    ADD CONSTRAINT nodo_tipo_decision_fkey FOREIGN KEY (tipo_decision) REFERENCES public.catalogo(codigo);


--
-- Name: opcion opcion_error_principal_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_error_principal_id_fkey FOREIGN KEY (error_principal_id) REFERENCES public.recurso(id);


--
-- Name: opcion opcion_error_secundario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_error_secundario_id_fkey FOREIGN KEY (error_secundario_id) REFERENCES public.recurso(id);


--
-- Name: opcion opcion_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.opcion
    ADD CONSTRAINT opcion_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id) ON DELETE CASCADE;


--
-- Name: posicion posicion_mision_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion
    ADD CONSTRAINT posicion_mision_id_fkey FOREIGN KEY (mision_id) REFERENCES public.mision(id) ON DELETE CASCADE;


--
-- Name: posicion posicion_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion
    ADD CONSTRAINT posicion_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id);


--
-- Name: posicion_variante posicion_variante_posicion_id_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion_variante
    ADD CONSTRAINT posicion_variante_posicion_id_pregunta_id_fkey FOREIGN KEY (posicion_id, pregunta_id) REFERENCES public.posicion(id, pregunta_id) ON DELETE CASCADE;


--
-- Name: posicion_variante posicion_variante_variante_id_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.posicion_variante
    ADD CONSTRAINT posicion_variante_variante_id_pregunta_id_fkey FOREIGN KEY (variante_id, pregunta_id) REFERENCES public.variante(id, pregunta_id);


--
-- Name: pregunta pregunta_nodo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pregunta
    ADD CONSTRAINT pregunta_nodo_id_fkey FOREIGN KEY (nodo_id) REFERENCES public.nodo(id);


--
-- Name: regla_dato regla_dato_evento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_dato
    ADD CONSTRAINT regla_dato_evento_id_fkey FOREIGN KEY (evento_id) REFERENCES public.evento(id);


--
-- Name: regla_dato regla_dato_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.regla_dato
    ADD CONSTRAINT regla_dato_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id) ON DELETE CASCADE;


--
-- Name: sesion sesion_estudiante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sesion
    ADD CONSTRAINT sesion_estudiante_id_fkey FOREIGN KEY (estudiante_id) REFERENCES public.estudiante(id);


--
-- Name: sesion sesion_mision_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sesion
    ADD CONSTRAINT sesion_mision_id_fkey FOREIGN KEY (mision_id) REFERENCES public.mision(id);


--
-- Name: sesion sesion_proposito_exposicion_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sesion
    ADD CONSTRAINT sesion_proposito_exposicion_fkey FOREIGN KEY (proposito_exposicion) REFERENCES public.catalogo(codigo);


--
-- Name: territorio territorio_mundo_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.territorio
    ADD CONSTRAINT territorio_mundo_codigo_fkey FOREIGN KEY (mundo_codigo) REFERENCES public.mundo(codigo);


--
-- Name: validacion validacion_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id) ON DELETE CASCADE;


--
-- Name: validacion validacion_mision_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_mision_id_fkey FOREIGN KEY (mision_id) REFERENCES public.mision(id) ON DELETE CASCADE;


--
-- Name: validacion validacion_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id) ON DELETE CASCADE;


--
-- Name: validacion validacion_recurso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_recurso_id_fkey FOREIGN KEY (recurso_id) REFERENCES public.recurso(id) ON DELETE CASCADE;


--
-- Name: validacion validacion_variante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.validacion
    ADD CONSTRAINT validacion_variante_id_fkey FOREIGN KEY (variante_id) REFERENCES public.variante(id) ON DELETE CASCADE;


--
-- Name: variante_dato variante_dato_evento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante_dato
    ADD CONSTRAINT variante_dato_evento_id_fkey FOREIGN KEY (evento_id) REFERENCES public.evento(id);


--
-- Name: variante_dato variante_dato_variante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante_dato
    ADD CONSTRAINT variante_dato_variante_id_fkey FOREIGN KEY (variante_id) REFERENCES public.variante(id) ON DELETE CASCADE;


--
-- Name: variante variante_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.variante
    ADD CONSTRAINT variante_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id);


--
-- Name: vinculo_recurso vinculo_recurso_caso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_caso_id_fkey FOREIGN KEY (caso_id) REFERENCES public.caso(id) ON DELETE CASCADE;


--
-- Name: vinculo_recurso vinculo_recurso_nodo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_nodo_id_fkey FOREIGN KEY (nodo_id) REFERENCES public.nodo(id) ON DELETE CASCADE;


--
-- Name: vinculo_recurso vinculo_recurso_pregunta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_pregunta_id_fkey FOREIGN KEY (pregunta_id) REFERENCES public.pregunta(id) ON DELETE CASCADE;


--
-- Name: vinculo_recurso vinculo_recurso_recurso_destino_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_recurso_destino_id_fkey FOREIGN KEY (recurso_destino_id) REFERENCES public.recurso(id);


--
-- Name: vinculo_recurso vinculo_recurso_recurso_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_recurso_id_fkey FOREIGN KEY (recurso_id) REFERENCES public.recurso(id);


--
-- Name: vinculo_recurso vinculo_recurso_tema_codigo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vinculo_recurso
    ADD CONSTRAINT vinculo_recurso_tema_codigo_fkey FOREIGN KEY (tema_codigo) REFERENCES public.catalogo(codigo);


--
-- PostgreSQL database dump complete
--

\unrestrict ibZaGlIZ20xpx0C5Zz31QeQpooRojIcXrvFSu6H65CDL1rumNKLcp0HUrpgkQag

