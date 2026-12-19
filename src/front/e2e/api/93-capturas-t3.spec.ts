// Capturas de la Tarea 3 en 375, 768 y 1280 px: inicio del alumno nuevo (indicador, sin hueco),
// tutorial, misión de continuación en explorar, parada de refuerzo (antes y después de responder),
// resultado con perla clínica, corrección con perla «tras error» e inicio de Bruno.
//
// Requisito: la demo preparada (`scripts/preparar_demo.sh`). Cómo correrlo:
//   E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 93
// Las imágenes quedan en docs/verificacion/capturas_t3/. Esta prueba ensucia la calibración de las
// variantes: después hay que volver a correr scripts/preparar_demo.sh.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import {
  api,
  jugarMision,
  misionConRefuerzo,
  misiones,
  nuevoAlumno,
  saltarBienvenida,
  URL_API,
} from "./apoyo";

const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas_t3",
);
const ANCHOS = [375, 768, 1280];
const ALTO_INICIAL = 900;

/** Espera a que terminen de cargar los datos y las animaciones de entrada. */
async function esperarPantalla(page: Page) {
  await expect(page.getByText(/Cargando|Preparando|Calculando|Buscando|Eligiendo/)).toHaveCount(0, {
    timeout: 30_000,
  });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(900);
}

async function responderConLaOpcion(page: Page, indice: number) {
  await page.getByRole("radiogroup").first().getByRole("radio").nth(indice).click();
  await page.getByRole("button", { name: "Responder" }).click();
}

