// Calificación de la misión al cerrarla: de 1 a 5 estrellas y un comentario opcional.
//
// Responsabilidad: el formulario. Se pidió en la reunión con el equipo para validar el producto
// con alumnos reales: se guarda en feedback_sesion. Si el alumno ya calificó, se muestra lo que
// dio y puede cambiarlo.
import { useId, useState, type FormEvent, type KeyboardEvent } from "react";
import { useFuente } from "../datos/contexto";
import type { FeedbackDeSesion } from "../datos/fuente";
import { useAccion } from "../hooks/useConsulta";
import { ErrorDeCarga } from "./EstadoDeCarga";

const ESTRELLAS = [1, 2, 3, 4, 5] as const;
const LARGO_MAXIMO = 1000;
const significado: Record<number, string> = {
  1: "No me sirvió",
  2: "Me sirvió poco",
  3: "Regular",
  4: "Me sirvió",
  5: "Me sirvió mucho",
};

function Estrella({ llena }: { llena: boolean }) {
  return (
    <svg aria-hidden="true" className="estrella" viewBox="0 0 24 24">
      <path
        d="m12 3.2 2.7 5.6 6.1.8-4.5 4.2 1.1 6-5.4-2.9-5.4 2.9 1.1-6-4.5-4.2 6.1-.8L12 3.2Z"
        fill={llena ? "currentColor" : "none"}
        stroke="currentColor"
        strokeLinejoin="round"
        strokeWidth="1.6"
      />
    </svg>
  );
}

/**
 * @param sesionId la sesión que se califica.
 * @param inicial la calificación ya guardada, si existe.
 */
export function CalificacionCaso({
  sesionId,
  inicial,
}: {
  sesionId: string;
  inicial?: FeedbackDeSesion;
}) {
  const fuente = useFuente();
  const [calificacion, setCalificacion] = useState(inicial?.calificacion ?? 0);
  const [comentario, setComentario] = useState(inicial?.comentario ?? "");
  const [guardado, setGuardado] = useState<FeedbackDeSesion | null>(inicial ?? null);
  const enviar = useAccion((feedback: FeedbackDeSesion) => fuente.calificar(sesionId, feedback));
  const tituloId = useId();
  const comentarioId = useId();

  async function alEnviar(evento: FormEvent) {
    // El formulario se maneja aquí: sin preventDefault, el navegador recargaría la página.
    evento.preventDefault();
    if (calificacion === 0) return;
    const respuesta = await enviar.ejecutar({
      calificacion,
      comentario: comentario.trim() || undefined,
    });
    if (respuesta) setGuardado(respuesta);
  }

  // Las flechas cambian la calificación, como en cualquier grupo de radios.
  function conTeclado(evento: KeyboardEvent<HTMLButtonElement>, valor: number) {
    const siguiente =
      evento.key === "ArrowRight" || evento.key === "ArrowUp"
        ? valor + 1
        : evento.key === "ArrowLeft" || evento.key === "ArrowDown"
          ? valor - 1
          : 0;
    if (siguiente < 1 || siguiente > 5) return;
    evento.preventDefault();
    setCalificacion(siguiente);
    evento.currentTarget.parentElement
      ?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
      [siguiente - 1]?.focus();
  }

  if (
    guardado &&
    guardado.calificacion === calificacion &&
    (guardado.comentario ?? "") === comentario.trim()
  ) {
    return (
      <section aria-labelledby={tituloId} className="calificacion card">
        <h2 id={tituloId}>¿Te sirvió esta misión?</h2>
        <p className="calificacion-gracias" role="status">
          Gracias. Calificaste la misión con {guardado.calificacion} de 5 (
          {significado[guardado.calificacion].toLowerCase()}).
        </p>
        <button className="calculation-toggle" onClick={() => setGuardado(null)} type="button">
          Cambiar mi calificación
        </button>
      </section>
    );
  }

  return (
    <section aria-labelledby={tituloId} className="calificacion card">
      <h2 id={tituloId}>¿Te sirvió esta misión?</h2>
      <form onSubmit={alEnviar}>
        <div
          aria-label="Calificación de 1 a 5"
          className="calificacion-estrellas"
          role="radiogroup"
        >
          {ESTRELLAS.map((valor) => (
            <button
              aria-checked={calificacion === valor}
              aria-label={`${valor} de 5: ${significado[valor]}`}
              className={valor <= calificacion ? "llena" : ""}
              key={valor}
              onClick={() => setCalificacion(valor)}
              onKeyDown={(evento) => conTeclado(evento, valor)}
              role="radio"
              tabIndex={calificacion === valor || (calificacion === 0 && valor === 1) ? 0 : -1}
              type="button"
            >
              <Estrella llena={valor <= calificacion} />
            </button>
          ))}
          <span aria-live="polite" className="calificacion-significado">
            {calificacion ? significado[calificacion] : "Elige de 1 a 5"}
          </span>
        </div>
        <label className="calificacion-comentario" htmlFor={comentarioId}>
          Comentario (opcional)
        </label>
        <textarea
          id={comentarioId}
          maxLength={LARGO_MAXIMO}
          onChange={(evento) => setComentario(evento.target.value)}
          placeholder="¿Qué mejorarías? ¿Algo no quedó claro?"
          rows={3}
          value={comentario}
        />
        <button
          className="respond-button"
          disabled={calificacion === 0 || enviar.enCurso}
          type="submit"
        >
          {enviar.enCurso ? "Enviando…" : "Enviar calificación"}
        </button>
        {enviar.error && <ErrorDeCarga mensaje={enviar.error.message} />}
      </form>
    </section>
  );
}
