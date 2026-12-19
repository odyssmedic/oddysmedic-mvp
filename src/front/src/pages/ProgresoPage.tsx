// Pantalla: «Mi progreso» («/progreso»).
//
// Responsabilidad: presentación. Todas las cifras (aciertos, niveles, errores repetidos,
// decisiones del sistema) llegan calculadas de la fuente; aquí solo se arman los gráficos.
import { useId, useState } from "react";
import { ConfidenceChart, LevelChart, StatRing, type TrailPoint } from "../components/charts";
import {
  Collapse,
  CompassRose,
  CompetencyStatus,
  DevDataToggle,
  Heartbeat,
  Portrait,
  RememberCard,
  answersLabel,
} from "../components/comunes";
import { Consulta } from "../components/EstadoDeCarga";
import { ChevronIcon, CompassIcon, CompetencyIcon, InfoIcon, TrendIcon } from "../components/icons";
import { useReinicio } from "../components/reinicio";
import { LoggedTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type {
  Competencia,
  DecisionDelSistema,
  Paciente,
  Progreso,
  SiguienteCaso,
} from "../datos/fuente";
import { useConsulta } from "../hooks/useConsulta";
import { agruparDecisiones } from "../utilidades/decisiones";
import {
  formatDuration,
  formatFechaYHora,
  formatTheta,
  nombreDePaciente,
  plural,
} from "../utilidades/formato";

/** Nivel de partida de toda competencia, antes de la primera respuesta: σ(0) = 50 %. */
const NIVEL_INICIAL = 50;
/** Decisiones del sistema y errores que se muestran antes de «Ver todas» / «Ver más». */
const DECISIONES_VISIBLES = 5;
const ERRORES_VISIBLES = 5;
const ringDelays = [0, 50, 90, 120];

type StopState = "done" | "current" | "pending";

// Coordenadas en % del bloque: la ruta y las paradas se estiran con él.
const territorySlots = [
  { x: 8, y: 60 },
  { x: 25, y: 40 },
  { x: 42, y: 60 },
  { x: 59, y: 40 },
  { x: 76, y: 60 },
  { x: 92, y: 42 },
];
const stopStateLabels: Record<StopState, string> = {
  done: "completado",
  current: "misión actual",
  pending: "pendiente",
};

/** Un paciente aún sin descubrir: la silueta de una persona con un «?». Del mismo tamaño que un retrato. */
function SiluetaPorDescubrir() {
  return (
    <span aria-hidden="true" className="silueta-paciente">
      <svg focusable="false" viewBox="0 0 60 60">
        <circle cx="30" cy="22" r="11" />
        <path d="M8 60c0-14 9-22 22-22s22 8 22 22Z" />
      </svg>
      <b>?</b>
    </span>
  );
}

function wavePath(stops: Array<{ x: number; y: number }>) {
  return stops
    .map((stop, index) => {
      if (index === 0) return `M${stop.x} ${stop.y}`;
      const previous = stops[index - 1];
      const middle = (previous.x + stop.x) / 2;
      return `C${middle} ${previous.y} ${middle} ${stop.y} ${stop.x} ${stop.y}`;
    })
    .join(" ");
}

/** El mapa del territorio: pacientes ya vistos, la siguiente misión y los pendientes. */
function TerritoryMap({
  progreso,
  siguiente,
}: {
  progreso: Progreso;
  siguiente: SiguienteCaso | null;
}) {
  // Un paciente por punto del mapa, con su perfil (sexo y edad) para dibujar su retrato.
  const vistos = new Map<string, Paciente>();
  for (const { perfil_paciente } of progreso.historial) {
    const nombre = nombreDePaciente(perfil_paciente.alias);
    if (!vistos.has(nombre)) vistos.set(nombre, perfil_paciente);
  }
  const actual = siguiente ? nombreDePaciente(siguiente.mision.paciente.alias) : null;
  const avance = progreso.avance[0];
  const pendientes = Math.max(0, (avance?.total ?? 0) - vistos.size - (actual ? 1 : 0));
  const lista: Array<{ name: string; paciente?: Paciente; state: StopState }> = [
    ...[...vistos]
      .filter(([nombre]) => nombre !== actual)
      .map(([name, paciente]) => ({ name, paciente, state: "done" as const })),
    ...(siguiente && actual
      ? [{ name: actual, paciente: siguiente.mision.paciente, state: "current" as const }]
      : []),
    ...Array.from({ length: pendientes }, (_, i) => ({
      name: `Pendiente ${i + 1}`,
      state: "pending" as const,
    })),
  ];
  const paradas = lista
    .slice(0, territorySlots.length)
    .map((stop, index) => ({ ...stop, ...territorySlots[index] }));
  const currentIndex = Math.max(
    0,
    paradas.findIndex(({ state }) => state === "current"),
  );

  return (
    <section
      className="territory"
      aria-label={`Ruta de misiones de ${avance?.territorio.nombre ?? "tu territorio"}`}
    >
      <div className="map-grid" />
      <svg
        aria-hidden="true"
        className="territory-contours"
        fill="none"
        preserveAspectRatio="none"
        viewBox="0 0 1200 360"
      >
        <path d="M-20 300C160 250 260 330 420 290S700 210 860 270 1100 300 1240 240" />
        <path d="M-20 250C150 205 270 280 430 240S690 160 850 222 1100 250 1240 190" />
        <path d="M-20 200C150 160 280 230 440 190S700 112 860 172 1110 200 1240 140" />
        <path d="M-20 150C170 110 290 180 450 140S710 66 870 122 1110 150 1240 92" />
        <path d="M-20 100C180 60 300 130 460 92S720 22 880 74 1120 100 1240 46" />
      </svg>
      <CompassRose />
      <svg
        className="territory-route"
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        fill="none"
        aria-hidden="true"
      >
        <path d={wavePath(paradas.slice(currentIndex))} className="route-pending" />
        <path d={wavePath(paradas.slice(0, currentIndex + 1))} className="route-travelled" />
      </svg>
      <ol className="territory-stops">
        {paradas.map((stop) => (
          <li
            aria-current={stop.state === "current" ? "step" : undefined}
            className={`territory-stop ${stop.state}`}
            key={stop.name}
            style={{ left: `${stop.x}%`, top: `${stop.y}%` }}
          >
            {stop.state === "current" && <Heartbeat />}
            <span className="territory-dot">
              {stop.paciente ? <Portrait paciente={stop.paciente} /> : <SiluetaPorDescubrir />}
              {stop.state === "done" && (
                <svg className="territory-check" viewBox="0 0 20 20" aria-hidden="true">
                  <path
                    d="m6 10.2 2.7 2.7L14 7.4"
                    fill="none"
                    stroke="#1A1840"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              )}
            </span>
            <span className="territory-label">
              {stop.state === "current" && <span className="territory-next">Siguiente: </span>}
              {stop.state === "pending" ? "Por descubrir" : stop.name}
              <span className="sr-only"> ({stopStateLabels[stop.state]})</span>
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** Los puntos de la evolución de una competencia, sacados del historial. */
function puntosDe(progreso: Progreso, codigo: string): TrailPoint[] {
  return progreso.historial
    .filter(
      ({ competencia_codigo, nivel_despues }) =>
        competencia_codigo === codigo && nivel_despues !== undefined,
    )
    .map((intento, index) => ({
      n: index + 1,
      level: intento.nivel_despues!,
      correct: intento.resultado === "Correcta",
      noIdea: intento.resultado === "No sé",
      caseName: nombreDePaciente(intento.perfil_paciente.alias),
      stop: intento.orden,
      at: Date.parse(intento.respondido_en),
    }));
}

function LevelEvolution({ progreso }: { progreso: Progreso }) {
  const withTrail = progreso.competencias.filter(
    ({ respuestas, codigo }) => respuestas >= 2 && puntosDe(progreso, codigo).length > 0,
  );
  const [chosen, setChosen] = useState<string | null>(null);
  // El trazo se dibuja al llegar; al explorar otras competencias aparece ya hecho.
  const [explored, setExplored] = useState(false);
  const labelId = useId();
  if (withTrail.length === 0) {
    return (
      <p className="metric-empty">Aparecerá cuando una competencia tenga al menos 2 respuestas.</p>
    );
  }
  const selected = withTrail.find(({ codigo }) => codigo === chosen) ?? withTrail[0];
  const elegir = (codigo: string) => {
    setExplored(true);
    setChosen(codigo);
  };
  return (
    <>
      <div className="level-toolbar">
        <span id={labelId}>Competencia</span>
        <div aria-labelledby={labelId} className="level-selector" role="radiogroup">
          {withTrail.map((competencia, index) => (
            <button
              aria-checked={competencia.codigo === selected.codigo}
              className={competencia.codigo === selected.codigo ? "active" : ""}
              key={competencia.codigo}
              onClick={() => elegir(competencia.codigo)}
              onKeyDown={(event) => {
                const paso =
                  event.key === "ArrowRight" || event.key === "ArrowDown"
                    ? 1
                    : event.key === "ArrowLeft" || event.key === "ArrowUp"
                      ? -1
                      : 0;
                if (!paso) return;
                event.preventDefault();
                const destino = (index + paso + withTrail.length) % withTrail.length;
                elegir(withTrail[destino].codigo);
                event.currentTarget.parentElement
                  ?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
                  [destino].focus();
              }}
              role="radio"
              tabIndex={competencia.codigo === selected.codigo ? 0 : -1}
              type="button"
            >
              <CompetencyIcon name={competencia.nombre} />
              <span>{competencia.nombre}</span>
            </button>
          ))}
        </div>
      </div>
      <div className="level-now">
        <CompetencyStatus competency={selected} />
        <span>
          Nivel actual: <strong>{selected.nivel} %</strong> · {answersLabel(selected.respuestas)}
        </span>
      </div>
      <LevelChart
        animate={!explored}
        key={selected.codigo}
        name={selected.nombre}
        points={puntosDe(progreso, selected.codigo)}
        startLevel={NIVEL_INICIAL}
      />
    </>
  );
}

/** Los 5 errores principales; el resto, tras «Ver más». */
function ListaDeErrores({ errores }: { errores: Progreso["errores"] }) {
  const [todos, setTodos] = useState(false);
  const visibles = todos ? errores : errores.slice(0, ERRORES_VISIBLES);
  return (
    <>
      <ul className="error-list">
        {visibles.map((error) => (
          <ErrorCard error={error} key={error.codigo} />
        ))}
      </ul>
      {errores.length > ERRORES_VISIBLES && (
        <button
          aria-expanded={todos}
          className="ver-mas"
          onClick={() => setTodos((v) => !v)}
          type="button"
        >
          {todos ? "Ver menos" : `Ver más (${errores.length - ERRORES_VISIBLES})`}
        </button>
      )}
    </>
  );
}

type Decision = DecisionDelSistema;

/** «Decisiones del sistema»: línea de tiempo con fecha y hora; las últimas 5 y «Ver todas». */
function DecisionesDelSistema({ decisiones }: { decisiones: Decision[] }) {
  const [todas, setTodas] = useState(false);
  const grupos = agruparDecisiones(decisiones);
  const visibles = todas ? grupos : grupos.slice(0, DECISIONES_VISIBLES);
  return (
    <section className="metric-section system-voice">
      <header>
        <CompassIcon />
        <h2>Decisiones del sistema</h2>
      </header>
      {grupos.length === 0 ? (
        <p className="metric-empty">El sistema aún no ha tomado decisiones.</p>
      ) : (
        <>
          <ol className="system-timeline">
            {visibles.map(({ decision, veces }, index) => (
              <li key={`${decision.fecha}-${decision.eleccion}-${index}`}>
                <span aria-hidden="true" className="timeline-node" />
                <div className="timeline-copy">
                  <span className="timeline-kind">
                    {decision.tipo}
                    <time dateTime={decision.fecha}>
                      {formatFechaYHora(Date.parse(decision.fecha))}
                    </time>
                  </span>
                  <p className="timeline-choice">{decision.eleccion}</p>
                  <p className="timeline-reason">Porque {decision.motivo}.</p>
                  {veces > 1 && <p className="timeline-repeat">Se repitió ×{veces}</p>}
                </div>
                {decision.probabilidad !== undefined && (
                  <span className="chance-chip">
                    <span aria-hidden="true">P {decision.probabilidad} %</span>
                    <span className="sr-only">
                      Probabilidad de acierto estimada: {decision.probabilidad} %
                    </span>
                  </span>
                )}
              </li>
            ))}
          </ol>
          {grupos.length > DECISIONES_VISIBLES && (
            <button
              aria-expanded={todas}
              className="ver-mas"
              onClick={() => setTodas((v) => !v)}
              type="button"
            >
              {todas ? "Ver menos" : `Ver todas (${grupos.length})`}
            </button>
          )}
        </>
      )}
    </section>
  );
}

function ErrorCard({ error }: { error: Progreso["errores"][number] }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <li className={`error-card ${error.veces > 1 ? "repeated" : "once"}`}>
      <div className="error-card-top">
        <h3>{error.titulo}</h3>
        <span className="error-count">
          <span aria-hidden="true">×{error.veces}</span>
          <span className="sr-only">{error.veces === 1 ? "una vez" : `${error.veces} veces`}</span>
        </span>
      </div>
      {error.veces === 1 && (
        <p className="error-note">Visto una vez. Lo confirmaremos si se repite en otra misión.</p>
      )}
      <div className="error-cases">
        <span>Apareció en</span>
        <ul>
          {error.casos.map((paciente) => (
            <li key={paciente.alias}>
              <Portrait paciente={paciente} />
              {nombreDePaciente(paciente.alias)}
            </li>
          ))}
        </ul>
      </div>
      {error.para_recordar && (
        <>
          <button
            aria-controls={`${id}-panel`}
            aria-expanded={open}
            className="review-button"
            onClick={() => setOpen((v) => !v)}
            type="button"
          >
            Repasar
            <ChevronIcon />
          </button>
          <div id={`${id}-panel`}>
            <Collapse open={open}>
              <RememberCard reminder={error.para_recordar} />
            </Collapse>
          </div>
        </>
      )}
    </li>
  );
}

function ProgressMetrics({ progreso }: { progreso: Progreso }) {
  const { resumen } = progreso;
  const total = resumen.respuestas;
  const enough = total >= 2;
  const correctRate = total ? Math.round((resumen.correctas / total) * 100) : 0;
  const share = (count: number) => (total ? count / total : 0);
  const avance = progreso.avance[0];
  const estimado = resumen.tiempo_estimado_medio_s || 1;
  const indicators = [
    {
      label: "Aciertos",
      value: `${correctRate} %`,
      segments: [{ fraction: correctRate / 100, color: "#43d6be" }],
    },
    {
      label: "Decisiones respondidas",
      value: total.toLocaleString("es"),
      segments: [
        { fraction: share(resumen.correctas), color: "#43d6be" },
        { fraction: share(resumen.incorrectas), color: "#c2392f" },
        { fraction: share(resumen.no_se), color: "#b9b6d6" },
      ],
    },
    {
      label: "Misiones completadas",
      caption: avance ? `de ${avance.total} en el territorio` : undefined,
      value: avance ? `${avance.completadas}/${avance.total}` : "0",
      segments: [
        {
          fraction: avance && avance.total ? avance.completadas / avance.total : 0,
          color: "#2e2a78",
        },
      ],
    },
    {
      label: "Tiempo medio por decisión",
      caption: `de ~${formatDuration(estimado)} estimados`,
      value: formatDuration(resumen.tiempo_medio_s),
      segments: [{ fraction: Math.min(1, resumen.tiempo_medio_s / estimado), color: "#2e2a78" }],
    },
  ];

  return (
    <div className="metrics">
      <section aria-label="Indicadores">
        <dl className="indicators">
          {indicators.map(({ label, caption, value, segments }, index) => (
            <div className="indicator" key={label}>
              <dd>
                <StatRing delay={ringDelays[index]} segments={enough ? segments : []}>
                  <strong className={enough && value.length > 5 ? "compact" : ""}>
                    {enough ? value : "—"}
                  </strong>
                </StatRing>
              </dd>
              <dt>
                {label}
                {enough && caption && <small>{caption}</small>}
                {!enough && <small>Sin evidencia suficiente</small>}
              </dt>
            </div>
          ))}
        </dl>
        {total > 0 && (
          <div className="no-idea-callout">
            <InfoIcon />
            <div>
              <strong>
                Respondiste «No sé» en {resumen.no_se} de {plural(total, "decisión", "decisiones")}.
              </strong>
              <p>
                Responder «No sé» es mejor que adivinar: nos ayuda a elegir tu siguiente misión.
              </p>
            </div>
          </div>
        )}
      </section>

      <section className="metric-section">
        <h2>Cómo evoluciona tu nivel</h2>
        <LevelEvolution progreso={progreso} />
      </section>

      <div className="metric-pair">
        <div className="metric-col">
          <section className="metric-section">
            <h2>Tu seguridad frente a tus aciertos</h2>
            {progreso.confianza.every(({ total: n }) => n === 0) ? (
              <p className="metric-empty">
                Aparecerá cuando respondas y marques cuánta seguridad tienes.
              </p>
            ) : (
              <ConfidenceChart
                average={total ? correctRate : null}
                rows={progreso.confianza.map(({ nivel, total: count, correctas }) => ({
                  level: nivel,
                  count,
                  right: correctas,
                  rate: count ? Math.round((correctas / count) * 100) : null,
                }))}
              />
            )}
            {resumen.muy_seguro_y_erro > 0 && (
              <p className="overconfidence-note">
                <strong>{plural(resumen.muy_seguro_y_erro, "vez", "veces")}</strong> estabas muy
                seguro y no era la correcta. Vale la pena revisar esas decisiones.
              </p>
            )}
          </section>
          <DecisionesDelSistema decisiones={progreso.decisiones} />
        </div>

        <section className="metric-section">
          <h2>Errores que más se repiten</h2>
          {progreso.errores.length === 0 ? (
            <p className="metric-empty">Todavía no hay respuestas incorrectas que agrupar.</p>
          ) : (
            <ListaDeErrores errores={progreso.errores} />
          )}
        </section>
      </div>
    </div>
  );
}

/** Orden de los grupos de competencias; «Adecuado» va antes de las que aún no tienen evidencia. */
const ORDEN_DE_ESTADOS = [
  "Refuerzo sugerido",
  "En progreso",
  "Adecuado",
  "Sin evidencia suficiente",
];

/**
 * Las competencias en tarjetas agrupadas por estado (primero las que necesitan refuerzo) y, dentro de
 * cada grupo, de menor a mayor nivel (las que aún no tienen nivel, por número de respuestas).
 */
function CompetenciasPorEstado({
  progreso,
  showCalculation,
}: {
  progreso: Progreso;
  showCalculation: boolean;
}) {
  const grupos = ORDEN_DE_ESTADOS.map((estado) => ({
    estado,
    competencias: progreso.competencias
      .filter((competencia) => competencia.estado === estado)
      .sort((a, b) =>
        a.tiene_evidencia && b.tiene_evidencia
          ? a.nivel - b.nivel
          : b.respuestas - a.respuestas || a.nombre.localeCompare(b.nombre, "es"),
      ),
  })).filter(({ competencias }) => competencias.length > 0);
  return (
    <div className="competency-groups">
      {grupos.map(({ estado, competencias }) => (
        <section aria-label={estado} className="competency-group" key={estado}>
          <h3>
            {estado} <span>{competencias.length}</span>
          </h3>
          <ul className="competency-cards">
            {competencias.map((competencia) => (
              <TarjetaDeCompetencia
                competency={competencia}
                key={competencia.codigo}
                previous={puntosDe(progreso, competencia.codigo).at(-2)?.level}
                showCalculation={showCalculation}
              />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function TarjetaDeCompetencia({
  competency,
  previous,
  showCalculation,
}: {
  competency: Competencia;
  previous?: number;
  showCalculation: boolean;
}) {
  const change = previous === undefined ? null : competency.nivel - previous;
  const direction = change === null ? null : change > 0 ? "up" : change < 0 ? "down" : "flat";
  const changeText =
    change === null
      ? "Aún sin comparación"
      : change === 0
        ? "Igual que la respuesta anterior"
        : `${change > 0 ? "Sube" : "Baja"} ${Math.abs(change)} ${Math.abs(change) === 1 ? "punto" : "puntos"} respecto a la respuesta anterior`;
  return (
    <li className="competency-card">
      <span className="ring-small">
        <StatRing
          segments={
            competency.tiene_evidencia
              ? [{ fraction: competency.nivel / 100, color: "#43d6be" }]
              : []
          }
        >
          <strong>{competency.tiene_evidencia ? competency.nivel : "—"}</strong>
        </StatRing>
      </span>
      <div className="competency-card-body">
        <h4>{competency.nombre}</h4>
        <p>
          {answersLabel(competency.respuestas)}
          {direction ? (
            <span className={`trend ${direction}`}>
              <TrendIcon direction={direction} />
              <span className="sr-only">{changeText}</span>
              <span aria-hidden="true">
                {change === 0 ? "Igual" : `${change! > 0 ? "+" : "−"}${Math.abs(change!)}`}
              </span>
            </span>
          ) : (
            <span className="trend none">
              <span aria-hidden="true">—</span>
              <span className="sr-only">{changeText}</span>
            </span>
          )}
        </p>
        {showCalculation && (
          <dl className="calculation-row">
            <div>
              <dt>θ</dt>
              <dd>{formatTheta(competency.theta)}</dd>
            </div>
            <div>
              <dt>n</dt>
              <dd>{competency.respuestas}</dd>
            </div>
            <div>
              <dt>σ(θ)</dt>
              <dd>{competency.nivel} %</dd>
            </div>
          </dl>
        )}
      </div>
    </li>
  );
}

function ContenidoDelProgreso({
  progreso,
  siguiente,
}: {
  progreso: Progreso;
  siguiente: SiguienteCaso | null;
}) {
  const fuente = useFuente();
  const reiniciar = useReinicio();
  const [showCalculation, setShowCalculation] = useState(false);
  const avance = progreso.avance[0];
  return (
    <>
      <h1>Tu progreso</h1>
      {avance && (
        <p className="progress-summary">
          {avance.territorio.nombre}: Misiones completadas: {avance.completadas} de {avance.total}.
        </p>
      )}
      {avance && <TerritoryMap progreso={progreso} siguiente={siguiente} />}
      <ProgressMetrics progreso={progreso} />
      <section className="progress-card" id="competency-details">
        <h2>Competencias</h2>
        {showCalculation && (
          <p className="calculation-note">
            El nivel es la probabilidad de acertar una pregunta de dificultad media (d = 0), sin
            contar el azar.{" "}
            <span>
              Nivel = 1/(1 + e<sup>−θ</sup>)
            </span>
          </p>
        )}
        <CompetenciasPorEstado progreso={progreso} showCalculation={showCalculation} />
      </section>
      <div className="progress-foot">
        <p>
          Mostramos un estado solo cuando hay al menos 2 respuestas. Así evitamos conclusiones con
          poca evidencia.
        </p>
        <div className="progress-foot-actions">
          <button
            aria-controls="competency-details"
            aria-expanded={showCalculation}
            className="calculation-toggle"
            onClick={() => setShowCalculation((v) => !v)}
            type="button"
          >
            {showCalculation ? "Ocultar el cálculo" : "Ver cómo calcula el sistema"}
          </button>
          {/* «Reiniciar demo» es solo de la demo sin backend; con backend el reinicio es el de un perfil. */}
          {fuente.demo && reiniciar && (
            <button className="demo-reset" onClick={reiniciar} type="button">
              Reiniciar demo
            </button>
          )}
        </div>
      </div>
    </>
  );
}

export function ProgressPage() {
  const fuente = useFuente();
  const progreso = useConsulta(() => fuente.progreso(), [fuente]);
  const siguiente = useConsulta(() => fuente.siguienteCaso(), [fuente]);
  return (
    <div className="student-page">
      <LoggedTopbar />
      <main className="progress-main">
        <Consulta consulta={progreso} textoCargando="Calculando tu progreso…">
          {(datos) => (
            <ContenidoDelProgreso
              progreso={datos}
              siguiente={siguiente.estado === "listo" ? siguiente.datos : null}
            />
          )}
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}
