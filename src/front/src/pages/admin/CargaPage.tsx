// Pantalla de administración: carga del banco de casos («/admin/carga»).
//
// Responsabilidad: presentación de las dos operaciones del importador del backend:
//
//   1. Validar: revisa el Excel sin tocar la base y muestra el reporte (bloqueos y avisos).
//   2. Cargar:  solo si no hay bloqueos, y tras confirmar. Muestra cuánto se creó o actualizó.
//
// Está escrita para el equipo médico: nada de «FK», «upsert» ni nombres de tablas. Las reglas
// se nombran por lo que revisan («Opciones de la pregunta»), no solo por su código (K06).
//
// No aparece en ninguna navegación: solo se entra escribiendo la ruta.
//
// TODO(auth): esta pantalla debe exigir un usuario con rol de administrador. Hoy cualquiera que
// conozca la dirección puede usarla, y el backend tampoco lo comprueba (RequireAdmin deja pasar
// todo). Aquí irá: si no hay sesión → redirigir al inicio de sesión; si no es admin → «No tienes
// permiso para esta sección».
import { useId, useMemo, useRef, useState, type ChangeEvent, type DragEvent } from "react";
import { Link } from "react-router";
import { CompassLogo } from "../../components/comunes";
import { Consulta, ErrorDeCarga, Vacio } from "../../components/EstadoDeCarga";
import { useFuente } from "../../datos/contexto";
import type { Hallazgo, Importacion } from "../../datos/fuente";
import { useAccion, useConsulta } from "../../hooks/useConsulta";

type Entorno = "demo" | "prod";

const EXTENSION = ".xlsx";
const TODAS = "";

/** Qué revisa cada regla, en palabras del equipo médico (hoja CONTROL_IMPORTACION del banco). */
const nombreDeRegla: Record<string, string> = {
  ESTRUCTURA: "Hojas y columnas del banco",
  FORMATO: "Tipo de dato de la celda",
  OBLIGATORIO: "Dato obligatorio",
  ENTORNO: "Qué entra en producción",
  K01: "Identificadores únicos",
  K02: "Referencias y listas",
  K03: "Edad del paciente",
  K04: "Valor de cada dato clínico",
  K05: "Diagnóstico principal",
  K06: "Opciones de la pregunta",
  K07: "Competencias de la pregunta",
  K08: "Destino de los vínculos",
  K09: "Datos que ve el alumno",
  K10: "Información suficiente",
  K11: "Datos del futuro",
  K12: "Misión y su caso",
  K13: "Variantes de cada puesto",
  K15: "Versiones ya usadas",
  K16: "Validación por especialistas",
  K20: "Contenido de prueba",
  K24: "Datos privados",
  K25: "Mundos y territorios",
  K27: "Rangos de referencia",
  K28: "Perlas y momento de uso",
};

/** Cómo se llama cada tabla para una persona. */
const nombreDeTabla: Record<string, string> = {
  catalogo: "Listas del catálogo",
  mundo: "Mundos",
  territorio: "Territorios",
  caso: "Casos",
  evento: "Datos clínicos (eventos)",
  nodo: "Decisiones",
  recurso: "Recursos (competencias, errores, perlas)",
  pregunta: "Preguntas",
  opcion: "Opciones",
  variante: "Variantes",
  variante_dato: "Datos visibles de cada variante",
  regla_dato: "Reglas de datos",
  vinculo_recurso: "Vínculos de recursos",
  caso_etiqueta: "Etiquetas de los casos",
  mision: "Misiones",
  posicion: "Puestos de las misiones",
  posicion_variante: "Variantes por puesto",
  validacion: "Revisiones",
  regla_adaptacion: "Reglas de adaptación",
};

const textoDeEstado: Record<Importacion["estado"], string> = {
  "Sin bloqueos": "Listo para cargar",
  "Con bloqueos": "Hay problemas que corregir",
  Cargada: "Cargado en la base",
  Fallida: "No se pudo completar",
};

const fechaYHora = new Intl.DateTimeFormat("es", { dateStyle: "medium", timeStyle: "short" });

