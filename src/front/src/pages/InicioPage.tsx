// Pantalla: inicio del alumno («/inicio»).
//
// Responsabilidad: presentación. Muestra la siguiente misión que recomienda el motor, las
// competencias, el avance en el territorio y las misiones recientes. Todas las cifras llegan
// calculadas de la fuente de datos; aquí solo se agrupan para dibujarlas.
import { Link } from "react-router";
import { Isla } from "../components/MapaMundos";
import {
  Competency,
  DevDataToggle,
  MiniRoute,
  Portrait,
  RutaNiveles,
  StopMark,
  estadoDeMarca,
} from "../components/comunes";
import { Consulta, ErrorDeCarga, Vacio } from "../components/EstadoDeCarga";
import { AvisoDeContinuacion, IndicadorDeDiagnostico } from "../components/experiencia";
import { ArrowRightIcon, ClockIcon, RestartIcon } from "../components/icons";
import { useReinicio } from "../components/reinicio";
import { LoggedTopbar, useAlumno } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type { Competencia, Progreso, SiguienteCaso } from "../datos/fuente";
import { RUTA_MUNDOS } from "../datos/islas";
import { useConsulta } from "../hooks/useConsulta";
import { rutaDelTerritorioDe } from "./ExplorarPages";
import { formatDuration, formatRelativeDay, pacienteConEdad } from "../utilidades/formato";

const COMPETENCIAS_EN_INICIO = 4;
const CASOS_RECIENTES = 3;

/**
 * Ordena «Tus competencias» para el inicio: primero la del refuerzo que se recomienda (si hay), luego
 * las de menor nivel CON evidencia suficiente y, al final, las que aún no tienen evidencia (las que
 * ya tienen alguna respuesta antes que las que no tienen ninguna). Dentro de cada grupo, estable.
 */
export function ordenarCompetencias(
  competencias: Competencia[],
  codigoDelRefuerzo?: string,
): Competencia[] {
  const grupo = (competencia: Competencia) =>
    competencia.codigo === codigoDelRefuerzo ? 0 : competencia.tiene_evidencia ? 1 : 2;
  return [...competencias].sort((a, b) => {
    if (grupo(a) !== grupo(b)) return grupo(a) - grupo(b);
    if (grupo(a) === 1) return a.nivel - b.nivel;
    if (grupo(a) === 2) return Number(b.respuestas > 0) - Number(a.respuestas > 0);
    return 0;
  });
}

/** «Tu siguiente misión»: la recomendación del motor, con su porqué. */
function NextCaseCard({ siguiente }: { siguiente: SiguienteCaso }) {
  const { mision } = siguiente;
  const detalle = [
    pacienteConEdad(mision.paciente),
    mision.territorio.nombre,
    mision.paradas
      ? `${mision.paradas} paradas, unos ${formatDuration(mision.tiempo_estimado_s)}`
      : "",
  ].filter(Boolean);
  return (
    <article className="next-case-card">
      <div className="next-case-orbit orbit-one" />
      <div className="next-case-orbit orbit-two" />
      <Portrait paciente={mision.paciente} />
      <div className="next-case-main">
        <span className="next-case-label">Tu siguiente misión</span>
        <h2>{mision.titulo_publico}</h2>
        <p>{detalle.join(". ")}.</p>
        <AvisoDeContinuacion mision={mision} />
        <MiniRoute />
        {mision.paradas > 0 ? (
          <Link className="button-link next-case-button" to={`/mision/${mision.id}`}>
            Empezar misión
          </Link>
        ) : (
          <span className="next-case-soon">Disponible muy pronto</span>
        )}
      </div>
      <div className="case-rationale">
        <svg viewBox="0 0 32 32" aria-hidden="true">
          <circle cx="16" cy="16" r="13" fill="none" stroke="currentColor" strokeWidth="1.7" />
          <path d="m16 6 3.7 10-3.7 7-3.7-7L16 6Z" fill="currentColor" />
          <path d="m16 6 3.7 10-3.7-2.1V6Z" fill="#43D6BE" />
        </svg>
        <p>Lo elegimos porque {siguiente.motivo}.</p>
      </div>
    </article>
  );
}

