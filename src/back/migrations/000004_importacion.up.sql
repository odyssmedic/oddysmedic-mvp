-- =====================================================================================
-- Migración 4 · Historial de importaciones
--
-- Tabla nueva (no está en el DER v2): deja constancia de cada vez que alguien validó o
-- cargó un banco. Tiene exactamente las columnas pedidas (docs/DECISIONES.md, D-19).
-- =====================================================================================
CREATE TABLE importacion (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    archivo   text NOT NULL,                          -- nombre del .xlsx
    entorno   text NOT NULL CHECK (entorno IN ('demo', 'prod')),
    -- Sin bloqueos / Con bloqueos: resultado de «validar» (no se escribió contenido).
    -- Cargada / Fallida: resultado de «cargar».
    estado    text NOT NULL CHECK (estado IN ('Sin bloqueos', 'Con bloqueos', 'Cargada', 'Fallida')),
    -- Modo, conteos por tabla y el reporte de hallazgos completo, en JSON.
    resumen   jsonb NOT NULL DEFAULT '{}'::jsonb,
    creado_en timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX importacion_creado_idx ON importacion (creado_en DESC);
