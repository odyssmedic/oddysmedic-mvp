// Componentes de presentación compartidos por varias pantallas.
//
// Responsabilidad: solo dibujar. Reciben todo por props y no piden datos a nadie. Son los
// mismos de antes de la reorganización (estilos de index.css, sistema «Mar vinoso»), ahora
// fuera de App.tsx y alimentados con la forma de la API.
import { useId, useState, type ReactNode } from "react";
import { Link } from "react-router";
import type { Competencia } from "../datos/fuente";
import { datosDeDesarrollo } from "../datos/desarrollo";
import { plural } from "../utilidades/formato";
import { ArrowLeftIcon, BookmarkIcon, ChevronIcon, CompassMark, heartbeatPath } from "./icons";
import { retratoDePaciente, tonoDeRetrato, type PerfilDeRetrato } from "./portraits";

/** La marca: brújula y nombre. */
export function CompassLogo() {
  return (
    <div className="brand-lockup">
      <CompassMark />
      <span>OddysMedic</span>
    </div>
  );
}

/**
 * Retrato ilustrado de un paciente ficticio, sobre un círculo pastel. Nunca una foto.
 * Recibe el perfil del paciente (nombre, sexo y edad) y deja que `retratoDePaciente` decida el
 * dibujo: es la única puerta de entrada de los retratos en toda la aplicación.
 */
export function Portrait({
  paciente,
  className = "",
}: {
  paciente: PerfilDeRetrato;
  className?: string;
}) {
  return (
    <span className={`portrait ${tonoDeRetrato(paciente)} ${className}`}>
      <img alt="" src={retratoDePaciente(paciente)} />
    </span>
  );
}

/** Una onda de ECG que se dibuja una vez al montarse. */
export function Heartbeat() {
  return (
    <svg className="heartbeat" viewBox="0 0 80 28" fill="none" aria-hidden="true">
      <path className="heartbeat-path" d={heartbeatPath} pathLength="1" />
    </svg>
  );
}

/** Ruta corta decorativa de la tarjeta «Tu siguiente misión». */
export function MiniRoute() {
  return (
    <svg className="mini-route" viewBox="0 0 270 42" fill="none" aria-hidden="true">
      <path
        d="M17 25c35-20 52 7 89-4 31-9 36-29 69-17 28 10 38 23 78 5"
        stroke="#43D6BE"
        strokeWidth="2.5"
        strokeDasharray="5 6"
        strokeLinecap="round"
      />
      <circle cx="17" cy="25" r="7" fill="white" stroke="#C9C6E3" strokeWidth="2.5" />
      <circle cx="129" cy="15" r="7" fill="white" stroke="#C9C6E3" strokeWidth="2.5" />
      <circle cx="253" cy="9" r="7" fill="white" stroke="#C9C6E3" strokeWidth="2.5" />
    </svg>
  );
}

/** Rosa de los vientos decorativa. */
export function CompassRose() {
  return (
    <svg className="compass-rose" viewBox="0 0 104 104" aria-hidden="true">
      <circle cx="52" cy="52" r="35" fill="none" stroke="rgba(255,255,255,.3)" />
      <circle cx="52" cy="52" r="25" fill="none" stroke="rgba(255,255,255,.18)" />
      <path d="m52 13 7 32-7 7-7-7 7-32ZM52 91l-7-32 7-7 7 7-7 32Z" fill="rgba(255,255,255,.78)" />
      <path d="m13 52 32-7 7 7-7 7-32-7ZM91 52l-32 7-7-7 7-7 32 7Z" fill="rgba(255,255,255,.45)" />
      <circle cx="52" cy="52" r="3.5" fill="#43D6BE" />
      <text x="52" y="10" fill="rgba(255,255,255,.8)" fontSize="9" textAnchor="middle">
        N
      </text>
    </svg>
  );
}

/**
 * Una ruta de niveles («Medicina Interna › Endocrinología»): lista con el separador dibujado
 * en CSS, así el texto accesible no lleva comas ni «›» sueltos.
 */
export function RutaNiveles({ niveles }: { niveles: string[] }) {
  return (
    <ol className="ruta-niveles">
      {niveles.map((nivel) => (
        <li key={nivel}>{nivel}</li>
      ))}
    </ol>
  );
}

export type Nivel = { nombre: string; href?: string };

/**
 * Dónde estás en Mundo → Territorio → Misión. El botón vuelve al nivel anterior y la ruta
 * enlaza los anteriores; el actual va en negrita.
 */
export function Migas({ niveles }: { niveles: Nivel[] }) {
  const anterior = niveles[niveles.length - 2];
  return (
    <div className="migas">
      {anterior?.href && (
        <Link
          aria-label={`Volver a ${anterior.nombre}`}
          className="migas-volver"
          to={anterior.href}
        >
          <ArrowLeftIcon />
        </Link>
      )}
      <nav aria-label="Ruta de navegación">
        <ol>
          {niveles.map((nivel, index) => (
            <li key={nivel.nombre}>
              {index === niveles.length - 1 || !nivel.href ? (
                <strong aria-current="page">{nivel.nombre}</strong>
              ) : (
                <Link to={nivel.href}>{nivel.nombre}</Link>
              )}
            </li>
          ))}
        </ol>
      </nav>
    </div>
  );
}

/** Resultado de una parada, tal como lo da la API. */
export type Marca = "Correcta" | "Incorrecta" | "No sé" | "Omisión";