/** «Tu recorrido»: un punto por misión del territorio, rellenos los completados. */
function TuRecorrido({ progreso }: { progreso: Progreso }) {
  const avance = progreso.avance[0];
  if (!avance) return null;
  const estado = (index: number) =>
    index < avance.completadas ? "hecha" : index === avance.completadas ? "actual" : "pendiente";
  const etiquetas = { hecha: "completada", actual: "actual", pendiente: "pendiente" };
  return (
    <section aria-labelledby="recorrido-titulo" className="recorrido card">
      <div className="recorrido-cabecera">
        <span aria-hidden="true" className="recorrido-isla">
          <Isla
            estado="disponible"
            icono={avance.territorio.codigo === "TER-ENDO" ? "tiroides" : "estetoscopio"}
          />
        </span>
        <div>
          <h2 id="recorrido-titulo">Tu recorrido</h2>
          <RutaNiveles niveles={[avance.mundo, avance.territorio.nombre]} />
        </div>
      </div>
      <ol aria-label="Misiones del territorio" className="recorrido-puntos">
        {Array.from({ length: Math.min(avance.total, 12) }, (_, index) => (
          <li className={`recorrido-punto ${estado(index)}`} key={index}>
            <span className="sr-only">{`Misión ${index + 1} de ${avance.total}: ${etiquetas[estado(index)]}`}</span>
          </li>
        ))}
      </ol>
      <p className="recorrido-avance">
        Misiones completadas: {avance.completadas} de {avance.total}
      </p>
      <div className="progress-link-wrap">
        <Link className="progress-link" to={RUTA_MUNDOS}>
          Ver mapa
          <ArrowRightIcon />
        </Link>
      </div>
    </section>
  );
}

/**
 * Las misiones TERMINADAS, de la más reciente a la más antigua, agrupando las respuestas por
 * sesión. Una sesión a medias no aparece: no tiene resultado que ver («Ver resultado») y la
 * tarjeta diría «1/1 aciertos» de una misión de varias paradas.
 */
function casosRecientes(progreso: Progreso) {
  const porSesion = new Map<string, Progreso["historial"]>();
  for (const intento of progreso.historial.filter(({ sesion_finalizada }) => sesion_finalizada)) {
    porSesion.set(intento.sesion_id, [...(porSesion.get(intento.sesion_id) ?? []), intento]);
  }
  return [...porSesion.entries()]
    .map(([sesionId, intentos]) => ({
      sesionId,
      intentos,
      at: Math.max(...intentos.map(({ respondido_en }) => Date.parse(respondido_en))),
    }))
    .sort((a, b) => b.at - a.at)
    .slice(0, CASOS_RECIENTES);
}

function RecentCase({
  sesionId,
  intentos,
  at,
  competencias,
}: ReturnType<typeof casosRecientes>[number] & { competencias: Progreso["competencias"] }) {
  const primero = intentos[0];
  const aciertos = intentos.filter(({ resultado }) => resultado === "Correcta").length;
  const segundos = intentos.reduce((suma, { tiempo_s }) => suma + tiempo_s, 0);
  const nombres = [
    ...new Set(
      intentos.map(
        ({ competencia_codigo }) =>
          competencias.find(({ codigo }) => codigo === competencia_codigo)?.nombre,
      ),
    ),
  ].filter((nombre): nombre is string => Boolean(nombre));
  return (
    <article className="recent-case">
      <Portrait paciente={primero.perfil_paciente} />
      <div className="recent-body">
        <h3>{primero.mision_titulo}</h3>
        <p className="recent-meta">
          {pacienteConEdad(primero.perfil_paciente)} ·{" "}
          <time dateTime={new Date(at).toISOString()}>{formatRelativeDay(at)}</time>
        </p>
        <ul aria-label="Competencias trabajadas" className="recent-chips">
          {nombres.map((nombre) => (
            <li key={nombre} title={nombre}>
              {nombre}
            </li>
          ))}
        </ul>
      </div>
      <div className="recent-result">
        <div
          className="recent-score"
          role="img"
          aria-label={`${aciertos} de ${intentos.length} aciertos`}
        >
          <strong aria-hidden="true">
            {aciertos}
            <span>/{intentos.length}</span>
          </strong>
          <small aria-hidden="true">aciertos</small>
        </div>
        <div className="recent-route" aria-hidden="true">
          {intentos.map((intento, index) => (
            <span className={`recent-mark ${estadoDeMarca(intento.resultado)}`} key={index}>
              <StopMark marca={intento.resultado} />
            </span>
          ))}
        </div>
        <span className="recent-time">
          <ClockIcon />
          {formatDuration(segundos)}
        </span>
        <Link className="recent-link" to={`/sesion/${sesionId}/resultado`}>
          Ver resultado
          <ArrowRightIcon />
        </Link>
      </div>
    </article>
  );
}

