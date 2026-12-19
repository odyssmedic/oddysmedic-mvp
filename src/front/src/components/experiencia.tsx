// Piezas de la experiencia de la Tarea 3: el indicador del diagnóstico de inicio, el aviso de las
// misiones que continúan una historia, la perla clínica y el tutorial de la primera misión.
//
// Responsabilidad: presentación. Ninguna decide nada: el servidor dice cuándo hay diagnóstico,
// continuación, perla o tutorial; aquí solo se muestran.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router";
import { CompassIcon, InfoIcon } from "./icons";
import type { EtapaDeDiagnostico, Mision, Perla } from "../datos/fuente";
import { nombreDePaciente } from "../utilidades/formato";

/**
 * «Conociendo tu nivel · misión 2 de 5». Discreto y sin vocabulario de examen: el alumno no debe
 * sentir que lo evalúan.
 */
export function IndicadorDeDiagnostico({ etapa }: { etapa: EtapaDeDiagnostico }) {
  return (
    <p
      aria-label={`Conociendo tu nivel: misión ${etapa.mision_actual} de ${etapa.total}`}
      className="level-pill"
    >
      <CompassIcon />
      <span>
        Conociendo tu nivel · misión {etapa.mision_actual} de {etapa.total}
      </span>
    </p>
  );
}

/**
 * Aviso de una misión que continúa la historia de un paciente. Si el alumno aún no jugó la misión
 * anterior, la sugiere con un enlace; nunca impide entrar.
 */
export function AvisoDeContinuacion({ mision }: { mision: Mision }) {
  const continuacion = mision.continuacion;
  if (!continuacion) return null;
  const paciente = nombreDePaciente(mision.paciente.alias);
  const sugerirAnterior =
    !continuacion.anterior_completada && continuacion.anterior_id && continuacion.anterior_titulo;
  return (
    <div className="continuation-note">
      <p>
        <strong>Continúa la historia de {paciente}.</strong>
      </p>
      {sugerirAnterior && (
        <p>
          Te recomendamos empezar por{" "}
          <Link to={`/mision/${continuacion.anterior_id}`}>«{continuacion.anterior_titulo}»</Link>.
        </p>
      )}
    </div>
  );
}

/**
 * Una perla clínica: una idea corta para llevarse. Va en el resultado («Fin de misión») o dentro de
 * la corrección tras un error. En borrador lleva el aviso de que no está validada.
 */
export function PerlaClinica({
  perla,
  titulo = "Perla clínica",
  className = "",
}: {
  perla: Perla;
  titulo?: string;
  className?: string;
}) {
  return (
    <aside aria-label={titulo} className={`pearl-card ${className}`}>
      <div className="pearl-head">
        <InfoIcon />
        <strong>{titulo}</strong>
      </div>
      <div className="pearl-body">
        <h3>{perla.titulo}</h3>
        <p>{perla.contenido}</p>
      </div>
      {perla.sin_validar && (
        <span className="remember-source">Contenido sin validación médica.</span>
      )}
    </aside>
  );
}

/**
 * Pantalla intermedia que anuncia una parada de refuerzo antes de mostrar su pregunta. La primera vez
 * que un alumno ve un refuerzo, explica qué es; después solo lo anuncia. Como el tutorial, deja la
 * aplicación inerte mientras está abierta.
 *
 * Parámetros: alContinuar («Ver la pregunta»); explicar (primera vez); origen (de dónde viene la
 * pregunta, si se sabe).
 */
export function ModalDeRefuerzo({
  alContinuar,
  explicar,
  origen,
}: {
  alContinuar: () => void;
  explicar: boolean;
  origen?: string;
}) {
  const botonRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const raiz = document.getElementById("root");
    raiz?.setAttribute("inert", "");
    botonRef.current?.focus();
    return () => raiz?.removeAttribute("inert");
  }, []);
  return createPortal(
    <div className="refuerzo-modal-capa">
      <section
        aria-labelledby="refuerzo-modal-titulo"
        aria-modal="true"
        className="refuerzo-modal"
        role="dialog"
      >
        <p className="refuerzo-modal-etiqueta">Refuerzo</p>
        <h2 id="refuerzo-modal-titulo">Pregunta de refuerzo</h2>
        <p>Una última pregunta, tipo examen, sobre lo que más te costó en este caso.</p>
        {explicar && (
          <p className="refuerzo-modal-aparte">
            No forma parte del caso: sirve para practicar y ajustar tu nivel.
          </p>
        )}
        {origen && (
          <p className="refuerzo-modal-origen">
            <span>Origen</span> {origen}
          </p>
        )}
        <button className="tutorial-next" onClick={alContinuar} ref={botonRef} type="button">
          Ver la pregunta
        </button>
      </section>
    </div>,
    document.body,
  );
}

/** Un paso del tutorial: a qué parte de la pantalla real señala (si señala alguna) y qué dice. */
type PasoDeTutorial = {
  selector?: string;
  titulo: string;
  texto: string;
  /** Texto del botón principal; por defecto «Siguiente». El último paso dice «Empezar». */
  boton?: string;
};

