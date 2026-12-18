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
import { abrirSesion, misionDelPaciente, nuevoAlumno, saltarBienvenida, URL_API } from "./apoyo";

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
  const desbordes: string[] = [];
  const captura = async (nombre: string, ancho: number) => {
    await esperarPantalla(page);
    await page.screenshot({ path: path.join(CARPETA, `${nombre}-${ancho}.png`), fullPage: true });
    // La página no debe tener scroll horizontal.
    const { ancho: visible, total } = await page.evaluate(() => ({
      ancho: document.documentElement.clientWidth,
      total: document.documentElement.scrollWidth,
    }));
    if (total > visible)
      desbordes.push(`${nombre}-${ancho}: la página mide ${total}px de ${visible}`);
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
    await saltarBienvenida(page);
    await expect(page.getByRole("heading", { name: "Hola, Alumno nuevo" })).toBeVisible();
    const id = await page.evaluate(() => localStorage.getItem("oddys-estudiante-id"));
    await request.post(`${URL_API}/api/demo/reiniciar`, {
      headers: { "X-Estudiante-Id": id ?? "" },
    });
    await page.goto("/inicio");
    await saltarBienvenida(page); // el reinicio reactivó la bienvenida (D-48)
    await expect(page.getByRole("button", { name: "Reiniciar este perfil" })).toBeVisible();
    await captura("nuevo-inicio", ancho);
  }
  expect(desbordes, `Pantallas con desborde horizontal:\n${desbordes.join("\n")}`).toEqual([]);
});

test("capturas T2: la corrección con «Por qué no» debajo del texto en pantallas chicas", async ({
  page,
  request,
}) => {
  test.setTimeout(120_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const estudiante = await nuevoAlumno(page, request);
  const hugo = await misionDelPaciente(request, estudiante, "Hugo");

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ALTO_INICIAL });
    await page.goto(`/sesion/${await abrirSesion(request, estudiante, hugo.id)}`);
    // Se responde mal (la opción A) para ver «Tu respuesta», el error probable y las opciones C y D.
    await page.getByRole("radiogroup").first().getByRole("radio").first().click();
    await page.getByRole("button", { name: "Responder" }).click();
    await expect(page.getByRole("button", { name: /Ir a la parada|Ver resultado/ })).toBeVisible({
      timeout: 15_000,
    });
    await esperarPantalla(page);
    await page.screenshot({
      path: path.join(CARPETA, `sesion-correccion-${ancho}.png`),
      fullPage: true,
    });
  }
});