export function StudentHome() {
  const fuente = useFuente();
  const alumno = useAlumno();
  const reiniciar = useReinicio();
  const puedeReiniciar = Boolean(fuente.entrada?.actual()?.reiniciable);
  const siguiente = useConsulta(() => fuente.siguienteCaso(), [fuente]);
  const progreso = useConsulta(() => fuente.progreso(), [fuente]);

  return (
    <div className="student-page">
      <LoggedTopbar
        territorio={
          siguiente.estado === "listo"
            ? {
                nombre: siguiente.datos.mision.territorio.nombre,
                ruta: rutaDelTerritorioDe(siguiente.datos.mision),
              }
            : undefined
        }
      />
      <main className="student-main">
        <div className="home-greeting">
          <div className="home-greeting-texto">
            <h1>{fuente.demo || fuente.entrada ? `Hola, ${alumno.nombre}` : "Hola"}</h1>
            <p>
              {puedeReiniciar
                ? "Perfil vacío: tus respuestas arrancan el motor desde cero."
                : "Sigue donde lo dejaste."}
            </p>
          </div>
          {/* A la derecha del saludo, no debajo: el indicador y el reinicio no restan altura al inicio. */}
          <div className="home-greeting-acciones">
            {siguiente.estado === "listo" && siguiente.datos.diagnostico && (
              <IndicadorDeDiagnostico etapa={siguiente.datos.diagnostico} />
            )}
            {/* Solo el perfil vacío de la demo: borra SU progreso y vuelve a empezar. */}
            {puedeReiniciar && reiniciar && (
              <button className="reiniciar-perfil" onClick={reiniciar} type="button">
                <RestartIcon />
                Reiniciar este perfil
              </button>
            )}
          </div>
        </div>
        {siguiente.estado === "error" && siguiente.error.estado === 404 ? (
          <Vacio>
            Todavía no hay misiones disponibles. Cuando se cargue el banco de casos te sugeriremos
            una.
          </Vacio>
        ) : (
          <Consulta consulta={siguiente} textoCargando="Buscando tu siguiente misión…">
            {(datos) => <NextCaseCard siguiente={datos} />}
          </Consulta>
        )}
        <div className="student-side">
          <Consulta consulta={progreso}>
            {(datos) => {
              // El refuerzo recomendado primero (si el motor propone uno); luego, por nivel.
              const refuerzo =
                siguiente.estado === "listo" && siguiente.datos.regla === "error_repetido"
                  ? siguiente.datos.competencia
                  : undefined;
              const destacadas = ordenarCompetencias(datos.competencias, refuerzo).slice(
                0,
                COMPETENCIAS_EN_INICIO,
              );
              return (
                <>
                  <aside className="competencies-card card">
                    <h2>Tus competencias</h2>
                    {destacadas.length === 0 ? (
                      <Vacio>Aparecerán cuando respondas tu primera misión.</Vacio>
                    ) : (
                      destacadas.map((competencia) => (
                        <Competency competency={competencia} key={competencia.codigo} />
                      ))
                    )}
                    <div className="progress-link-wrap">
                      <Link className="progress-link" to="/progreso">
                        Ver todo mi progreso
                        <ArrowRightIcon />
                      </Link>
                    </div>
                  </aside>
                  <TuRecorrido progreso={datos} />
                </>
              );
            }}
          </Consulta>
        </div>
        <section className="recent-cases card">
          <h2>Misiones recientes</h2>
          {progreso.estado === "listo" ? (
            casosRecientes(progreso.datos).length === 0 ? (
              <Vacio>Aquí verás las misiones que vayas terminando.</Vacio>
            ) : (
              <div className="recent-case-list">
                {casosRecientes(progreso.datos).map((caso) => (
                  <RecentCase
                    competencias={progreso.datos.competencias}
                    key={caso.sesionId}
                    {...caso}
                  />
                ))}
              </div>
            )
          ) : progreso.estado === "error" ? (
            <ErrorDeCarga mensaje={progreso.error.message} onReintentar={progreso.recargar} />
          ) : null}
        </section>
        <DevDataToggle />
      </main>
    </div>
  );
}
