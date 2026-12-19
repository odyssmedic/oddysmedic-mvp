// Con VITE_API_URL configurada, ninguna pantalla lee del mock (sección C del reporte T1).
//
// Tres pruebas:
//   1. Estática: ningún archivo fuera de src/datos/mock importa el mock, salvo el contexto que
//      elige la fuente.
//   2. En ejecución: cada pantalla pide sus datos a la API, no dibuja controles de la demo y no
//      deja las claves que usa el mock en sessionStorage.
//   3. Con la API caída: cada pantalla muestra un error claro y NINGÚN dato falso.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "@playwright/test";
import { prepararAlumno, rutasDeLaAplicacion, URL_API } from "./apoyo";

/** Clave de sessionStorage donde MockDataSource guarda su estado (src/datos/mock/index.ts). */
const CLAVE_DEL_MOCK = "oddys-demo";

const RAIZ_SRC = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../src");

/** Lista todos los .ts/.tsx de una carpeta, con recursión. */
function archivosDe(carpeta: string): string[] {
  return fs.readdirSync(carpeta, { withFileTypes: true }).flatMap((entrada) => {
    const ruta = path.join(carpeta, entrada.name);
    if (entrada.isDirectory()) return archivosDe(ruta);
    return /\.(ts|tsx)$/.test(entrada.name) ? [ruta] : [];
  });
}

test("estático: solo contexto.tsx importa el mock", () => {
  const importanElMock = archivosDe(RAIZ_SRC)
    .filter((archivo) => !archivo.includes(`${path.sep}datos${path.sep}mock${path.sep}`))
    .filter((archivo) =>
      /from\s+["'][^"']*\/mock(\/[^"']*)?["']/.test(fs.readFileSync(archivo, "utf8")),
    )
    .map((archivo) => path.relative(RAIZ_SRC, archivo).split(path.sep).join("/"));
  expect(importanElMock).toEqual(["datos/contexto.tsx"]);

  // Y ese único archivo solo crea el mock cuando NO hay URL de la API.
  const contexto = fs.readFileSync(path.join(RAIZ_SRC, "datos/contexto.tsx"), "utf8");
  expect(contexto).toMatch(
    /urlDeLaApi\s*\?\s*new ApiDataSource\(urlDeLaApi\)\s*:\s*new MockDataSource\(\)/,
  );
});

test("en ejecución: cada pantalla usa la API real y no la demo", async ({ page, request }) => {
  const alumno = await prepararAlumno(page, request);
  const llamadas: string[] = [];
  page.on("request", (peticion) => {
    if (peticion.url().startsWith(`${URL_API}/api/`))
      llamadas.push(new URL(peticion.url()).pathname);
  });

  for (const [nombre, ruta] of rutasDeLaAplicacion(alumno)) {
    if (nombre === "landing") continue; // la portada es estática: no pide datos
    llamadas.length = 0;
    await page.goto(ruta);
    await expect(page.getByText(/Cargando|Preparando|Calculando|Buscando|Eligiendo/)).toHaveCount(
      0,
      { timeout: 30_000 },
    );
    // 1. Pidió datos a la API.
    expect(llamadas.length, `${nombre}: no hizo ninguna petición a ${URL_API}`).toBeGreaterThan(0);
    // 2. Ninguna pieza de la demo en el DOM.
    await expect(
      page.getByRole("button", { name: /Reiniciar demo/i }),
      `${nombre}: aparece «Reiniciar demo»`,
    ).toHaveCount(0);
    // 3. El mock guarda todo su estado en UNA clave de sessionStorage; con la API real no existe.
    // (Otras claves, como «oddys-cierres-vistos», son preferencias de pantalla y sí pueden estar.)
    const estadoDelMock = await page.evaluate(
      (clave) => window.sessionStorage.getItem(clave),
      CLAVE_DEL_MOCK,
    );
    expect(estadoDelMock, `${nombre}: existe el estado del mock en sessionStorage`).toBeNull();
  }
});

test("con la API caída: error claro y ningún dato falso", async ({ page, request }) => {
  const alumno = await prepararAlumno(page, request);
  // El front insiste hasta 90 s antes de dar el error (arranque en frío): se adelanta el reloj.
  await page.clock.install();
  // Se corta TODA petición a la API: el servidor «se cayó».
  await page.route(`${URL_API}/**`, (ruta) => ruta.abort("connectionrefused"));

  for (const [nombre, ruta] of rutasDeLaAplicacion(alumno)) {
    if (nombre === "landing" || nombre === "admin-carga") continue; // estática / sin datos al abrir
    await page.goto(ruta);
    const alerta = page.getByRole("alert").first();
    // Los rechazos de red llegan en tiempo real: se adelanta el reloj por pasos hasta ver el error.
    await expect
      .poll(
        async () => {
          await page.clock.runFor(10_000);
          return alerta.isVisible();
        },
        { message: `${nombre}: no muestra un error`, timeout: 30_000, intervals: [50] },
      )
      .toBe(true);
    await expect(alerta).toContainText("No pudimos conectar con el servidor");
    // Nada del contenido de demostración (el caso de Elena del mock) ni de la base.
    const cuerpo = (await page.locator("body").innerText()).toLowerCase();
    expect(cuerpo, `${nombre}: muestra contenido clínico aunque la API está caída`).not.toContain(
      "tsh",
    );
    expect(cuerpo, `${nombre}: muestra datos de una misión`).not.toContain("elena");
  }
});