const PASOS: PasoDeTutorial[] = [
  {
    selector: ".knowledge-tabs",
    titulo: "La historia del paciente",
    texto:
      "Aquí está lo que sabes de la persona. Las pestañas separan la historia, la exploración y los estudios.",
  },
  {
    selector: ".question-area > h1",
    titulo: "La pregunta",
    texto: "Cada parada plantea una decisión. Elige la mejor opción con lo que ves en la historia.",
  },
  {
    selector: ".confidence-control",
    titulo: "Tu seguridad",
    texto: "Dinos qué tan seguro estás: nos ayuda a conocerte mejor. No cambia la nota.",
  },
  {
    selector: ".no-idea",
    titulo: "«No sé» es válido",
    texto: "Si no lo sabes, elígelo. Cuenta como información para elegir tu siguiente misión.",
  },
  {
    selector: ".respond-button",
    titulo: "La corrección",
    texto:
      "Al responder verás al instante si acertaste y por qué. Lo importante es entender el razonamiento.",
  },
  {
    titulo: "Un refuerzo al final",
    texto:
      "Si te equivocas, al final puede aparecer una pregunta tipo examen. Te diremos de dónde viene.",
  },
  {
    titulo: "¡Ahora te toca a ti!",
    texto: "Prueba completando este caso.",
    boton: "Empezar",
  },
];

/** Hasta 520 px de ancho la tarjeta del tutorial va como hoja inferior. */
const ANCHO_DE_HOJA = 520;
const MARGEN = 16;
const SEPARACION = 14;
const RELLENO_DEL_HALO = 6;

type Caja = { top: number; left: number; width: number; height: number };
type Colocacion = { halo: Caja | null; tarjeta: { top: number; left: number } | null };

/**
 * Decide dónde va la tarjeta para no tapar el elemento señalado: debajo, arriba, a la derecha o a la
 * izquierda, la primera que quepa en la ventana. Si ninguna cabe, abajo (queda parcialmente fuera
 * y el alumno puede hacer scroll).
 */
function colocarTarjeta(objetivo: Caja, ancho: number, alto: number) {
  const ventana = { ancho: window.innerWidth, alto: window.innerHeight };
  const limitar = (valor: number, minimo: number, maximo: number) =>
    Math.min(Math.max(valor, minimo), Math.max(minimo, maximo));
  const centrado = limitar(
    objetivo.left + objetivo.width / 2 - ancho / 2,
    MARGEN,
    ventana.ancho - ancho - MARGEN,
  );
  const candidatas = [
    { top: objetivo.top + objetivo.height + SEPARACION, left: centrado },
    { top: objetivo.top - SEPARACION - alto, left: centrado },
    {
      top: limitar(objetivo.top, MARGEN, ventana.alto - alto - MARGEN),
      left: objetivo.left + objetivo.width + SEPARACION,
    },
    {
      top: limitar(objetivo.top, MARGEN, ventana.alto - alto - MARGEN),
      left: objetivo.left - SEPARACION - ancho,
    },
  ];
  const cabe = (c: { top: number; left: number }) =>
    c.top >= MARGEN &&
    c.left >= MARGEN &&
    c.top + alto <= ventana.alto - MARGEN &&
    c.left + ancho <= ventana.ancho - MARGEN;
  return candidatas.find(cabe) ?? candidatas[0];
}

/**
 * Tutorial de la primera misión: indicaciones cortas sobre la pantalla real, una por vez.
 *
 *  - Mientras está activo, NADA fuera del paso responde a clics ni a teclado: la aplicación entera
 *    queda `inert` y el tutorial vive en un portal fuera de ella.
 *  - El resto de la pantalla se oscurece y el elemento señalado queda rodeado por un halo que pulsa
 *    3 veces y luego queda fijo (con `prefers-reduced-motion`, fijo sin pulso).
 *  - La tarjeta se ancla al elemento: se coloca donde no lo tape y se reacomoda al cambiar de paso, de
 *    scroll o de tamaño de ventana. Hasta 520 px de ancho va como hoja inferior.
 *
 * `alTerminar` se llama al saltarlo (Esc o «Saltar tutorial») y al pulsar «Empezar» en el último paso.
 */
