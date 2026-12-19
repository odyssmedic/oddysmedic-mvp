// Pantalla: resultado de una misión terminada («/sesion/:id/resultado»).
//
// Responsabilidad: presentación. Las cuentas, la corrección de cada parada y el antes → después
// de cada competencia llegan calculados de la fuente. Aquí se dibujan, se pide la siguiente misión
// y se ofrece la calificación de 1 a 5.
import { useEffect, useId, useState, type CSSProperties } from "react";
import { Link, Navigate, useParams } from "react-router";
import { CalificacionCaso } from "../components/CalificacionCaso";
import type { PerfilDeRetrato } from "../components/portraits";
import { OutcomeDonut } from "../components/charts";
import {
  CompassLogo,
  CompetencyStatus,
  Portrait,
  StopMark,
  estadoDeMarca,
} from "../components/comunes";
import { Consulta, ErrorDeCarga } from "../components/EstadoDeCarga";
import { PerlaClinica } from "../components/experiencia";
import { ArrowRightIcon, ChevronIcon, CompetencyIcon } from "../components/icons";
import { LoggedTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type { Competencia, ParadaResuelta, Resultado, SiguienteCaso } from "../datos/fuente";
import { useConsulta } from "../hooks/useConsulta";
import { formatDuration, pacienteConEdad } from "../utilidades/formato";
import { rutaDelTerritorioDe } from "./ExplorarPages";

const CLAVE_CIERRES = "oddys-cierres-vistos";

/** El sello «Misión cumplida» se anima una sola vez por sesión; al volver ya está puesto. */
function useCierreNuevo(sesionId: string) {
  const [nuevo] = useState(() => {
    try {
      return !(JSON.parse(sessionStorage.getItem(CLAVE_CIERRES) ?? "[]") as string[]).includes(
        sesionId,
      );
    } catch {
      return false;
    }
  });
  useEffect(() => {
    try {
      const vistos = JSON.parse(sessionStorage.getItem(CLAVE_CIERRES) ?? "[]") as string[];
      if (!vistos.includes(sesionId))
        sessionStorage.setItem(CLAVE_CIERRES, JSON.stringify([...vistos, sesionId]));
    } catch {
      // sin almacenamiento, el sello se anima cada vez
    }
  }, [sesionId]);
  return nuevo;
}

function CaseClosedStamp({ paciente }: { paciente: PerfilDeRetrato }) {
  return (
    <div aria-label="Misión cumplida" className="case-stamp" role="img">
      <svg aria-hidden="true" viewBox="0 0 200 200">
        <defs>
          <path d="M19 100a81 81 0 1 1 162 0a81 81 0 1 1 -162 0" id="case-stamp-circle" />
        </defs>
        <circle cx="100" cy="100" r="98" />
        <circle cx="100" cy="100" r="66" />
        <text textLength="505">
          <textPath href="#case-stamp-circle">MISIÓN CUMPLIDA · MISIÓN CUMPLIDA ·</textPath>
        </text>
      </svg>
      <Portrait paciente={paciente} />
    </div>
  );
}

/** Antes → después de una competencia. Sin 2 respuestas no hay nivel que comparar. */
function LevelChange({ before, after }: { before: Competencia; after: Competencia }) {
  const diff = after.nivel - before.nivel;
  const sign = diff > 0 ? "+" : diff < 0 ? "−" : "";
  return (
    <li className="level-change">
      <CompetencyIcon name={after.nombre} />
      <p className="level-change-name">{after.nombre}</p>
      {after.tiene_evidencia ? (
        <>
          {before.tiene_evidencia ? (
            <>
              <span className="before">
                {before.nivel} %<span className="sr-only">Antes</span>
              </span>
              <ArrowRightIcon />
            </>
          ) : (
            // Sin nivel anterior no hay «antes → después»: se dice que es el primero.
            <span className="level-first">Primer nivel</span>
          )}
          <strong className="after">
            {after.nivel} %<span className="sr-only">Después</span>
          </strong>
          {before.tiene_evidencia ? (
            <span className={`diff ${diff > 0 ? "up" : diff < 0 ? "down" : "same"}`}>
              {diff === 0
                ? "sin cambio"
                : `${sign}${Math.abs(diff)} ${Math.abs(diff) === 1 ? "punto" : "puntos"}`}
            </span>
          ) : (
            <span />
          )}
        </>
      ) : (
        <p className="level-change-pending">
          Aún sin evidencia suficiente: {after.respuestas} de 2 respuestas
        </p>
      )}
      <CompetencyStatus competency={after} />
    </li>
  );
}

/** «Tu siguiente misión»: la recomendación del motor tras este resultado. */
function NextCaseAside({ siguiente }: { siguiente: SiguienteCaso }) {
  const [showReason, setShowReason] = useState(false);
  return (
    <aside className="next-case-result">
      <div className="result-orbit result-orbit-one" />
      <div className="result-orbit result-orbit-two" />
      <Portrait paciente={siguiente.mision.paciente} />
      <span>Tu siguiente misión</span>
      <h2>{siguiente.mision.titulo_publico}</h2>
      <p className="next-case-line">{pacienteConEdad(siguiente.mision.paciente)}.</p>
      <p className="next-case-reason">Te lo sugerimos porque {siguiente.motivo}.</p>
      <button
        aria-expanded={showReason}
        className="decision-explainer"
        onClick={() => setShowReason((v) => !v)}
        type="button"
      >
        <CompassLogo />
        Cómo lo decidimos
      </button>
      {showReason && (
        <p className="decision-copy">
          {siguiente.regla === "error_repetido"
            ? "Repetiste un mismo error en dos o más respuestas: te proponemos una misión que refuerza esa competencia."
            : "Entre las misiones disponibles, elegimos la que deja tu probabilidad de acierto más cerca del 75 %."}
        </p>
      )}
      {siguiente.mision.paradas > 0 ? (
        <Link className="result-next-button" to={`/mision/${siguiente.mision.id}`}>
          Empezar siguiente misión
        </Link>
      ) : (
        <span className="next-case-soon">Disponible muy pronto</span>
      )}
      <Link className="result-home-link" to="/inicio">
        Volver al inicio
      </Link>
    </aside>
  );
}

/** Segundos → «7 min» o «45 s» para el «≈ esperado»: sin segundos sueltos cuando hay minutos. */
function aproximado(segundos: number) {
  return segundos >= 90 ? `${Math.round(segundos / 60)} min` : formatDuration(segundos);
}

/**
 * Cuánto tardó el alumno frente a lo estimado, en una frase: total, «más rápido / más lento / dentro
 * de lo esperado» (con un margen de ±20 %) y la parada en la que más se detuvo.
 */
function TiempoDeLaMision({ resultado }: { resultado: Resultado }) {
  const { tiempo_total_s: total, tiempo_estimado_s: estimado } = resultado.resumen;
  const proporcion = estimado > 0 ? total / estimado : 1;
  const veredicto =
    proporcion < 0.8
      ? "más rápido de lo esperado"
      : proporcion > 1.2
        ? "más lento de lo esperado"
        : "dentro de lo esperado";
  const masLenta = resultado.paradas.reduce<ParadaResuelta | null>(
    (mayor, parada) =>
      parada.correccion.tiempo_s > (mayor?.correccion.tiempo_s ?? 0) ? parada : mayor,
    null,
  );
  return (
    <section className="result-time card">
      <h2>Tiempo</h2>
      <p className="time-total">
        <strong>{formatDuration(total)}</strong>
        {estimado > 0 && (
          <span>
            {veredicto} (≈ {aproximado(estimado)})
          </span>
        )}
      </p>
      {masLenta && (
        <p className="time-slowest">
          Donde más te detuviste: <strong>{masLenta.titulo}</strong> (
          {formatDuration(masLenta.correccion.tiempo_s)})
        </p>
      )}
    </section>
  );
}

const claseDeMarca = (marca?: string) =>
  marca === "Correcta" ? "correct" : marca === "Incorrecta" ? "wrong" : "neutral";

/**
 * «Qué pasó en cada parada» como una línea de tiempo vertical de tarjetas. La parada de refuerzo
 * (pregunta tipo examen) lleva una tarjeta distinta, con su etiqueta y su enunciado en texto normal.
 */
function LineaDeTiempoDeParadas({ paradas }: { paradas: ParadaResuelta[] }) {
  return (
    <section className="stops-summary-card card">
      <h2>Qué pasó en cada parada</h2>
      <ol className="stops-timeline">
        {paradas.map((parada) => (
          <TarjetaDeParada key={parada.orden} parada={parada} />
        ))}
      </ol>
    </section>
  );
}

function TarjetaDeParada({ parada }: { parada: ParadaResuelta }) {
  const [abierta, setAbierta] = useState(false);
  const panel = useId();
  const marca = parada.correccion.resultado;
  const correcta = parada.correccion.opciones.find(({ es_correcta }) => es_correcta);
  const elegida = parada.correccion.opciones.find(({ elegida: e }) => e);
  const esRefuerzo = parada.tipo === "Refuerzo";
  return (
    <li className={`stop-card ${claseDeMarca(marca)}${esRefuerzo ? " exam" : ""}`}>
      <span aria-hidden="true" className="stop-card-dot" />
      <article>
        <header className="stop-card-head">
          <h3>{parada.titulo}</h3>
          {esRefuerzo && <span className="stop-card-tag">Tipo examen</span>}
          <span className="stop-card-result">
            {marca === "Correcta" ? "Acierto" : marca === "Incorrecta" ? "Error" : "No sé"}
          </span>
          <time dateTime={`PT${parada.correccion.tiempo_s}S`}>
            {formatDuration(parada.correccion.tiempo_s)}
          </time>
        </header>
        {esRefuerzo && <p className="stop-card-question">{parada.enunciado}</p>}
        <dl className="stop-card-answers">
          <div>
            <dt>Tu respuesta</dt>
            <dd>{parada.respuesta_texto}</dd>
          </div>
          {correcta && marca !== "Correcta" && (
            <div>
              <dt>Correcta</dt>
              <dd>{correcta.texto}</dd>
            </div>
          )}
          {elegida?.error_probable && (
            <div>
              <dt>Error probable</dt>
              <dd>{elegida.error_probable}</dd>
            </div>
          )}
        </dl>
        <button
          aria-controls={panel}
          aria-expanded={abierta}
          className="stop-card-toggle"
          onClick={() => setAbierta((v) => !v)}
          type="button"
        >
          Ver explicación
          <ChevronIcon />
        </button>
        {abierta && (
          <div className="stop-card-explanation" id={panel}>
            <p>{parada.correccion.explicacion}</p>
            {parada.correccion.para_recordar && (
              <p className="stop-card-remember">Para recordar: {parada.correccion.para_recordar}</p>
            )}
          </div>
        )}
      </article>
    </li>
  );
}

function ResultadoDelCaso({ resultado }: { resultado: Resultado }) {
  const fuente = useFuente();
  const closing = useCierreNuevo(resultado.sesion_id);
  const siguiente = useConsulta(() => fuente.siguienteCaso(), [fuente, resultado.sesion_id]);
  const { resumen } = resultado;
  // La sesión es real (no un caso del historial de ejemplo) si tiene preguntas que mostrar.
  const calificable = resultado.paradas.some(({ enunciado }) => enunciado);
  // El refuerzo (preguntas tipo examen) se cuenta aparte: el resumen del caso no lo incluye.
  const refuerzo = resultado.paradas.filter(({ tipo }) => tipo === "Refuerzo");
  const refuerzoAcertado = refuerzo.filter(
    ({ correccion }) => correccion.resultado === "Correcta",
  ).length;

  return (
    <>
      {/* La ruta ocupa su propia fila, centrada respecto del contenido de la página. */}
      <div className="result-route">
        <div
          className="completed-route"
          style={{ "--paradas": resultado.paradas.length } as CSSProperties}
        >
          <div className="completed-route-line" />
          {resultado.paradas.map((parada) => (
            <div className="completed-stop" key={parada.orden}>
              <span className={`completed-dot ${estadoDeMarca(parada.correccion.resultado)}`}>
                <StopMark marca={parada.correccion.resultado ?? "Omisión"} />
              </span>
              <span>{parada.titulo}</span>
            </div>
          ))}
        </div>
      </div>
      <header className={`result-head ${closing ? "is-closing" : ""}`}>
        <div className="result-head-copy">
          <h1>Terminaste la misión «{resultado.mision.titulo_publico}»</h1>
          <p className="result-summary">
            {pacienteConEdad(resultado.mision.paciente)}. Acertaste {resumen.correctas} de{" "}
            {resumen.total} decisiones.
          </p>
          {refuerzo.length > 0 && (
            <p className="result-no-idea">
              Refuerzo: acertaste {refuerzoAcertado} de {refuerzo.length}{" "}
              {refuerzo.length === 1 ? "pregunta tipo examen" : "preguntas tipo examen"}
            </p>
          )}
          {resumen.no_se > 0 && (
            <p className="result-no-idea">
              Respondiste «No sé» {resumen.no_se} {resumen.no_se === 1 ? "vez" : "veces"}
            </p>
          )}
        </div>
        <CaseClosedStamp paciente={resultado.mision.paciente} />
      </header>
      <div className="result-grid">
        <div className="result-stack">
          <div className="result-overview">
            <section className="result-outcome card">
              <h2>Cómo te fue</h2>
              <OutcomeDonut
                correct={resumen.correctas}
                noIdea={resumen.no_se + resumen.omitidas}
                wrong={resumen.incorrectas}
              />
            </section>
            <TiempoDeLaMision resultado={resultado} />
          </div>
          {resultado.competencias.length > 0 && (
            <section className="result-competencies card">
              <h2>Tus competencias</h2>
              <ul className="level-change-list">
                {resultado.competencias.map((cambio) => (
                  <LevelChange
                    after={cambio.despues}
                    before={cambio.antes}
                    key={cambio.despues.codigo}
                  />
                ))}
              </ul>
            </section>
          )}
          {resultado.perlas.length > 0 && (
            <section aria-label="Perla clínica" className="result-pearls">
              {resultado.perlas.map((perla) => (
                <PerlaClinica key={perla.codigo} perla={perla} />
              ))}
            </section>
          )}
          <LineaDeTiempoDeParadas paradas={resultado.paradas} />
          {calificable && (
            <CalificacionCaso inicial={resultado.feedback} sesionId={resultado.sesion_id} />
          )}
        </div>
        <Consulta consulta={siguiente} textoCargando="Eligiendo tu siguiente misión…">
          {(datos) => <NextCaseAside siguiente={datos} />}
        </Consulta>
      </div>
    </>
  );
}

export function ResultadoPage() {
  const fuente = useFuente();
  const { id = "" } = useParams();
  const resultado = useConsulta(() => fuente.resultado(id), [fuente, id]);
  return (
    <div className="result-page">
      <LoggedTopbar
        territorio={
          resultado.estado === "listo"
            ? {
                nombre: resultado.datos.mision.territorio.nombre,
                ruta: rutaDelTerritorioDe(resultado.datos.mision),
              }
            : undefined
        }
      />
      <main className="result-main">
        {resultado.estado === "error" && resultado.error.codigo === "conflicto" ? (
          // La sesión aún no termina: se vuelve a jugarla.
          <Navigate replace to={`/sesion/${id}`} />
        ) : resultado.estado === "error" ? (
          <ErrorDeCarga mensaje={resultado.error.message} onReintentar={resultado.recargar} />
        ) : (
          <Consulta consulta={resultado} textoCargando="Preparando tu resultado…">
            {(datos) => <ResultadoDelCaso resultado={datos} />}
          </Consulta>
        )}
      </main>
    </div>
  );
}
