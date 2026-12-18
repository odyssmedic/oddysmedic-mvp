// Capturas de la Tarea 1B: inicio, explorar (misiones), una sesión con feedback, resultado y
// progreso, en 375, 768 y 1280 px. Sirven para comparar el ANTES y el DESPUÉS de las correcciones.
//
// Cómo correrlo (con la pila de docker compose levantada):
//   CAPTURAS_T1B=antes   E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 91
//   CAPTURAS_T1B=despues E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 91
// Las imágenes quedan en docs/verificacion/capturas_t1b/<antes|despues>/.
//
// El alumno de la prueba juega varias misiones por la API (pacientes de edades y sexos distintos)
// para que «Casos recientes», el resultado y el progreso tengan con qué dibujarse. La sesión con
// feedback se responde desde la interfaz, en una misión que el Excel marca «Al finalizar».
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "@playwright/test";
import { abrirSesion, jugarMision, misionDelPaciente, nuevoAlumno } from "./apoyo";

const MOMENTO = process.env.CAPTURAS_T1B ?? "despues";
const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas_t1b",
  MOMENTO,
);
const ANCHOS = [375, 768, 1280];
const ALTO_INICIAL = 900;
/** Pacientes que juega el alumno de la prueba: de joven a mayor, mujeres y hombres. */
const PACIENTES_JUGADOS = ["Elena", "Hugo", "Rafael", "Lucía", "Teresa", "Óscar"];

test(`capturas T1B (${MOMENTO})`, async ({ page, request }) => {
  test.setTimeout(300_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const estudiante = await nuevoAlumno(page, request);

  const sesiones: Record<string, string> = {};
  for (const [i, nombre] of PACIENTES_JUGADOS.entries()) {
    const mision = await misionDelPaciente(request, estudiante, nombre);
    // Se alternan las opciones para que haya aciertos y errores.
    sesiones[nombre] = await jugarMision(request, estudiante, mision.id, i % 3);
  }
  // La sesión con feedback: Hugo (misión «Al finalizar» en el Excel), sin responder.
  const hugo = await misionDelPaciente(request, estudiante, "Hugo");
  const sesionAbierta = await abrirSesion(request, estudiante, hugo.id);

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ALTO_INICIAL });
    const rutas: Array<[string, string]> = [
      ["inicio", "/inicio"],
      ["explorar-misiones", "/explorar/MUN-MI/TER-ENDO"],
      ["resultado", `/sesion/${sesiones["Elena"]}/resultado`],
      ["progreso", "/progreso"],
    ];
    for (const [nombre, ruta] of rutas) {
      await page.goto(ruta);
      await expect(page.getByText(/Cargando|Preparando|Calculando|Buscando|Eligiendo/)).toHaveCount(
        0,
        { timeout: 30_000 },
      );
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(800);
      await page.screenshot({ path: path.join(CARPETA, `${nombre}-${ancho}.png`), fullPage: true });
    }

    // Sesión: se responde la parada 1 desde la interfaz y se captura lo que se ve después.
    // La sesión es nueva en cada ancho, para que cada captura parta de una parada sin responder.
    const sesion = ancho === ANCHOS[0] ? sesionAbierta : await abrirSesion(request, estudiante, hugo.id);
    await page.goto(`/sesion/${sesion}`);
    await page.getByRole("radiogroup").first().getByRole("radio").nth(1).click();
    await page.getByRole("button", { name: "Responder" }).click();
    await expect(page.getByRole("button", { name: /Ir a la parada|Ver resultado/ })).toBeVisible({
      timeout: 15_000,
    });
    await page.waitForTimeout(1000);
    await page.screenshot({
      path: path.join(CARPETA, `sesion-feedback-${ancho}.png`),
      fullPage: true,
    });

    // Lo mismo, pero con una respuesta equivocada: se ve la explicación de lo que eligió, la de la
    // correcta y el error probable. Solo se captura en «después» (el «antes» no tenía nada que mostrar).
    await page.goto(`/sesion/${await abrirSesion(request, estudiante, hugo.id)}`);
    await page.getByRole("radiogroup").first().getByRole("radio").first().click();
    await page.getByRole("button", { name: "Responder" }).click();
    await expect(page.getByRole("button", { name: /Ir a la parada|Ver resultado/ })).toBeVisible({
      timeout: 15_000,
    });
    await page.waitForTimeout(1000);
    await page.screenshot({
      path: path.join(CARPETA, `sesion-feedback-error-${ancho}.png`),
      fullPage: true,
    });
  }
});
