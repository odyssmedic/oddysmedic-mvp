// Capturas del pulido de resultado y progreso (después) en 375, 768 y 1280 px.
// Las de «antes» están en docs/verificacion/capturas_pulido/antes (de la Tarea 3C).
//
// Requisito: demo preparada. Salida: docs/verificacion/capturas_pulido/despues/ y /bruno/.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { jugarMision, misionConRefuerzo, misiones, nuevoAlumno } from "./apoyo";

const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas_pulido",
);
const ANCHOS = [375, 768, 1280];

async function captura(
  page: Page,
  carpeta: string,
  nombre: string,
  ancho: number,
  desbordes: string[],
) {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(900);
  fs.mkdirSync(path.join(CARPETA, carpeta), { recursive: true });
  await page.screenshot({
    path: path.join(CARPETA, carpeta, `${nombre}-${ancho}.png`),
    fullPage: true,
  });
  const { visible, total } = await page.evaluate(() => ({
    visible: document.documentElement.clientWidth,
    total: document.documentElement.scrollWidth,
  }));
  if (total > visible) desbordes.push(`${nombre}-${ancho}: mide ${total}px de ${visible}`);
}

test("capturas del pulido", async ({ page, request }) => {
  test.setTimeout(300_000);
  const desbordes: string[] = [];
  const candidata = await misionConRefuerzo(request);

  // Un alumno con una misión fallada (con refuerzo): comparable con las capturas de «antes».
  const estudiante = await nuevoAlumno(page, request);
  const mision = (await misiones(request, estudiante)).find(
    ({ codigo }) => codigo === candidata.codigo,
  )!;
  const sesion = await jugarMision(request, estudiante, mision.id, 1);

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ancho === 375 ? 667 : 900 });
    await page.goto(`/sesion/${sesion}/resultado`);
    await expect(page.locator(".stop-card").first()).toBeVisible();
    await captura(page, "despues", "resultado-con-refuerzo", ancho, desbordes);
    // Una tarjeta con la explicación abierta.
    await page
      .locator(".stop-card")
      .first()
      .getByRole("button", { name: "Ver explicación" })
      .click();
    await captura(page, "despues", "resultado-explicacion-abierta", ancho, desbordes);

    await page.goto("/progreso");
    await expect(page.locator(".competency-group").first()).toBeVisible();
    await captura(page, "despues", "progreso", ancho, desbordes);
  }

  // Bruno: muchas decisiones y errores (el «Ver todas» / «Ver más» cerrados y abiertos). Va en otra
  // pestaña porque la primera fuerza, en cada carga, la identidad del alumno de prueba.
  const bruno = await page.context().newPage();
  await bruno.goto("/entrar");
  await bruno.getByRole("button", { name: "Entrar como Bruno" }).click();
  await expect(bruno).toHaveURL("/inicio");
  for (const ancho of ANCHOS) {
    await bruno.setViewportSize({ width: ancho, height: ancho === 375 ? 667 : 900 });
    await bruno.goto("/progreso");
    await expect(bruno.locator(".competency-group").first()).toBeVisible();
    await captura(bruno, "bruno", "progreso", ancho, desbordes);
    await bruno.getByRole("button", { name: /^Ver todas/ }).click();
    await bruno.getByRole("button", { name: /^Ver más/ }).click();
    await captura(bruno, "bruno", "progreso-expandido", ancho, desbordes);
  }
  expect(desbordes, "ninguna captura debe tener scroll horizontal").toEqual([]);
});