function etiquetaDeRegla(regla: string) {
  return nombreDeRegla[regla] ? `${nombreDeRegla[regla]} (${regla})` : regla;
}

/** Zona para soltar o elegir el archivo. */
function ZonaDeArchivo({
  archivo,
  alElegir,
}: {
  archivo: File | null;
  alElegir: (archivo: File | null) => void;
}) {
  const [encima, setEncima] = useState(false);
  const [aviso, setAviso] = useState<string | null>(null);
  const entrada = useRef<HTMLInputElement>(null);
  const ayudaId = useId();

  function aceptar(elegido: File | undefined) {
    if (!elegido) return;
    if (!elegido.name.toLowerCase().endsWith(EXTENSION)) {
      setAviso("Ese archivo no es un Excel (.xlsx). Elige el archivo del banco.");
      return;
    }
    setAviso(null);
    alElegir(elegido);
  }

  function alSoltar(evento: DragEvent<HTMLDivElement>) {
    // Sin preventDefault, el navegador abriría el archivo y saldría de la página.
    evento.preventDefault();
    setEncima(false);
    aceptar(evento.dataTransfer.files[0]);
  }

  return (
    <div>
      <div
        className={`carga-zona ${encima ? "encima" : ""} ${archivo ? "con-archivo" : ""}`}
        onDragLeave={() => setEncima(false)}
        onDragOver={(evento) => {
          evento.preventDefault();
          setEncima(true);
        }}
        onDrop={alSoltar}
      >
        {archivo ? (
          <p>
            <strong>{archivo.name}</strong>
            <span>{(archivo.size / 1024 / 1024).toFixed(1)} MB</span>
          </p>
        ) : (
          <p>
            <strong>Arrastra aquí el banco de casos</strong>
            <span id={ayudaId}>
              El archivo de Excel (.xlsx) tal como lo trabaja el equipo médico.
            </span>
          </p>
        )}
        <button
          aria-describedby={archivo ? undefined : ayudaId}
          className="calculation-toggle"
          onClick={() => entrada.current?.click()}
          type="button"
        >
          {archivo ? "Elegir otro archivo" : "O elige el archivo"}
        </button>
        <input
          accept={`${EXTENSION},application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`}
          className="sr-only"
          onChange={(evento: ChangeEvent<HTMLInputElement>) => {
            aceptar(evento.target.files?.[0]);
            evento.target.value = ""; // permite volver a elegir el mismo archivo tras corregirlo
          }}
          ref={entrada}
          tabIndex={-1}
          type="file"
        />
      </div>
      {aviso && <ErrorDeCarga mensaje={aviso} />}
    </div>
  );
}

