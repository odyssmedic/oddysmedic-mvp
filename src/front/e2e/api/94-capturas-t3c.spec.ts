// Capturas de la Tarea 3C en 375, 768 y 1280 px: las tres pantallas de bienvenida, cada paso del
// tutorial con su halo, el mensaje final, la parada de refuerzo con su origen y un skeleton de carga.
// Además un video corto del tutorial completo en 1280 px.
//
// Requisito: la demo preparada (`scripts/preparar_demo.sh`). Cómo correrlo:
//   E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 94
// Salida: docs/verificacion/capturas_t3c/. Ensucia la calibración: después, preparar_demo.sh.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { api, misionConRefuerzo, misiones, nuevoAlumno } from "./apoyo";

const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas_t3c",
);
const ANCHOS = [375, 768, 1280];

async function esperarPantalla(page: Page) {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(700);
}

/** Abre la sesión de la primera misión recomendada (el tutorial queda pendiente). */
async function abrirPrimeraMision(
  page: Page,
  estudiante: string,
  request: Parameters<typeof api>[0],
) {
  const primera = await api<{ mision: { id: string } }>(
    request,
    "GET",
    "/api/siguiente-caso",
    estudiante,
  );
  await page.goto(`/mision/${primera.mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page).toHaveURL(/\/sesion\/[0-9a-f-]+$/);
}

test("capturas T3C", async ({ page, request }) => {
  test.setTimeout(480_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const desbordes: string[] = [];
  const captura = async (nombre: string, ancho: number, paginaCompleta = false) => {
    await esperarPantalla(page);
    await page.screenshot({
      path: path.join(CARPETA, `${nombre}-${ancho}.png`),
      fullPage: paginaCompleta,
    });
    const { visible, total } = await page.evaluate(() => ({
      visible: document.documentElement.clientWidth,
      total: document.documentElement.scrollWidth,
    }));
    if (total > visible) desbordes.push(`${nombre}-${ancho}: mide ${total}px de ${visible}`);
  };
  const candidata = await misionConRefuerzo(request);

  for (const ancho of ANCHOS) {
    await page.setViewportSize({
      width: ancho,
      height: ancho === 375 ? 667 : ancho === 768 ? 1024 : 800,
    });

    // 1. Bienvenida: sus tres pantallas.
    await page.goto("/entrar"); // una página cargada, para poder guardar la identidad
    const nuevo = await nuevoAlumnoEnPagina(page, request, { bienvenida: true, tutorial: true });
    await page.goto("/inicio");
    await expect(page).toHaveURL("/bienvenida");
    await captura("bienvenida-1", ancho);
    await page.getByRole("button", { name: "Siguiente" }).click();
    await captura("bienvenida-2", ancho);
    await page.getByRole("button", { name: "Siguiente" }).click();
    await captura("bienvenida-3", ancho);
    await page.getByRole("button", { name: "Empezar" }).click();
    await expect(page).toHaveURL("/inicio");

    // 2. Skeleton: la misma pantalla mientras llegan los datos (se retrasa la respuesta a propósito).
    await page.route("**/api/siguiente-caso", async (ruta) => {
      await new Promise((resolver) => setTimeout(resolver, 2500));
      await ruta.continue().catch(() => undefined); // si ya se desactivó la ruta, no importa
    });
    await page.goto("/inicio");
    await expect(page.getByRole("status").first()).toBeVisible();
    await page.waitForTimeout(500);
    await page.screenshot({ path: path.join(CARPETA, `skeleton-carga-${ancho}.png`) });
    await page.waitForTimeout(2300); // deja terminar la respuesta retrasada
    await page.unroute("**/api/siguiente-caso");

    // 3. Tutorial: cada paso con su halo, el refuerzo y el mensaje final.
    await abrirPrimeraMision(page, nuevo, request);
    const tarjeta = page.getByRole("dialog");
    await expect(tarjeta).toBeVisible();
    for (let paso = 1; paso <= 10; paso++) {
      await esperarPantalla(page);
      await captura(`tutorial-paso${paso}`, ancho);
      const [, actual, total] =
        ((await tarjeta.locator(".tutorial-count").textContent()) ?? "").match(
          /Paso (\d+) de (\d+)/,
        ) ?? [];
      if (actual === total) break;
      await tarjeta.getByRole("button", { name: "Siguiente" }).click();
    }
    await tarjeta.getByRole("button", { name: "Empezar" }).click();
    await expect(page.locator(".play-timer-pie")).toBeVisible();
    await captura("sesion-cronometro-abajo", ancho, true);

    // 4. Parada de refuerzo con su origen y la explicación de la primera vez.
    const alumno = await nuevoAlumnoEnPagina(page, request, {});
    const mision = (await misiones(request, alumno)).find(
      ({ codigo }) => codigo === candidata.codigo,
    )!;
    await page.goto("/inicio");
    await expect(page.getByText(/Conociendo tu nivel/)).toBeVisible();
    await captura("inicio-nuevo", ancho, true);
    await page.goto(`/mision/${mision.id}`);
    await captura("ficha-mision", ancho, true);
    await page.getByRole("button", { name: "Empezar misión" }).click();
    const paradas = Number(
      (await page.locator(".stop-count").textContent())?.match(/de (\d+)/)?.[1],
    );
    for (let orden = 1; orden <= paradas; orden++) {
      await page.getByRole("radiogroup").first().getByRole("radio").nth(1).click();
      await page.getByRole("button", { name: "Responder" }).click();
      await expect(page.locator(".result-line")).toBeVisible();
      if (orden < paradas)
        await page.getByRole("button", { name: `Ir a la parada ${orden + 1}` }).click();
    }
    await page.getByRole("button", { name: "Ir al refuerzo" }).click();
    await expect(page.getByRole("dialog", { name: "Pregunta de refuerzo" })).toBeVisible();
    await captura("refuerzo-modal", ancho);
    await page.getByRole("button", { name: "Ver la pregunta" }).click();
    await expect(page.locator(".refuerzo-origen")).toBeVisible();
    await captura("refuerzo-origen", ancho, true);
    // Responder el refuerzo y ver el resultado (ruta centrada, barra del refuerzo de otro color).
    await page.getByRole("radiogroup").first().getByRole("radio").first().click();
    await page.getByRole("button", { name: "Responder" }).click();
    await page.getByRole("link", { name: "Ver resultado" }).click();
    await expect(page.getByRole("heading", { name: /Terminaste la misión/ })).toBeVisible();
    await captura("resultado-con-refuerzo", ancho, true);

    // Explorar: mapas más compactos y el filtro de misiones (hechas / por hacer).
    await page.goto("/explorar");
    await expect(page.locator(".mundos")).toBeVisible();
    await captura("explorar-mundos", ancho, true);
    await page.goto("/explorar/MUN-MI");
    await expect(page.locator(".mundos")).toBeVisible();
    await captura("explorar-territorios", ancho, true);
    await page.goto("/explorar/MUN-MI/TER-ENDO");
    await expect(page.locator(".mission-filter")).toBeVisible();
    await page.getByRole("button", { name: /^Hechas/ }).click();
    await captura("explorar-filtro-hechas", ancho);
    await page.getByRole("button", { name: /^Por hacer/ }).click();
    await captura("explorar-filtro-por-hacer", ancho);

    // Progreso: errores resaltados y sin hueco.
    await page.goto("/progreso");
    await expect(page.getByRole("heading", { name: "Errores que más se repiten" })).toBeVisible();
    await captura("progreso", ancho, true);
  }
  expect(desbordes, "ninguna captura debe tener scroll horizontal").toEqual([]);
});

test("video del tutorial completo en 1280 px", async ({ browser, request }, info) => {
  test.setTimeout(180_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const dirVideo = path.join(CARPETA, "_video");
  const contexto = await browser.newContext({
    baseURL: info.project.use.baseURL,
    viewport: { width: 1280, height: 800 },
    recordVideo: { dir: dirVideo, size: { width: 1280, height: 800 } },
  });
  const page = await contexto.newPage();
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  await abrirPrimeraMision(page, estudiante, request);
  const tarjeta = page.getByRole("dialog");
  await expect(tarjeta).toBeVisible();
  for (let paso = 1; paso <= 10; paso++) {
    await page.waitForTimeout(1800); // tiempo para ver el halo pulsar y leer la tarjeta
    const [, actual, total] =
      ((await tarjeta.locator(".tutorial-count").textContent()) ?? "").match(
        /Paso (\d+) de (\d+)/,
      ) ?? [];
    if (actual === total) break;
    await tarjeta.getByRole("button", { name: "Siguiente" }).click();
  }
  await page.waitForTimeout(1500);
  await tarjeta.getByRole("button", { name: "Empezar" }).click();
  await page.getByRole("radiogroup").first().getByRole("radio").first().click();
  await page.waitForTimeout(1200);
  const video = page.video()!;
  await contexto.close();
  await video.saveAs(path.join(CARPETA, "tutorial-1280.webm"));
  fs.rmSync(dirVideo, { recursive: true, force: true });
});

/** Crea un alumno nuevo (con las marcas indicadas pendientes) y se lo da al navegador. */
async function nuevoAlumnoEnPagina(
  page: Page,
  request: Parameters<typeof api>[0],
  pendientes: { bienvenida?: boolean; tutorial?: boolean },
): Promise<string> {
  const { id } = await api<{ id: string }>(request, "POST", "/api/estudiantes");
  if (!pendientes.bienvenida) await api(request, "POST", "/api/bienvenida/completar", id);
  if (!pendientes.tutorial) await api(request, "POST", "/api/tutorial/completar", id);
  await page.evaluate((valor) => localStorage.setItem("oddys-estudiante-id", valor), id);
  return id;
}
