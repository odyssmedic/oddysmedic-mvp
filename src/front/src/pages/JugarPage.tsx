// Pantalla: jugar una misión, parada por parada («/sesion/:id»).
//
// Responsabilidad: presentación e interacción. El navegador NO decide nada de la misión: no sabe
// cuál es la opción correcta ni qué variante toca. Pide cada parada a la fuente, envía la
// respuesta y muestra la corrección que la fuente devuelve. La corrección llega con CADA
// respuesta, en todas las misiones: acierto, explicación de la opción elegida y de la correcta,
// explicación de la pregunta, «Para recordar» y error probable.
//
// Como el plan y el avance viven en el servidor, recargar la página retoma la misión en la
// parada en la que iba (antes volvía a la parada 1).
import {
  Fragment,
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { Link, Navigate, useParams } from "react-router";
import {
  CompassLogo,
  DevDataToggle,
  Heartbeat,
  Portrait,
  RememberCard,
  ResultIcon,
  StopMark,
} from "../components/comunes";
import { Consulta, ErrorDeCarga } from "../components/EstadoDeCarga";
import { ModalDeRefuerzo, PerlaClinica, TutorialDeMision } from "../components/experiencia";
import { ArrowRightIcon, ClockIcon, EyeIcon } from "../components/icons";
import { FocusTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type {
  Correccion,
  Dato,
  Intento,
  Paciente,
  Parada,
  ParadaDeRuta,
  Sesion,
} from "../datos/fuente";
import { useAccion, useConsulta } from "../hooks/useConsulta";
import { formatDuration, nombreDePaciente } from "../utilidades/formato";

const NO_SE = "No sé";
const niveles = ["Poco", "Algo", "Mucho"] as const;
const cascadeDelays = [0, 50, 90, 120];
const timerHiddenKey = "oddys-timer-hidden";
const ordenDeGrupos = ["Historia", "Exploración", "Laboratorio", "Estudios"];
const GRUPO_EVOLUCION = "Evolución";

function clock(seconds: number) {
  const total = Math.max(0, Math.round(seconds));
  return `${String(Math.floor(total / 60)).padStart(2, "0")}:${String(total % 60).padStart(2, "0")}`;
}

/** Tiempo transcurrido de la misión, nunca una cuenta atrás. Se puede ocultar. */
function PlayTimer({
  desde,
  estimado,
  running,
}: {
  desde: number;
  estimado: number;
  running: boolean;
}) {
  const [elapsed, setElapsed] = useState(0);
  const [hidden, setHidden] = useState(() => {
    try {
      return sessionStorage.getItem(timerHiddenKey) === "1";
    } catch {
      return false;
    }
  });

  useEffect(() => {
    const tick = () => setElapsed(Math.floor((Date.now() - desde) / 1000));
    tick();
    if (!running) return;
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [running, desde]);

  function toggle() {
    setHidden((current) => {
      try {
        sessionStorage.setItem(timerHiddenKey, current ? "0" : "1");
      } catch {
        // sin almacenamiento la preferencia vale solo para esta pantalla
      }
      return !current;
    });
  }

  return (
    <div className="play-timer">
      {!hidden && (
        <span
          aria-label={`Llevas ${formatDuration(elapsed)} de unos ${formatDuration(estimado)}`}
          aria-live="off"
          role="timer"
        >
          <ClockIcon />
          <b>{clock(elapsed)}</b>
          <small>de ~{formatDuration(estimado)}</small>
        </span>
      )}
      <button
        aria-label={hidden ? "Mostrar el tiempo" : "Ocultar el tiempo"}
        aria-pressed={hidden}
        onClick={toggle}
        title={hidden ? "Mostrar el tiempo" : "Ocultar el tiempo"}
        type="button"
      >
        <EyeIcon hidden={hidden} />
      </button>
    </div>
  );
}

type Avance = Record<number, string | undefined>;

/** La ruta de paradas con su marca. Sin corrección todavía, la parada respondida queda sin marca. */
function PlayRoute({
  ruta,
  actual,
  avance,
}: {
  ruta: ParadaDeRuta[];
  actual: number;
  avance: Avance;
}) {
  const total = ruta.length;
  // Las paradas de refuerzo (preguntas tipo examen) siguen a las del caso y se cuentan aparte.
  const deCaso = ruta.filter((parada) => parada.tipo === "Caso").length;
  const esRefuerzo = ruta.find((parada) => parada.orden === actual)?.tipo === "Refuerzo";
  return (
    <div className="play-route">
      <div className="play-track">
        <div className="play-lead">
          {actual === 1 ? <Heartbeat key={actual} /> : <span className="play-lead-line" />}
        </div>
        {ruta.map((parada, index) => {
          const respondida = parada.orden in avance;
          const marca = avance[parada.orden];
          return (
            <Fragment key={parada.orden}>
              <div className={`play-stop ${parada.orden === actual ? "is-current" : ""}`}>
                <span
                  className={`play-dot ${parada.orden === actual && !respondida ? "current" : ""} ${marca ? (marca === "Correcta" ? "done" : marca === "Incorrecta" ? "error" : "neutral") : ""}`}
                >
                  {marca && <StopMark marca={marca} />}
                </span>
                <span className="play-stop-label">{parada.titulo}</span>
              </div>
              {index < total - 1 && (
                <div className={`play-segment ${respondida ? "drawn" : ""}`}>
                  <span />
                </div>
              )}
              {parada.orden + 1 === actual && <Heartbeat key={actual} />}
            </Fragment>
          );
        })}
      </div>
      <div className="play-meta">
        <strong className="stop-count">
          {esRefuerzo
            ? `Refuerzo ${actual - deCaso} de ${total - deCaso}`
            : `Parada ${actual} de ${deCaso}`}
        </strong>
      </div>
    </div>
  );
}

function KnowledgeRow({
  label,
  value,
  learned = false,
}: {
  label: string;
  value: string;
  learned?: boolean;
}) {
  return (
    <div
      className={`knowledge-row ${learned ? "learned-row" : ""} ${value.length > 30 ? "stacked" : ""}`}
    >
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

/** Laboratorio: solo el dato crudo y su referencia. Decir si está alto o bajo es trabajo del alumno. */
function LabRow({ dato }: { dato: Dato }) {
  return (
    <div className="lab-row">
      <span className="lab-name">{dato.etiqueta}</span>
      <strong className="lab-value">{dato.valor}</strong>
      {dato.referencia && <span className="lab-reference">Referencia: {dato.referencia}</span>}
    </div>
  );
}

/**
 * «Lo que sabes del paciente»: los datos autorizados para esta parada, agrupados en pestañas.
 * Lo que ya pasó en la historia (diagnóstico, tratamiento, evolución) aparece en todas.
 */
function KnowledgePanel({ parada, paciente }: { parada: Parada; paciente: Paciente }) {
  const grupos = ordenDeGrupos.filter((grupo) => parada.datos.some((dato) => dato.grupo === grupo));
  const evolucion = parada.datos.filter((dato) => dato.grupo === GRUPO_EVOLUCION);
  const [tab, setTab] = useState(grupos[0] ?? GRUPO_EVOLUCION);
  const [labSeen, setLabSeen] = useState(false);
  const tabsRef = useRef<HTMLDivElement>(null);
  const activeIndex = grupos.indexOf(tab);

  function selectTab(name: string) {
    setTab(name);
    if (name === "Laboratorio") setLabSeen(true);
  }

  function moveWithKeyboard(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const targets: Record<string, number> = {
      ArrowRight: (index + 1) % grupos.length,
      ArrowLeft: (index - 1 + grupos.length) % grupos.length,
      Home: 0,
      End: grupos.length - 1,
    };
    const target = targets[event.key];
    if (target === undefined) return;
    event.preventDefault();
    selectTab(grupos[target]);
    event.currentTarget.parentElement
      ?.querySelectorAll<HTMLButtonElement>('[role="tab"]')
      [target].focus();
  }

  return (
    <aside className="knowledge-panel card">
      <div className="knowledge-head">
        {/* El retrato sale de la ficha de la misión: siempre trae sexo y edad. La parada solo trae
            lo que su variante autoriza. */}
        <Portrait paciente={paciente} />
        <h2>Lo que sabes de {nombreDePaciente(parada.paciente.alias)}</h2>
      </div>
      {grupos.length > 0 && (
        <div
          aria-label="Información del paciente"
          className="knowledge-tabs"
          ref={tabsRef}
          role="tablist"
        >
          {grupos.map((name, index) => (
            <button
              aria-controls={tab === name ? "knowledge-tabpanel" : undefined}
              aria-selected={tab === name}
              className={tab === name ? "active" : ""}
              id={`knowledge-tab-${index}`}
              key={name}
              onClick={() => selectTab(name)}
              onKeyDown={(event) => moveWithKeyboard(event, index)}
              role="tab"
              tabIndex={tab === name ? 0 : -1}
              type="button"
            >
              {name}
              {name === "Laboratorio" && !labSeen && (
                <>
                  <span aria-hidden="true" className="lab-dot" />
                  <span className="sr-only">, con resultados nuevos</span>
                </>
              )}
            </button>
          ))}
        </div>
      )}
      <div
        aria-labelledby={activeIndex >= 0 ? `knowledge-tab-${activeIndex}` : undefined}
        className="knowledge-rows"
        id="knowledge-tabpanel"
        role="tabpanel"
        tabIndex={0}
      >
        {parada.datos
          .filter((dato) => dato.grupo === tab)
          .map((dato) =>
            dato.grupo === "Laboratorio" ? (
              <LabRow dato={dato} key={dato.orden} />
            ) : (
              <KnowledgeRow key={dato.orden} label={dato.etiqueta} value={dato.valor} />
            ),
          )}
        {evolucion.map((dato) => (
          <KnowledgeRow
            key={dato.orden}
            label={dato.etiqueta}
            learned
            value={dato.detalle ? `${dato.valor} (${dato.detalle})` : dato.valor}
          />
        ))}
        {tab === "Historia" && grupos.includes("Laboratorio") && (
          <p className="lab-hint">
            Hay resultados de laboratorio para esta parada
            <button
              onClick={() => {
                selectTab("Laboratorio");
                tabsRef.current
                  ?.querySelector<HTMLButtonElement>(
                    `#knowledge-tab-${grupos.indexOf("Laboratorio")}`,
                  )
                  ?.focus();
              }}
              type="button"
            >
              Ver laboratorio
              <ArrowRightIcon />
            </button>
          </p>
        )}
      </div>
      <p className="lab-note">Valores de un laboratorio ficticio.</p>
    </aside>
  );
}

/** En un grupo de radios, las flechas mueven el foco y la selección a la vez. */
function moveWithinRadioGroup(
  event: KeyboardEvent<HTMLButtonElement>,
  index: number,
  values: string[],
  select: (value: string) => void,
) {
  const forward = event.key === "ArrowRight" || event.key === "ArrowDown";
  const backward = event.key === "ArrowLeft" || event.key === "ArrowUp";
  if (!forward && !backward) return;
  event.preventDefault();
  const target = (index + (forward ? 1 : -1) + values.length) % values.length;
  select(values[target]);
  event.currentTarget
    .closest('[role="radiogroup"]')
    ?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
    [target].focus();
}

/** Mide cuántos segundos estuvo oculta la pestaña mientras se respondía (telemetría). */
function useSegundosOculta() {
  const acumulado = useRef(0);
  const ocultaDesde = useRef<number | null>(null);
  useEffect(() => {
    const cambio = () => {
      if (document.hidden) ocultaDesde.current = Date.now();
      else if (ocultaDesde.current !== null) {
        acumulado.current += Date.now() - ocultaDesde.current;
        ocultaDesde.current = null;
      }
    };
    document.addEventListener("visibilitychange", cambio);
    return () => document.removeEventListener("visibilitychange", cambio);
  }, []);
  return () => Math.round(acumulado.current / 1000);
}

/** Una parada: la pregunta, sus opciones y, tras responder, la corrección si corresponde. */
function ParadaEnJuego({
  sesion,
  parada,
  tutorial,
  alTerminarTutorial,
  alResponder,
  alSeguir,
}: {
  sesion: Sesion;
  parada: Parada;
  /** El tutorial se muestra en la primera parada de la primera misión del alumno. */
  tutorial: boolean;
  alTerminarTutorial: () => void;
  alResponder: (orden: number, intento: Intento) => void;
  alSeguir: (orden: number) => void;
}) {
  const fuente = useFuente();
  const [selected, setSelected] = useState<string | null>(null);
  const [cambios, setCambios] = useState(0);
  const [confidence, setConfidence] = useState<(typeof niveles)[number]>("Algo");
  const [enviado, setEnviado] = useState<Intento | null>(null);
  const [expanded, setExpanded] = useState<string[]>([]);
  const segundosOculta = useSegundosOculta();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const nextActionRef = useRef<HTMLAnchorElement & HTMLButtonElement>(null);
  const enviar = useAccion((intento: Parameters<typeof fuente.enviarIntento>[1]) =>
    fuente.enviarIntento(sesion.id, intento),
  );

  // Si la parada ya estaba respondida (por ejemplo, tras recargar), se muestra como tal.
  const answered = enviado !== null || parada.respondida;
  // Una parada de refuerzo es una pregunta tipo examen: sin paciente ni datos (D-45).
  const esRefuerzo = parada.tipo === "Refuerzo";
  const paradasDeCaso = sesion.paradas.filter(({ tipo }) => tipo === "Caso").length;
  const siguiente = enviado?.siguiente_orden ?? parada.orden + 1;
  // La primera vez que se ve un refuerzo se explica qué es; «Entendido» (o responder) lo marca (D-50).
  const [explicado, setExplicado] = useState(false);
  const explicar = esRefuerzo && Boolean(parada.explicar_refuerzo) && !explicado;
  // Al llegar a una parada de refuerzo sin responder, una pantalla intermedia la anuncia (y la
  // primera vez explica qué es). «Ver la pregunta» la cierra y entonces aparece la pregunta.
  const [introVista, setIntroVista] = useState(false);
  const mostrarIntro = esRefuerzo && !parada.respondida && !introVista;
  function cerrarIntro() {
    setIntroVista(true);
    if (explicar) marcarExplicado();
  }
  function marcarExplicado() {
    setExplicado(true);
    void fuente.refuerzoExplicado().catch(() => undefined);
  }
  const correccion: Correccion | undefined = enviado?.correccion ?? parada.correccion;
  const finalizada = enviado ? enviado.sesion_finalizada : parada.orden === parada.total;
  const elegida = correccion?.opciones.find(({ elegida: e }) => e)?.id ?? selected;
  const noIdea = (correccion?.tipo_respuesta ?? (selected === NO_SE ? NO_SE : "")) === NO_SE;
  const choices = [
    ...parada.opciones.map(({ id }) => id),
    ...(parada.variante.permite_no_se ? [NO_SE] : []),
  ];

  useEffect(() => {
    if (answered) nextActionRef.current?.focus();
  }, [answered]);

  // Al entrar, el foco va a la pregunta: los atajos 1–4 solo actúan con el foco dentro (WCAG 2.1.4).
  useEffect(() => {
    headingRef.current?.focus();
  }, [parada.orden]);

  function choose(value: string) {
    if (value !== selected && selected !== null) setCambios((n) => n + 1);
    setSelected(value);
  }

  async function respond() {
    if (!selected || answered) return;
    const tipo = selected === NO_SE ? "No sé" : "Opción";
    const resultado = await enviar.ejecutar({
      orden: parada.orden,
      tipo_respuesta: tipo,
      opcion_id: tipo === "Opción" ? selected : undefined,
      confianza: tipo === "Opción" && parada.variante.pide_confianza ? confidence : undefined,
      cambio_respuesta: cambios > 0,
      tiempo_inactivo_s: segundosOculta(),
    });
    if (resultado) {
      if (explicar) marcarExplicado();
      setEnviado(resultado);
      alResponder(parada.orden, resultado);
    }
  }

  function handleShortcuts(event: KeyboardEvent<HTMLElement>) {
    // Con el tutorial abierto los atajos no actúan (los eventos del portal también suben por aquí).
    if (tutorial || mostrarIntro || answered || event.altKey || event.ctrlKey || event.metaKey || event.repeat)
      return;
    const target = event.target as HTMLElement;
    const optionIndex = Number(event.key) - 1;
    const option = parada.opciones[optionIndex];
    if (option) {
      event.preventDefault();
      choose(option.id);
      event.currentTarget
        .querySelectorAll<HTMLButtonElement>('[aria-labelledby="question-title"] [role="radio"]')
        [optionIndex]?.focus();
      return;
    }
    if (event.key === "Enter" && selected && !target.closest(".respond-button")) {
      event.preventDefault();
      void respond();
    }
  }

  // Tras responder, las opciones dejan de ser un control y quedan como resultado.
  function choiceProps(value: string) {
    if (answered) return {};
    const index = choices.indexOf(value);
    return {
      "aria-checked": selected === value,
      onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) =>
        moveWithinRadioGroup(event, index, choices, choose),
      role: "radio",
      tabIndex: selected === value || (!selected && index === 0) ? 0 : -1,
    };
  }

  const resultado = correccion?.resultado;
  const lineaDeResultado = !answered
    ? null
    : !correccion
      ? {
          clase: "neutral",
          texto: "Respuesta registrada.",
        }
      : resultado === "Correcta"
        ? { clase: "right", texto: "Correcto." }
        : resultado === "Incorrecta"
          ? { clase: "incorrect", texto: "No es la correcta. Revisa por qué." }
          : { clase: "neutral", texto: "Esta es la respuesta, con su porqué." };

  return (
    <div className={`play-grid ${esRefuerzo ? "single" : ""}`}>
      <section className="question-area card" onKeyDown={handleShortcuts}>
        {esRefuerzo && (
          <div className="refuerzo-cabecera">
            <p className="refuerzo-tag">Refuerzo · pregunta tipo examen</p>
            {parada.origen && (
              <p className="refuerzo-origen">
                <span>Origen</span> {parada.origen}
              </p>
            )}
          </div>
        )}
        <h1 id="question-title" ref={headingRef} tabIndex={-1}>
          {parada.enunciado}
        </h1>
        <div className="stop-lead">
          <div aria-atomic="true" aria-live="polite" className="result-live">
            {lineaDeResultado && (
              <p className={`result-line ${lineaDeResultado.clase}`}>
                {correccion && resultado !== NO_SE && resultado && (
                  <ResultIcon correct={resultado === "Correcta"} />
                )}
                {lineaDeResultado.texto}
              </p>
            )}
          </div>
          {parada.eleccion.hubo_alternativas && !answered && (
            <div className="level-adjustment variant-note">
              <CompassLogo />
              <span>
                {parada.variante.nombre.toLowerCase() === "guiada"
                  ? "Para ti elegimos una versión con más apoyo en esta parada."
                  : `Para ti elegimos la versión ${parada.variante.nombre.toLowerCase()} de esta parada.`}
              </span>
            </div>
          )}
        </div>
        <div
          aria-labelledby={answered ? undefined : "question-title"}
          role={answered ? undefined : "radiogroup"}
        >
          <div className={`answer-options ${answered ? "answered" : ""}`}>
            {parada.opciones.map((opcion, optionIndex) => {
              const resuelta = correccion?.opciones.find(({ id }) => id === opcion.id);
              const selectedWrong = Boolean(resuelta?.elegida && !resuelta.es_correcta);
              const showExpanded = expanded.includes(opcion.id);
              return (
                <div
                  className={`answer-wrap ${resuelta?.es_correcta ? "correct" : ""} ${selectedWrong ? "wrong" : ""}`}
                  key={opcion.id}
                  style={{ "--cascade": `${cascadeDelays[optionIndex] ?? 120}ms` } as CSSProperties}
                >
                  <button
                    {...choiceProps(opcion.id)}
                    aria-keyshortcuts={answered ? undefined : String(optionIndex + 1)}
                    className={`answer-option ${elegida === opcion.id ? "selected" : ""}`}
                    disabled={answered}
                    onClick={() => choose(opcion.id)}
                    type="button"
                  >
                    {opcion.texto}
                  </button>
                  {resuelta?.es_correcta && (
                    <div className="answer-feedback correct-feedback reveal">
                      <span>{resuelta.elegida ? "Correcta · tu respuesta" : "Correcta"}</span>
                      <p>{resuelta.explicacion}</p>
                    </div>
                  )}
                  {selectedWrong && resuelta && (
                    <>
                      <div className="answer-feedback wrong-feedback reveal">
                        <span>Tu respuesta</span>
                        <p>{resuelta.explicacion}</p>
                      </div>
                      {resuelta.error_probable && (
                        <div className="answer-feedback probable-feedback reveal">
                          <span>Error probable</span>
                          <p>{resuelta.error_probable}</p>
                        </div>
                      )}
                    </>
                  )}
                  {resuelta && !resuelta.es_correcta && !selectedWrong && (
                    <div className="why-not">
                      <button
                        aria-expanded={showExpanded}
                        aria-label={`Por qué no: ${opcion.texto}`}
                        className="reveal"
                        onClick={() =>
                          setExpanded((current) =>
                            current.includes(opcion.id)
                              ? current.filter((item) => item !== opcion.id)
                              : [...current, opcion.id],
                          )
                        }
                        type="button"
                      >
                        Por qué no
                      </button>
                      {showExpanded && <p>{resuelta.explicacion}</p>}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
          {!answered && parada.variante.permite_no_se && (
            <button
              {...choiceProps(NO_SE)}
              className={`no-idea ${selected === NO_SE ? "selected" : ""}`}
              onClick={() => choose(NO_SE)}
              type="button"
            >
              No sé
            </button>
          )}
        </div>
        {!answered && (
          <div className="response-bar">
            {!noIdea && parada.variante.pide_confianza && (
              <div className="confidence-control">
                <span id="confidence-label">¿Qué tan seguro estás?</span>
                <div aria-labelledby="confidence-label" role="radiogroup">
                  {niveles.map((level, index) => (
                    <button
                      aria-checked={confidence === level}
                      className={confidence === level ? "active" : ""}
                      key={level}
                      onClick={() => setConfidence(level)}
                      onKeyDown={(event) =>
                        moveWithinRadioGroup(event, index, [...niveles], (v) =>
                          setConfidence(v as (typeof niveles)[number]),
                        )
                      }
                      role="radio"
                      tabIndex={confidence === level ? 0 : -1}
                      type="button"
                    >
                      {level}
                    </button>
                  ))}
                </div>
              </div>
            )}
            <button
              className="respond-button"
              disabled={!selected || enviar.enCurso}
              onClick={respond}
              type="button"
            >
              {enviar.enCurso ? "Enviando…" : "Responder"}
            </button>
          </div>
        )}
        {enviar.error && <ErrorDeCarga mensaje={enviar.error.message} />}
        {answered && (
          <>
            {correccion?.explicacion && (
              <section
                aria-labelledby="question-explanation-title"
                className="question-explanation reveal"
              >
                <strong id="question-explanation-title">Explicación</strong>
                <p>{correccion.explicacion}</p>
              </section>
            )}
            {correccion?.para_recordar && (
              <RememberCard className="reveal" collapsible reminder={correccion.para_recordar} />
            )}
            {correccion?.perla && <PerlaClinica className="reveal" perla={correccion.perla} />}
            <div className="answer-next">
              {correccion?.competencia && (
                <div className="level-adjustment reveal">
                  <CompassLogo />
                  <span>
                    Con esto ajustamos tu nivel en{" "}
                    {correccion.competencia.despues.nombre.toLowerCase()}.
                  </span>
                </div>
              )}
              {finalizada ? (
                <Link
                  className="button-link next-stop-button"
                  ref={nextActionRef}
                  to={`/sesion/${sesion.id}/resultado`}
                >
                  Ver resultado
                </Link>
              ) : (
                <button
                  className="next-stop-button"
                  onClick={() => alSeguir(siguiente)}
                  ref={nextActionRef}
                  type="button"
                >
                  {siguiente > paradasDeCaso ? "Ir al refuerzo" : `Ir a la parada ${siguiente}`}
                </button>
              )}
            </div>
          </>
        )}
        {tutorial && !answered && <TutorialDeMision alTerminar={alTerminarTutorial} />}
        {mostrarIntro && (
          <ModalDeRefuerzo alContinuar={cerrarIntro} explicar={explicar} origen={parada.origen} />
        )}
      </section>
      {!esRefuerzo && (
        <KnowledgePanel key={parada.orden} paciente={sesion.mision.paciente} parada={parada} />
      )}
    </div>
  );
}

/** Carga la parada actual y la muestra. Cambiar de parada no recarga la sesión. */
function MisionEnJuego({ sesion }: { sesion: Sesion }) {
  const fuente = useFuente();
  const [orden, setOrden] = useState(sesion.parada_actual || sesion.paradas.length);
  // La ruta crece si el alumno falla algo: el servidor agrega las paradas de refuerzo al final.
  const [ruta, setRuta] = useState<ParadaDeRuta[]>(sesion.paradas);
  const [avance, setAvance] = useState<Avance>(() =>
    Object.fromEntries(
      sesion.paradas.filter((p) => p.estado === "respondida").map((p) => [p.orden, p.resultado]),
    ),
  );
  const [tutorial, setTutorial] = useState(sesion.tutorial_pendiente);
  const parada = useConsulta(() => fuente.parada(sesion.id, orden), [fuente, sesion.id, orden]);
  const terminada = Object.keys(avance).length === ruta.length;

  /** El tutorial se apaga para siempre en el servidor; si falla el aviso, se oculta igual. */
  function terminarTutorial() {
    setTutorial(false);
    void fuente.completarTutorial().catch(() => undefined);
  }

  /** Guarda la marca y, si el servidor abrió paradas nuevas (refuerzo), vuelve a leer la ruta. */
  async function alResponder(respondida: number, intento: Intento) {
    setAvance((actual) => ({ ...actual, [respondida]: intento.correccion?.resultado }));
    if (intento.siguiente_orden && intento.siguiente_orden > ruta.length) {
      try {
        setRuta((await fuente.sesion(sesion.id)).paradas);
      } catch {
        // sin la ruta nueva, la parada se abre igual al seguir; solo faltaría su marca
      }
    }
  }

  return (
    <>
      <PlayRoute actual={orden} avance={avance} ruta={ruta} />
      <Consulta consulta={parada} textoCargando="Preparando la parada…">
        {(datos) => (
          <ParadaEnJuego
            alResponder={(respondida, intento) => void alResponder(respondida, intento)}
            alSeguir={setOrden}
            alTerminarTutorial={terminarTutorial}
            key={datos.orden}
            parada={datos}
            sesion={{ ...sesion, paradas: ruta }}
            tutorial={tutorial && datos.orden === 1}
          />
        )}
      </Consulta>
      {/* El cronómetro va abajo, fuera de la ruta: arriba solo queda lo esencial. */}
      <div className="play-timer-pie">
        <PlayTimer
          desde={Date.parse(sesion.inicio)}
          estimado={sesion.mision.tiempo_estimado_s}
          running={!terminada}
        />
      </div>
    </>
  );
}

export function JugarPage() {
  const fuente = useFuente();
  const { id = "" } = useParams();
  const sesion = useConsulta(() => fuente.sesion(id), [fuente, id]);
  return (
    <div className="play-page">
      <FocusTopbar
        titulo={sesion.estado === "listo" ? sesion.datos.mision.titulo_publico : "Misión en curso"}
      />
      <main className="play-main">
        <Consulta consulta={sesion} textoCargando="Cargando la misión…">
          {(datos) =>
            datos.estado === "Finalizada" ? (
              <Navigate replace to={`/sesion/${datos.id}/resultado`} />
            ) : (
              <MisionEnJuego sesion={datos} />
            )
          }
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}