/** El reporte de la validación: una tabla filtrable por hoja y por regla. */
function Reporte({ hallazgos }: { hallazgos: Hallazgo[] }) {
  const [hoja, setHoja] = useState(TODAS);
  const [regla, setRegla] = useState(TODAS);
  const [soloBloqueos, setSoloBloqueos] = useState(false);
  const hojaId = useId();
  const reglaId = useId();

  const hojas = useMemo(() => [...new Set(hallazgos.map(({ hoja: h }) => h))], [hallazgos]);
  const reglas = useMemo(
    () => [...new Set(hallazgos.map(({ regla: r }) => r))].sort(),
    [hallazgos],
  );
  const visibles = hallazgos.filter(
    (h) =>
      (hoja === TODAS || h.hoja === hoja) &&
      (regla === TODAS || h.regla === regla) &&
      (!soloBloqueos || h.severidad === "BLOQUEA"),
  );

  if (hallazgos.length === 0)
    return <Vacio>No encontramos ningún problema ni aviso. El banco está en orden.</Vacio>;

  return (
    <section aria-labelledby="reporte-titulo" className="carga-reporte">
      <h3 id="reporte-titulo">Qué encontramos</h3>
      <div className="carga-filtros">
        <label htmlFor={hojaId}>Hoja</label>
        <select id={hojaId} onChange={(evento) => setHoja(evento.target.value)} value={hoja}>
          <option value={TODAS}>Todas las hojas</option>
          {hojas.map((h) => (
            <option key={h} value={h}>
              {h}
            </option>
          ))}
        </select>
        <label htmlFor={reglaId}>Regla</label>
        <select id={reglaId} onChange={(evento) => setRegla(evento.target.value)} value={regla}>
          <option value={TODAS}>Todas las reglas</option>
          {reglas.map((r) => (
            <option key={r} value={r}>
              {etiquetaDeRegla(r)}
            </option>
          ))}
        </select>
        <label className="carga-casilla">
          <input
            checked={soloBloqueos}
            onChange={(evento) => setSoloBloqueos(evento.target.checked)}
            type="checkbox"
          />
          Solo lo que impide cargar
        </label>
      </div>
      <p aria-live="polite" className="carga-contador">
        Mostrando {visibles.length} de {hallazgos.length}.
      </p>
      <div className="carga-tabla-envoltura">
        <table className="carga-tabla">
          <caption className="sr-only">
            Problemas y avisos del banco, por hoja, fila y columna
          </caption>
          <thead>
            <tr>
              <th scope="col">Tipo</th>
              <th scope="col">Hoja</th>
              <th scope="col">Fila</th>
              <th scope="col">Columna</th>
              <th scope="col">Identificador</th>
              <th scope="col">Qué revisa</th>
              <th scope="col">Qué pasa</th>
            </tr>
          </thead>
          <tbody>
            {visibles.map((h, indice) => (
              <tr
                className={h.severidad === "BLOQUEA" ? "bloquea" : "aviso"}
                key={`${h.hoja}-${h.fila}-${h.regla}-${indice}`}
              >
                <td>
                  <span
                    className={`carga-etiqueta ${h.severidad === "BLOQUEA" ? "bloquea" : "aviso"}`}
                  >
                    {h.severidad === "BLOQUEA" ? "Impide cargar" : "Aviso"}
                  </span>
                </td>
                <td>{h.hoja}</td>
                <td>{h.fila || "—"}</td>
                <td>{h.columna || "—"}</td>
                <td>{h.clave || "—"}</td>
                <td>{etiquetaDeRegla(h.regla)}</td>
                <td>{h.mensaje}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

/** Lo que se creó, actualizó o quedó igual en cada tabla. */
function ResumenDeCarga({ importacion }: { importacion: Importacion }) {
  const filas = importacion.tablas.filter(
    (t) => t.leidas > 0 || t.creadas + t.actualizadas + t.sin_cambios > 0,
  );
  const total = (clave: "creadas" | "actualizadas" | "sin_cambios" | "omitidas") =>
    filas.reduce((suma, t) => suma + t[clave], 0);
  return (
    <section aria-labelledby="resumen-titulo" className="carga-resumen">
      <h3 id="resumen-titulo">Qué quedó en la base</h3>
      <p>
        {total("creadas")} filas nuevas, {total("actualizadas")} actualizadas y{" "}
        {total("sin_cambios")} sin cambios.
        {total("omitidas") > 0 &&
          ` ${total("omitidas")} filas no entraron porque no están validadas para producción.`}
      </p>
      <div className="carga-tabla-envoltura">
        <table className="carga-tabla">
          <thead>
            <tr>
              <th scope="col">Contenido</th>
              <th scope="col">En el Excel</th>
              <th scope="col">Nuevas</th>
              <th scope="col">Actualizadas</th>
              <th scope="col">Sin cambios</th>
              <th scope="col">No entraron</th>
            </tr>
          </thead>
          <tbody>
            {filas.map((t) => (
              <tr key={t.tabla}>
                <th scope="row">{nombreDeTabla[t.tabla] ?? t.tabla}</th>
                <td>{t.leidas}</td>
                <td>{t.creadas}</td>
                <td>{t.actualizadas}</td>
                <td>{t.sin_cambios}</td>
                <td>{t.omitidas}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

/** El historial de cargas, de la más reciente a la más antigua. */
function Historial({ version }: { version: number }) {
  const fuente = useFuente();
  const historial = useConsulta(() => fuente.importaciones(), [fuente, version]);
  return (
    <section aria-labelledby="historial-titulo" className="card carga-historial">
      <h2 id="historial-titulo">Historial de cargas</h2>
      <Consulta consulta={historial} textoCargando="Cargando el historial…">
        {(datos) =>
          datos.importaciones.length === 0 ? (
            <Vacio>Todavía no se ha validado ni cargado ningún banco.</Vacio>
          ) : (
            <div className="carga-tabla-envoltura">
              <table className="carga-tabla">
                <thead>
                  <tr>
                    <th scope="col">Fecha</th>
                    <th scope="col">Archivo</th>
                    <th scope="col">Qué se hizo</th>
                    <th scope="col">Entorno</th>
                    <th scope="col">Resultado</th>
                    <th scope="col">Problemas</th>
                    <th scope="col">Avisos</th>
                  </tr>
                </thead>
                <tbody>
                  {datos.importaciones.map((i) => (
                    <tr key={i.id}>
                      <td>{fechaYHora.format(new Date(i.creado_en))}</td>
                      <td>{i.archivo}</td>
                      <td>{i.modo === "cargar" ? "Cargar" : "Validar"}</td>
                      <td>{i.entorno === "prod" ? "Producción" : "Demostración"}</td>
                      <td>
                        <span
                          className={`carga-estado ${i.estado === "Cargada" || i.estado === "Sin bloqueos" ? "bien" : i.estado === "Con bloqueos" ? "bloquea" : "falla"}`}
                        >
                          {textoDeEstado[i.estado]}
                        </span>
                      </td>
                      <td>{i.bloqueos}</td>
                      <td>{i.avisos}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        }
      </Consulta>
    </section>
  );
}

export function CargaPage() {
  const fuente = useFuente();
  const [archivo, setArchivo] = useState<File | null>(null);
  const [entorno, setEntorno] = useState<Entorno>("demo");
  const [validacion, setValidacion] = useState<Importacion | null>(null);
  const [carga, setCarga] = useState<Importacion | null>(null);
  const [version, setVersion] = useState(0);
  const dialogo = useRef<HTMLDialogElement>(null);
  const validar = useAccion(() => fuente.importar({ archivo: archivo!, modo: "validar", entorno }));
  const cargar = useAccion(() => fuente.importar({ archivo: archivo!, modo: "cargar", entorno }));
  const entornoId = useId();

  // Cambiar el archivo o el entorno invalida lo validado: hay que volver a validar.
  function reiniciar() {
    setValidacion(null);
    setCarga(null);
    validar.limpiarError();
    cargar.limpiarError();
  }

  async function alValidar() {
    reiniciar();
    const resultado = await validar.ejecutar();
    if (resultado) setValidacion(resultado);
    setVersion((v) => v + 1);
  }

  async function alConfirmarCarga() {
    dialogo.current?.close();
    const resultado = await cargar.ejecutar();
    if (resultado) setCarga(resultado);
    setVersion((v) => v + 1);
  }

  const puedeCargar = validacion?.estado === "Sin bloqueos" && !carga;
  const resultadoFinal = carga ?? validacion;

  return (
    <div className="student-page">
      <header className="topbar logged-topbar">
        <div className="nav-content">
          <Link aria-label="Ir al inicio" to="/inicio">
            <CompassLogo />
          </Link>
          <span className="carga-seccion">Administración</span>
        </div>
      </header>
      <main className="carga-main">
        <header className="explore-head">
          <h1>Carga del banco de casos</h1>
          <p>
            Primero revisamos el archivo sin tocar la plataforma. Si no hay problemas, puedes
            cargarlo. Cargar el mismo archivo dos veces no duplica nada.
          </p>
        </header>

        {fuente.tipo === "demo" && (
          <ErrorDeCarga mensaje="Esta versión funciona sin servidor: puedes ver la pantalla, pero para validar y cargar un banco hace falta la plataforma con su base de datos." />
        )}

        <section aria-label="Archivo y entorno" className="card carga-paso">
          <h2>1. Elige el archivo y dónde cargarlo</h2>
          <ZonaDeArchivo
            alElegir={(elegido) => {
              setArchivo(elegido);
              reiniciar();
            }}
            archivo={archivo}
          />
          <fieldset className="carga-entorno">
            <legend id={entornoId}>¿Dónde se va a usar?</legend>
            <label className={entorno === "demo" ? "active" : ""}>
              <input
                checked={entorno === "demo"}
                name="entorno"
                onChange={() => {
                  setEntorno("demo");
                  reiniciar();
                }}
                type="radio"
              />
              <span>
                <strong>Demostración</strong>
                <small>Entra todo, también lo que está en borrador. Para probar.</small>
              </span>
            </label>
            <label className={entorno === "prod" ? "active" : ""}>
              <input
                checked={entorno === "prod"}
                name="entorno"
                onChange={() => {
                  setEntorno("prod");
                  reiniciar();
                }}
                type="radio"
              />
              <span>
                <strong>Producción</strong>
                <small>Solo entra lo validado por especialistas y que no es de prueba.</small>
              </span>
            </label>
          </fieldset>
          <div className="carga-acciones">
            <button
              className="respond-button"
              disabled={!archivo || validar.enCurso || cargar.enCurso}
              onClick={alValidar}
              type="button"
            >
              {validar.enCurso ? "Revisando el archivo…" : "Validar"}
            </button>
            <button
              className="next-stop-button"
              disabled={!puedeCargar || cargar.enCurso}
              onClick={() => dialogo.current?.showModal()}
              type="button"
            >
              {cargar.enCurso ? "Cargando…" : "Cargar a la base"}
            </button>
            {!validacion && archivo && (
              <span className="carga-nota">Valida el archivo antes de cargarlo.</span>
            )}
            {validacion?.estado === "Con bloqueos" && (
              <span className="carga-nota">
                Corrige los problemas marcados en rojo y vuelve a validar.
              </span>
            )}
          </div>
          {validar.error && <ErrorDeCarga mensaje={validar.error.message} />}
          {cargar.error && <ErrorDeCarga mensaje={cargar.error.message} />}
        </section>

        {resultadoFinal && (
          <section aria-label="Resultado" className="card carga-paso" aria-live="polite">
            <h2>2. Resultado</h2>
            <p
              className={`carga-veredicto ${resultadoFinal.estado === "Con bloqueos" || resultadoFinal.estado === "Fallida" ? "mal" : "bien"}`}
            >
              <strong>{textoDeEstado[resultadoFinal.estado]}.</strong> {resultadoFinal.mensaje}
            </p>
            <ul className="carga-cifras">
              <li className="bloquea">
                <strong>{resultadoFinal.bloqueos}</strong>{" "}
                {resultadoFinal.bloqueos === 1 ? "problema impide" : "problemas impiden"} cargar
              </li>
              <li className="aviso">
                <strong>{resultadoFinal.avisos}</strong>{" "}
                {resultadoFinal.avisos === 1 ? "aviso" : "avisos"} para revisar (no impiden cargar)
              </li>
            </ul>
            {carga?.estado === "Cargada" && <ResumenDeCarga importacion={carga} />}
            <Reporte hallazgos={resultadoFinal.hallazgos} />
          </section>
        )}

        <Historial version={version} />

        <dialog aria-labelledby="confirmar-titulo" className="carga-dialogo" ref={dialogo}>
          <h2 id="confirmar-titulo">¿Cargar el banco?</h2>
          <p>
            Vas a cargar <strong>{archivo?.name}</strong> en{" "}
            <strong>{entorno === "prod" ? "producción" : "demostración"}</strong>. Lo que ya está y
            no cambió se queda igual; lo que ya usaron los alumnos no se modifica.
          </p>
          <div className="carga-acciones">
            <button className="next-stop-button" onClick={alConfirmarCarga} type="button">
              Sí, cargar
            </button>
            <button
              className="calculation-toggle"
              onClick={() => dialogo.current?.close()}
              type="button"
            >
              Cancelar
            </button>
          </div>
        </dialog>
      </main>
    </div>
  );
}