/** «No sé» y la omisión no se muestran como error: tienen su propia marca neutra. */
export function estadoDeMarca(marca: Marca | string | undefined) {
  if (marca === "Correcta") return "done";
  if (marca === "Incorrecta") return "error";
  return "neutral";
}

/** La marca de una parada: ✓, ✗ o «?». */
export function StopMark({ marca }: { marca: Marca | string | undefined }) {
  const estado = estadoDeMarca(marca);
  if (estado === "neutral") {
    return (
      <>
        <span aria-hidden="true">?</span>
        <span className="sr-only">{marca === "Omisión" ? "Sin responder" : "No sé"}</span>
      </>
    );
  }
  return (
    <svg
      aria-label={estado === "done" ? "Correcta" : "Incorrecta"}
      className="stop-mark"
      fill="none"
      role="img"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="2.2"
      viewBox="0 0 20 20"
    >
      <path d={estado === "done" ? "m5.5 10.3 3 3 6-6.6" : "m6.5 6.5 7 7m0-7-7 7"} />
    </svg>
  );
}

/** Ícono redondo de acierto o error. */
export function ResultIcon({ correct }: { correct: boolean }) {
  return (
    <svg className="result-icon" viewBox="0 0 20 20" aria-hidden="true">
      <circle cx="10" cy="10" r="9" fill="currentColor" opacity=".15" />
      {correct ? (
        <path
          d="m5.8 10.2 2.6 2.6 5.8-6"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      ) : (
        <path
          d="m7 7 6 6m0-6-6 6"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinecap="round"
        />
      )}
    </svg>
  );
}

/** «3 respuestas». */
export function answersLabel(count: number) {
  return plural(count, "respuesta", "respuestas");
}

/** La etiqueta de estado de una competencia, con su color. */
export function CompetencyStatus({ competency }: { competency: Competencia }) {
  const tone = !competency.tiene_evidencia
    ? "no-evidence"
    : competency.estado === "Refuerzo sugerido"
      ? "reinforce"
      : competency.estado === "Adecuado"
        ? "good"
        : "progressing";
  return <small className={`status-chip ${tone}`}>{competency.estado}</small>;
}

/**
 * Una competencia con su nivel. El % es σ(θ) y lo calcula el servidor; sin al menos 2
 * respuestas no se muestra, igual que el estado.
 */
export function Competency({ competency }: { competency: Competencia }) {
  return (
    <div className="competency-row">
      <div className="competency-head">
        <p>{competency.nombre}</p>
        <strong className="competency-percent">
          {competency.tiene_evidencia ? `${competency.nivel} %` : "—"}
        </strong>
      </div>
      <div className={`progress-track ${competency.tiene_evidencia ? "" : "dashed"}`}>
        {competency.tiene_evidencia && <span style={{ width: `${competency.nivel}%` }} />}
      </div>
      <div className="competency-foot">
        <CompetencyStatus competency={competency} />
        <span>{answersLabel(competency.respuestas)}</span>
      </div>
    </div>
  );
}

/** Abre y cierra un bloque sin saltos: la altura sigue al contenido. */
export function Collapse({ open, children }: { open: boolean; children: ReactNode }) {
  return (
    <div className={`collapse ${open ? "open" : ""}`} inert={!open}>
      <div>{children}</div>
    </div>
  );
}

const avisoDeValidacion = "Contenido sin validación médica.";

/** «Para recordar»: narrativa clínica en la voz de la historia, con el aviso al pie. */
export function RememberCard({
  reminder,
  collapsible = false,
  className = "",
}: {
  reminder: string;
  collapsible?: boolean;
  className?: string;
}) {
  const [open, setOpen] = useState(true);
  const panelId = useId();
  const content = (
    <>
      <div className="remember-body">
        <p>{reminder}</p>
      </div>
      <span className="remember-source">{avisoDeValidacion}</span>
    </>
  );
  return (
    <div className={`remember-card ${className}`}>
      {collapsible ? (
        <button
          aria-controls={panelId}
          aria-expanded={open}
          className="remember-head"
          onClick={() => setOpen((v) => !v)}
          type="button"
        >
          <BookmarkIcon />
          <strong>Para recordar</strong>
          <ChevronIcon />
        </button>
      ) : (
        <div className="remember-head">
          <BookmarkIcon />
          <strong>Para recordar</strong>
        </div>
      )}
      {collapsible ? (
        <div id={panelId}>
          <Collapse open={open}>{content}</Collapse>
        </div>
      ) : (
        content
      )}
    </div>
  );
}

/**
 * Selector de datos de desarrollo (?data=worst, empty, one, many). Es el único sitio donde un
 * enlace recarga a propósito: cambiar de juego de datos rehace la demo. No existe en producción.
 */
export function DevDataToggle() {
  const actual = datosDeDesarrollo();
  if (!actual) return null;
  const opciones: Array<[string, string]> = [
    ["demo", "Demo data"],
    ["worst", "Worst case"],
    ["empty", "0"],
    ["one", "1"],
    ["many", "Muchas"],
  ];
  return (
    <div className="dev-data-toggle">
      {opciones.map(([valor, texto]) => (
        <a
          className={actual === valor || (valor === "demo" && actual === "demo") ? "active" : ""}
          href={`?data=${valor}`}
          key={valor}
        >
          {texto}
        </a>
      ))}
    </div>
  );
}
