// Piezas de la experiencia de la Tarea 3: el indicador del diagnóstico de inicio, el aviso de las
// misiones que continúan una historia, la perla clínica y el tutorial de la primera misión.
//
// Responsabilidad: presentación. Ninguna decide nada: el servidor dice cuándo hay diagnóstico,
// continuación, perla o tutorial; aquí solo se muestran.
import { useEffect, useRef, useState } from "react";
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

/** Un paso del tutorial: a qué parte de la pantalla real señala y qué dice. */
type PasoDeTutorial = { selector: string; titulo: string; texto: string };

const PASOS: PasoDeTutorial[] = [
  {
    selector: ".knowledge-panel",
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
];

/**
 * Tutorial de la primera misión: indicaciones cortas sobre la pantalla real, una por vez. Se puede
 * saltar en cualquier momento. No bloquea la pantalla: señala un elemento y el alumno puede seguir.
 *
 * Se salta (o se termina) con `alTerminar`, que avisa al servidor para que no vuelva a salir.
 */
export function TutorialDeMision({ alTerminar }: { alTerminar: () => void }) {
  // Solo se muestran los pasos cuyo elemento existe en esta parada (la variante decide si hay
  // «seguridad» o «No sé»).
  const [pasos, setPasos] = useState<PasoDeTutorial[] | null>(null);
  const [indice, setIndice] = useState(0);
  // La tarjeta se aparta del elemento señalado: si este queda a la derecha, ella va a la izquierda.
  const [aLaIzquierda, setALaIzquierda] = useState(false);
  const siguienteRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    setPasos(PASOS.filter((paso) => document.querySelector(paso.selector)));
  }, []);

  const paso = pasos?.[indice];

  // El elemento señalado se resalta y se acerca a la vista.
  useEffect(() => {
    if (!paso) return;
    const elemento = document.querySelector<HTMLElement>(paso.selector);
    elemento?.classList.add("tutorial-focus");
    // El elemento queda en la parte alta de la pantalla: la tarjeta ocupa la baja y no lo tapa.
    if (elemento) elemento.style.scrollMarginTop = "110px";
    elemento?.scrollIntoView({
      block: "start",
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth",
    });
    const caja = elemento?.getBoundingClientRect();
    setALaIzquierda(Boolean(caja && caja.left + caja.width / 2 > window.innerWidth / 2));
    siguienteRef.current?.focus({ preventScroll: true });
    return () => {
      elemento?.classList.remove("tutorial-focus");
      if (elemento) elemento.style.scrollMarginTop = "";
    };
  }, [paso]);

  // Mientras dura el tutorial la pantalla gana espacio abajo: así cualquier elemento se puede subir
  // a la parte alta sin que la tarjeta lo tape.
  useEffect(() => {
    document.body.classList.add("tutorial-activo");
    return () => document.body.classList.remove("tutorial-activo");
  }, []);

  // Esc salta el tutorial.
  useEffect(() => {
    const alTeclear = (evento: globalThis.KeyboardEvent) => {
      if (evento.key === "Escape") alTerminar();
    };
    document.addEventListener("keydown", alTeclear);
    return () => document.removeEventListener("keydown", alTeclear);
  }, [alTerminar]);

  if (!pasos || !paso) return null;
  const ultimo = indice === pasos.length - 1;
  return (
    <section
      aria-label="Tutorial de la primera misión"
      className={`tutorial-card ${aLaIzquierda ? "izquierda" : ""}`}
      role="dialog"
    >
      <p className="tutorial-count">
        Paso {indice + 1} de {pasos.length}
      </p>
      <h2>{paso.titulo}</h2>
      <p>{paso.texto}</p>
      <div className="tutorial-actions">
        <button className="tutorial-skip" onClick={alTerminar} type="button">
          Saltar tutorial
        </button>
        <button
          className="tutorial-next"
          onClick={() => (ultimo ? alTerminar() : setIndice(indice + 1))}
          ref={siguienteRef}
          type="button"
        >
          {ultimo ? "Entendido" : "Siguiente"}
        </button>
      </div>
    </section>
  );
}