export function TutorialDeMision({ alTerminar }: { alTerminar: () => void }) {
  // Solo se muestran los pasos cuyo elemento existe en esta parada (la variante decide si hay
  // «seguridad» o «No sé»).
  const [pasos, setPasos] = useState<PasoDeTutorial[] | null>(null);
  const [indice, setIndice] = useState(0);
  const [colocacion, setColocacion] = useState<Colocacion>({ halo: null, tarjeta: null });
  // Hasta que el halo y la tarjeta tienen su primera posición no se animan sus movimientos: así el
  // primer paso aparece donde debe y los siguientes se deslizan desde el anterior.
  const [animar, setAnimar] = useState(false);
  const tarjetaRef = useRef<HTMLElement>(null);
  const botonRef = useRef<HTMLButtonElement>(null);
  const paso = pasos?.[indice];

  useEffect(() => {
    setPasos(PASOS.filter((p) => !p.selector || document.querySelector(p.selector)));
  }, []);

  // Toda la aplicación queda inerte: ni clics ni teclado ni lectores de pantalla llegan a ella.
  useEffect(() => {
    const raiz = document.getElementById("root");
    raiz?.setAttribute("inert", "");
    document.body.classList.add("tutorial-activo");
    return () => {
      raiz?.removeAttribute("inert");
      document.body.classList.remove("tutorial-activo");
    };
  }, []);

  // Esc salta el tutorial.
  useEffect(() => {
    const alTeclear = (evento: globalThis.KeyboardEvent) => {
      if (evento.key === "Escape") alTerminar();
    };
    document.addEventListener("keydown", alTeclear);
    return () => document.removeEventListener("keydown", alTeclear);
  }, [alTerminar]);

  // Calcula (y recalcula al cambiar de scroll o de tamaño) dónde van el halo y la tarjeta.
  useLayoutEffect(() => {
    if (!paso) return;
    const objetivo = paso.selector ? document.querySelector<HTMLElement>(paso.selector) : null;
    const hoja = window.innerWidth <= ANCHO_DE_HOJA;

    // El elemento señalado se acerca a la vista: en el centro si hay tarjeta lateral o encima/debajo;
    // en la parte alta si la tarjeta es una hoja inferior.
    if (objetivo) {
      objetivo.style.scrollMarginTop = hoja ? "80px" : "";
      objetivo.scrollIntoView({ block: hoja ? "start" : "center" });
    }

    const recolocar = () => {
      const tarjeta = tarjetaRef.current;
      if (!objetivo || !tarjeta) {
        setColocacion({ halo: null, tarjeta: null });
        return;
      }
      const r = objetivo.getBoundingClientRect();
      const halo = {
        top: r.top - RELLENO_DEL_HALO,
        left: r.left - RELLENO_DEL_HALO,
        width: r.width + 2 * RELLENO_DEL_HALO,
        height: r.height + 2 * RELLENO_DEL_HALO,
      };
      setColocacion({
        halo,
        tarjeta: hoja ? null : colocarTarjeta(halo, tarjeta.offsetWidth, tarjeta.offsetHeight),
      });
    };
    recolocar();
    const cuadro = requestAnimationFrame(() => setAnimar(true));
    window.addEventListener("resize", recolocar);
    window.addEventListener("scroll", recolocar, { passive: true });
    const observador = new ResizeObserver(recolocar);
    if (objetivo) observador.observe(objetivo);
    if (tarjetaRef.current) observador.observe(tarjetaRef.current);
    botonRef.current?.focus({ preventScroll: true });
    return () => {
      cancelAnimationFrame(cuadro);
      window.removeEventListener("resize", recolocar);
      window.removeEventListener("scroll", recolocar);
      observador.disconnect();
      if (objetivo) objetivo.style.scrollMarginTop = "";
    };
  }, [paso]);

  if (!pasos || !paso) return null;
  const ultimo = indice === pasos.length - 1;
  const { tarjeta } = colocacion;
  const estiloDeTarjeta = tarjeta ? { top: tarjeta.top, left: tarjeta.left } : undefined;
  // El foco es siempre el mismo elemento: entre pasos se desliza y cambia de tamaño. En los pasos sin
  // elemento se cierra hasta un punto en el centro y la sombra cubre toda la pantalla.
  const halo: Caja = colocacion.halo ?? {
    top: window.innerHeight / 2,
    left: window.innerWidth / 2,
    width: 0,
    height: 0,
  };

  return createPortal(
    <div className="tutorial-capa">
      <div
        aria-hidden="true"
        className={`tutorial-halo ${animar ? "animado" : ""} ${colocacion.halo ? "" : "sin-foco"}`}
        style={{ top: halo.top, left: halo.left, width: halo.width, height: halo.height }}
      >
        {/* La clave vuelve a lanzar el pulso (3 veces) en cada paso con elemento. */}
        {colocacion.halo && <span className="tutorial-halo-pulso" key={indice} />}
      </div>
      <section
        aria-labelledby="tutorial-titulo"
        aria-modal="true"
        className={`tutorial-card ${tarjeta ? "anclada" : ""} ${animar ? "animado" : ""}`}
        ref={tarjetaRef}
        role="dialog"
        style={estiloDeTarjeta}
      >
        {/* El contenido entra con un fundido en cada paso (la clave lo vuelve a montar). */}
        <div className="tutorial-contenido" key={indice}>
          <p className="tutorial-count">
            Paso {indice + 1} de {pasos.length}
          </p>
          <h2 id="tutorial-titulo">{paso.titulo}</h2>
          <p>{paso.texto}</p>
        </div>
        <div className="tutorial-actions">
          {!ultimo && (
            <button className="tutorial-skip" onClick={alTerminar} type="button">
              Saltar tutorial
            </button>
          )}
          <button
            className="tutorial-next"
            onClick={() => (ultimo ? alTerminar() : setIndice(indice + 1))}
            ref={botonRef}
            type="button"
          >
            {paso.boton ?? (ultimo ? "Empezar" : "Siguiente")}
          </button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
