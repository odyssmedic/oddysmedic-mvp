// Capturas de la Tarea 2 en 375, 768 y 1280 px: la pantalla de entrada (selector de perfil), el
// inicio, explorar y progreso de Bruno, y el inicio del alumno nuevo.
//
// Requisito: la demo preparada (`scripts/preparar_demo.sh`). Cómo correrlo:
//   E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 92
// Las imágenes quedan en docs/verificacion/capturas_t2/.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { URL_API } from "./apoyo";

const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas_t2",
);
const ANCHOS = [375, 768, 1280];
const ALTO_INICIAL = 900;

/** Espera a que terminen de cargar los datos y las animaciones de entrada. */
async function esperarPantalla(page: Page) {
  await expect(page.getByText(/Cargando|Preparando|Calculando|Buscando|Eligiendo/)).toHaveCount(0, {
    timeout: 30_000,
  });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(800);
}

/** Olvida la identidad guardada y abre la pantalla de entrada. */
async function abrirEntrada(page: Page) {
  await page.goto("/entrar");
  await page.evaluate(() => localStorage.clear());
  await page.goto("/entrar");
  await expect(page.getByRole("heading", { name: "¿Con quién quieres entrar?" })).toBeVisible();
}

test("capturas T2: entrada, Bruno y alumno nuevo", async ({ page, request }) => {
  test.setTimeout(240_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const captura = async (nombre: string, ancho: number) => {
    await esperarPantalla(page);
    await page.screenshot({ path: path.join(CARPETA, `${nombre}-${ancho}.png`), fullPage: true });
  };

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ALTO_INICIAL });

    // La pantalla de entrada: el selector de perfil.
    await abrirEntrada(page);
    await expect(page.getByRole("button", { name: "Entrar como Bruno" })).toBeEnabled();
    await captura("entrada", ancho);

    // Bruno: inicio, explorar y progreso.
    await page.getByRole("button", { name: "Entrar como Bruno" }).click();
    await expect(page.getByRole("heading", { name: "Hola, Bruno" })).toBeVisible();
    await captura("bruno-inicio", ancho);
    await page.goto("/explorar/MUN-MI/TER-ENDO");
    await captura("bruno-explorar", ancho);
    await page.goto("/progreso");
    await captura("bruno-progreso", ancho);

    // Alumno nuevo: su inicio, con el perfil recién reiniciado.
    await abrirEntrada(page);
    await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
    await expect(page.getByRole("heading", { name: "Hola, Alumno nuevo" })).toBeVisible();
    const id = await page.evaluate(() => localStorage.getItem("oddys-estudiante-id"));
    await request.post(`${URL_API}/api/demo/reiniciar`, {
      headers: { "X-Estudiante-Id": id ?? "" },
    });
    await page.goto("/inicio");
    await expect(page.getByRole("button", { name: "Reiniciar este perfil" })).toBeVisible();
    await captura("nuevo-inicio", ancho);
  }
});
