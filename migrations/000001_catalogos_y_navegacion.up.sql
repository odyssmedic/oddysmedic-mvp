-- =====================================================================================
-- Migración 1 · Catálogos y navegación (DER v2, sección 6.1)
--
-- Tablas: catalogo, mundo, territorio.
-- Son lo primero que se carga porque casi todo lo demás apunta a ellas.
--
-- Convención de todo el esquema: nombres de tablas y columnas en español y en singular,
-- tal como aparecen en el DER v2 (docs/OddysMedic_diccionario_de_datos_y_mapeo.pdf).
-- =====================================================================================

-- catalogo: listas que edita el equipo médico (temas, etiquetas, tipos de evento, etc.).
-- Decisión D8 del PDF: una sola tabla en vez de enums de Postgres, para que un valor nuevo
-- del equipo médico no exija una migración.
CREATE TABLE catalogo (
    codigo       text PRIMARY KEY,                    -- p. ej. TEM-HIPOT, VOC-008-03
    grupo        text NOT NULL,                       -- p. ej. tema, tipo_evento, etiqueta
    etiqueta     text NOT NULL,                       -- el texto que lee una persona
    padre_codigo text REFERENCES catalogo (codigo),   -- jerarquía opcional dentro del catálogo
    definicion   text,
    activo       boolean NOT NULL DEFAULT true
);

-- Búsqueda habitual: «todas las entradas de un grupo» y «el código de esta etiqueta en este grupo».
CREATE INDEX catalogo_grupo_etiqueta_idx ON catalogo (grupo, etiqueta);

-- mundo: primer nivel de navegación del alumno (Medicina Interna, Emergencias...).
-- En el Excel es un grupo del catálogo; en la base es tabla propia (decisión D7) porque
-- tiene estado y orden, y porque la interfaz muestra mundos que aún no tienen contenido.
CREATE TABLE mundo (
    codigo text PRIMARY KEY,                          -- p. ej. MUN-MI
    nombre text NOT NULL,
    estado text NOT NULL DEFAULT 'Próximamente'
        CHECK (estado IN ('Disponible', 'Próximamente')),
    orden  int  NOT NULL DEFAULT 0
);

-- territorio: segundo nivel (Endocrinología, Cardiología...). Siempre pertenece a un mundo (K25).
CREATE TABLE territorio (
    codigo       text PRIMARY KEY,                    -- p. ej. TER-ENDO
    mundo_codigo text NOT NULL REFERENCES mundo (codigo),
    nombre       text NOT NULL,
    estado       text NOT NULL DEFAULT 'Próximamente'
        CHECK (estado IN ('Disponible', 'Próximamente')),
    icono        text,                                -- lo pone el equipo técnico, no el Excel
    orden        int  NOT NULL DEFAULT 0
);

CREATE INDEX territorio_mundo_idx ON territorio (mundo_codigo);
