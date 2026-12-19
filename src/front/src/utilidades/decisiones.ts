// Utilidades de las «Decisiones del sistema» de la pantalla de progreso. Sin React: se pueden probar solas.
import type { DecisionDelSistema } from "../datos/fuente";

/** Una entrada de la línea de tiempo: la decisión más reciente del grupo y cuántas veces se repitió. */
export type DecisionAgrupada = { decision: DecisionDelSistema; veces: number };

/**
 * Junta decisiones CONSECUTIVAS iguales (mismo tipo, elección y motivo) en una sola entrada con su
 * número de repeticiones. Respeta el orden recibido (la más reciente primero) y conserva, de cada
 * grupo, la primera que aparece (la más reciente). Dos iguales separadas por otra distinta NO se juntan.
 */
export function agruparDecisiones(decisiones: DecisionDelSistema[]): DecisionAgrupada[] {
  const grupos: DecisionAgrupada[] = [];
  for (const decision of decisiones) {
    const ultimo = grupos.at(-1);
    const igual =
      ultimo !== undefined &&
      ultimo.decision.tipo === decision.tipo &&
      ultimo.decision.eleccion === decision.eleccion &&
      ultimo.decision.motivo === decision.motivo;
    if (igual) ultimo.veces += 1;
    else grupos.push({ decision, veces: 1 });
  }
  return grupos;
}
