// Pantalla: bienvenida del alumno nuevo («/bienvenida»).
//
// Responsabilidad: presentación. Tres pantallas cortas, a pantalla completa, antes del primer inicio:
// qué es OddysMedic, cómo funciona y «Empezar». Se pueden saltar. El servidor decide si se muestra
// (una sola vez por alumno, D-48): aquí solo se avisa al terminar o saltar.
//
// El lenguaje evita «evaluación» y «examen»: el diagnóstico de inicio va camuflado dentro de las
// primeras misiones y no debe presentarse como una prueba.
import { useState, type ReactNode } from "react";
import { Navigate } from "react-router";
import { CompassMark, heartbeatPath } from "../components/icons";
import { useFuente } from "../datos/contexto";
import { useAccion, useConsulta } from "../hooks/useConsulta";

type Pantalla = { titulo: string; texto: string; dibujo: ReactNode };

/** Línea de latido de ECG, el motivo del logo. */
function Latido() {
  return (
    <svg aria-hidden="true" className="bienvenida-latido" focusable="false" viewBox="0 0 80 32">
      <path d={heartbeatPath} fill="none" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

/** Tres puntos unidos por una línea: una decisión tras otra. */
function Decisiones() {
  return (
    <svg
      aria-hidden="true"
      className="bienvenida-decisiones"
      focusable="false"
      viewBox="0 0 120 40"
    >
      <path d="M12 28 C 40 28, 44 12, 60 12 S 84 28, 108 20" fill="none" strokeDasharray="5 5" />
      <circle cx="12" cy="28" r="7" />
      <circle cx="60" cy="12" r="7" />
      <circle cx="108" cy="20" r="7" />
    </svg>
  );
}

const PANTALLAS: Pantalla[] = [
  {
    titulo: "Bienvenido a OddysMedic",
    texto:
      "Practica tu razonamiento clínico con casos de pacientes ficticios. En cada caso decides qué hacer, paso a paso, decisión por decisión.",
    dibujo: <Latido />,
  },
  {
    titulo: "Se adapta a ti",
    texto:
      "Las misiones se ajustan a tu nivel mientras practicas. Y después de cada respuesta ves al instante qué opción era la mejor y por qué.",
    dibujo: <Decisiones />,
  },
  {
    titulo: "Todo listo",
    texto:
      "Empezamos con una primera misión. Una guía corta te mostrará cómo se juega y no tendrás que recordar nada.",
    dibujo: <CompassMark className="bienvenida-brujula" />,
  },
];

export function BienvenidaPage() {
  const fuente = useFuente();
  const estado = useConsulta(() => fuente.estadoDelAlumno(), [fuente]);
  const [indice, setIndice] = useState(0);
  const terminar = useAccion(() => fuente.completarBienvenida());
  const [salir, setSalir] = useState(false);

  /** Saltar y «Empezar» hacen lo mismo: guardar que ya se vio y pasar al inicio. */
  async function continuar() {
    await terminar.ejecutar();
    setSalir(true);
  }

  // Una sola vez por alumno: quien ya la vio (o la omitió) y llega aquí a mano vuelve al inicio.
  if (salir || (estado.estado === "listo" && !estado.datos.bienvenida_pendiente))
    return <Navigate replace to="/inicio" />;
  if (estado.estado === "cargando") return null;
  const pantalla = PANTALLAS[indice];
  const esUltima = indice === PANTALLAS.length - 1;

  return (
    <main aria-label="Bienvenida" className="bienvenida">
      <div className="bienvenida-barra">
        <span className="bienvenida-marca">
          <CompassMark />
          OddysMedic
        </span>
        {!esUltima && (
          <button className="bienvenida-saltar" onClick={() => void continuar()} type="button">
            Saltar
          </button>
        )}
      </div>
      <section aria-live="polite" className="bienvenida-pantalla" key={indice}>
        <div className="bienvenida-dibujo">{pantalla.dibujo}</div>
        <h1>{pantalla.titulo}</h1>
        <p>{pantalla.texto}</p>
      </section>
      <div className="bienvenida-pie">
        <ol aria-label="Pantallas de bienvenida" className="bienvenida-puntos">
          {PANTALLAS.map((_, i) => (
            <li
              aria-current={i === indice ? "step" : undefined}
              className={i === indice ? "activo" : ""}
              key={i}
            >
              <span className="sr-only">{`Pantalla ${i + 1} de ${PANTALLAS.length}`}</span>
            </li>
          ))}
        </ol>
        {esUltima ? (
          <button
            className="bienvenida-boton"
            disabled={terminar.enCurso}
            onClick={() => void continuar()}
            type="button"
          >
            Empezar
          </button>
        ) : (
          <button className="bienvenida-boton" onClick={() => setIndice(indice + 1)} type="button">
            Siguiente
          </button>
        )}
      </div>
    </main>
  );
}