test("capturas T3", async ({ page, request }) => {
  test.setTimeout(480_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const desbordes: string[] = [];
  const captura = async (nombre: string, ancho: number, paginaCompleta = true) => {
    await esperarPantalla(page);
    await page.screenshot({
      path: path.join(CARPETA, `${nombre}-${ancho}.png`),
      fullPage: paginaCompleta,
    });
    const { visible, total } = await page.evaluate(() => ({
      visible: document.documentElement.clientWidth,
      total: document.documentElement.scrollWidth,
    }));
    if (total > visible)
      desbordes.push(`${nombre}-${ancho}: la página mide ${total}px de ${visible}`);
  };
  const candidata = await misionConRefuerzo(request);

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ALTO_INICIAL });

    // 1. Inicio del alumno nuevo (perfil vacío de la demo): indicador y estado vacío.
    await page.goto("/entrar");
    await page.evaluate(() => localStorage.clear());
    await page.goto("/entrar");
    await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
    await saltarBienvenida(page);
    await expect(page.getByRole("heading", { name: "Hola, Alumno nuevo" })).toBeVisible();
    const id = await page.evaluate(() => localStorage.getItem("oddys-estudiante-id"));
    await request.post(`${URL_API}/api/demo/reiniciar`, {
      headers: { "X-Estudiante-Id": id ?? "" },
    });
    await page.goto("/inicio");
    await saltarBienvenida(page); // el reinicio reactivó la bienvenida (D-48)
    await expect(page.getByText(/Conociendo tu nivel · misión 1 de 5/)).toBeVisible();
    await captura("nuevo-inicio", ancho);

    // 2. Tutorial en la primera misión (dos pasos).
    await page.goto("/inicio");
    await page.getByRole("link", { name: "Empezar misión" }).click();
    await page.getByRole("button", { name: "Empezar misión" }).click();
    const tutorial = page.getByRole("dialog");
    await expect(tutorial).toBeVisible();
    await captura("tutorial-paso1", ancho, false);
    await tutorial.getByRole("button", { name: "Siguiente" }).click();
    await tutorial.getByRole("button", { name: "Siguiente" }).click();
    await captura("tutorial-paso3", ancho, false);
    await tutorial.getByRole("button", { name: "Saltar tutorial" }).click();

    // 3. Misión de continuación en explorar, con la sugerencia de la anterior.
    const alumno = await nuevoAlumnoEnPagina(page, request);
    await page.goto("/explorar/MUN-MI/TER-ENDO");
    const lista = await misiones(request, alumno);
    const continuacion = lista.find(({ continuacion: c }) => c && !c.anterior_completada)!;
    const tarjeta = page.getByRole("article").filter({
      has: page.getByRole("heading", { name: continuacion.titulo_publico, exact: true }),
    });
    await expect(tarjeta.getByText(/Te recomendamos empezar por/)).toBeVisible();
    await tarjeta.scrollIntoViewIfNeeded();
    await esperarPantalla(page);
    await tarjeta.screenshot({ path: path.join(CARPETA, `continuacion-explorar-${ancho}.png`) });
    await page.goto(`/mision/${continuacion.id}`);
    await captura("continuacion-ficha", ancho);

    // 4. Corrección con perla «tras error»: Elena, parada 1, opción 2.
    await api(request, "POST", "/api/tutorial/completar", alumno);
    const elena = lista.find(({ codigo }) => codigo === "MIS-0001")!;
    await page.goto(`/mision/${elena.id}`);
    await page.getByRole("button", { name: "Empezar misión" }).click();
    await expect(page.locator(".question-area")).toBeVisible();
    await responderConLaOpcion(page, 1);
    await expect(page.getByRole("complementary", { name: "Perla clínica" })).toBeVisible();
    await captura("correccion-perla-tras-error", ancho);

    // 5. Resultado con perla clínica (misión de Lucía, con perla «Fin de misión»).
    const lucia = lista.find(({ codigo }) => codigo === "MIS-0004")!;
    const sesionDeLucia = await jugarMision(request, alumno, lucia.id, 0);
    await page.goto(`/sesion/${sesionDeLucia}/resultado`);
    await expect(page.getByRole("region", { name: "Perla clínica" })).toBeVisible();
    await captura("resultado-perla", ancho);

    // 6. Parada de refuerzo: antes y después de responder.
    const alumnoDeRefuerzo = await nuevoAlumnoEnPagina(page, request);
    await api(request, "POST", "/api/tutorial/completar", alumnoDeRefuerzo);
    const delRefuerzo = (await misiones(request, alumnoDeRefuerzo)).find(
      ({ codigo }) => codigo === candidata.codigo,
    )!;
    await page.goto(`/mision/${delRefuerzo.id}`);
    await page.getByRole("button", { name: "Empezar misión" }).click();
    const paradas = Number(
      (await page.locator(".stop-count").textContent())?.match(/de (\d+)/)?.[1],
    );
    for (let orden = 1; orden <= paradas; orden++) {
      await responderConLaOpcion(page, 1);
      await expect(page.locator(".result-line")).toBeVisible();
      if (orden < paradas)
        await page.getByRole("button", { name: `Ir a la parada ${orden + 1}` }).click();
    }
    await page.getByRole("button", { name: "Ir al refuerzo" }).click();
    await page.getByRole("button", { name: "Ver la pregunta" }).click();
    await expect(page.getByText("Refuerzo · pregunta tipo examen")).toBeVisible();
    await captura("refuerzo-pregunta", ancho);
    await responderConLaOpcion(page, 0);
    await expect(page.getByText("Explicación")).toBeVisible();
    await captura("refuerzo-correccion", ancho);

    // 7. Inicio de Bruno: «Tus competencias» reordenadas.
    await page.goto("/entrar");
    await page.evaluate(() => localStorage.clear());
    await page.goto("/entrar");
    await page.getByRole("button", { name: "Entrar como Bruno" }).click();
    await expect(page.getByRole("heading", { name: "Hola, Bruno" })).toBeVisible();
    await captura("bruno-inicio", ancho);
  }
  expect(desbordes, "ninguna captura debe tener scroll horizontal").toEqual([]);
});

/** Crea un alumno nuevo y se lo da al navegador, aunque ya haya cargado la aplicación. */
async function nuevoAlumnoEnPagina(
  page: Page,
  request: Parameters<typeof nuevoAlumno>[1],
): Promise<string> {
  const { id } = await api<{ id: string }>(request, "POST", "/api/estudiantes");
  await page.evaluate((valor) => localStorage.setItem("oddys-estudiante-id", valor), id);
  return id;
}
