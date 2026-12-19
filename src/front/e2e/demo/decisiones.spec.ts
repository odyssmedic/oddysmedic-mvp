// Unitaria (sin navegador): agrupar decisiones consecutivas iguales del progreso.
import { expect, test } from "@playwright/test";
import { agruparDecisiones } from "../../src/utilidades/decisiones";
import type { DecisionDelSistema } from "../../src/datos/fuente";

const decision = (
  eleccion: string,
  minuto: number,
  motivo = "tiene sentido",
): DecisionDelSistema => ({
  tipo: "Variante",
  eleccion,
  motivo,
  fecha: `2026-12-18T10:${String(minuto).padStart(2, "0")}:00Z`,
});

test("junta las consecutivas iguales y cuenta las repeticiones", () => {
  // Más reciente primero.
  const grupos = agruparDecisiones([
    decision("A", 5),
    decision("A", 4),
    decision("A", 3),
    decision("B", 2),
    decision("A", 1),
  ]);
  expect(grupos.map(({ decision: d, veces }) => [d.eleccion, veces])).toEqual([
    ["A", 3],
    ["B", 1],
    ["A", 1], // la misma de antes, pero separada por otra: no se junta
  ]);
  // Conserva la fecha de la más reciente de cada grupo.
  expect(grupos[0].decision.fecha).toBe("2026-12-18T10:05:00Z");
});

test("el motivo distinto separa dos decisiones con la misma elección", () => {
  const grupos = agruparDecisiones([decision("A", 2, "uno"), decision("A", 1, "dos")]);
  expect(grupos).toHaveLength(2);
});

test("sin decisiones no hay grupos", () => {
  expect(agruparDecisiones([])).toEqual([]);
});
