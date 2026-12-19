// Pantalla: resultado de una misión terminada («/sesion/:id/resultado»).
//
// Responsabilidad: presentación. Las cuentas, la corrección de cada parada y el antes → después
// de cada competencia llegan calculados de la fuente. Aquí se dibujan, se pide la siguiente misión
// y se ofrece la calificación de 1 a 5.
import { useEffect, useState, type CSSProperties } from "react";
import { Link, Navigate, useParams } from "react-router";
import { CalificacionCaso } from "../components/CalificacionCaso";
import type { PerfilDeRetrato } from "../components/portraits";
import { OutcomeDonut, TimeBars } from "../components/charts";
import {
  CompassLogo,
  CompetencyStatus,
  Portrait,
  ResultIcon,
  StopMark,
  estadoDeMarca,
} from "../components/comunes";
import { Consulta, ErrorDeCarga } from "../components/EstadoDeCarga";
import { PerlaClinica } from "../components/experiencia";
import { ArrowRightIcon, CompetencyIcon } from "../components/icons";
import { LoggedTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type { Competencia, Resultado, SiguienteCaso } from "../datos/fuente";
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

function ResultadoDelCaso({ resultado }: { resultado: Resultado }) {
  const fuente = useFuente();
  const closing = useCierreNuevo(resultado.sesion_id);
  const siguiente = useConsulta(() => fuente.siguienteCaso(), [fuente, resultado.sesion_id]);
  const { resumen } = resultado;
  const estimadoPorParada = resumen.total
    ? Math.round(resumen.tiempo_estimado_s / resumen.total)
    : 0;
  // La sesión es real (no un caso del historial de ejemplo) si tiene preguntas que mostrar.
  const calificable = resultado.paradas.some(({ enunciado }) => enunciado);
  // El refuerzo (preguntas tipo examen) se cuenta aparte: el resumen del caso no lo incluye.
  const refuerzo = resultado.paradas.filter(({ tipo }) => tipo === "Refuerzo");
  const refuerzoAcertado = refuerzo.filter(
    ({ correccion }) => correccion.resultado === "Correcta",
  ).length;

  return (
    <>
      <header className={`result-head ${closing ? "is-closing" : ""}`}>
        <div className="result-head-copy">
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
            <span className="route-tail" />
          </div>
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
            <section className="result-time card">
              <h2>Tiempo</h2>
              <p className="time-total">
                <strong>{formatDuration(resumen.tiempo_total_s)}</strong>
                <span>frente a unos {formatDuration(resumen.tiempo_estimado_s)} estimados</span>
              </p>
              <TimeBars
                estimate={estimadoPorParada}
                estimateText={`~${formatDuration(estimadoPorParada)} estimados`}
                items={resultado.paradas.map((parada) => ({
                  label: parada.titulo,
                  variante: parada.tipo === "Refuerzo" ? ("refuerzo" as const) : undefined,
                  seconds: parada.correccion.tiempo_s,
                  text: formatDuration(parada.correccion.tiempo_s),
                }))}
              />
            </section>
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
          <section className="stops-summary-card card">
            <h2>Qué pasó en cada parada</h2>
            {resultado.paradas.map((parada) => {
              const marca = parada.correccion.resultado;
              const correcta = parada.correccion.opciones.find(({ es_correcta }) => es_correcta);
              return (
                <div className="stop-summary-row" key={parada.orden}>
                  <div>
                    <strong>
                      {parada.tipo === "Refuerzo"
                        ? `Refuerzo · ${parada.enunciado}`
                        : parada.titulo}
                    </strong>
                    <span>{parada.respuesta_texto}</span>
                    {correcta && marca !== "Correcta" && (
                      <span className="stop-summary-correct">Correcta: {correcta.texto}</span>
                    )}
                  </div>
                  <span
                    className={`summary-result ${marca === "Correcta" ? "correct" : marca === "Incorrecta" ? "wrong" : "neutral"}`}
                  >
                    {marca === "Correcta" || marca === "Incorrecta" ? (
                      <ResultIcon correct={marca === "Correcta"} />
                    ) : (
                      <StopMark marca={marca ?? "Omisión"} />
                    )}
                  </span>
                  <time dateTime={`PT${parada.correccion.tiempo_s}S`}>
                    {formatDuration(parada.correccion.tiempo_s)}
                  </time>
                </div>
              );
            })}
          </section>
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
