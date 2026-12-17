// Capturas de todas las rutas en 375, 768 y 1280 px de ancho, y detector de desbordes (sección G).
//
// Qué hace: con el backend real, recorre cada ruta de la aplicación en tres anchos, guarda una
// captura de página completa en docs/verificacion/capturas/ y comprueba que la página NO tiene
// scroll horizontal (ningún elemento se sale del ancho de la pantalla). Los elementos dentro de
// una zona con su propio scroll horizontal (por ejemplo una tabla ancha) se ignoran: ese scroll
// es intencional.
//
// Cómo correrlo:
//   E2E_FRONT_URL=http://localhost:5173 npx playwright test --project=api 90
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "@playwright/test";
import { nuevaSesionDeElena, prepararAlumno, rutasDeLaAplicacion } from "./apoyo";

const CARPETA = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../docs/verificacion/capturas",
);
const ANCHOS = [375, 768, 1280];
const ALTO_INICIAL = 900;

type Desborde = { ancho: number; anchoDeLaPagina: number; ofensores: string[] };

/** Mide si algo se sale del ancho de la pantalla y devuelve quién. */
async function medirDesborde(page: import("@playwright/test").Page): Promise<Desborde> {
  return page.evaluate(() => {
    const ancho = document.documentElement.clientWidth;
    const ofensores: string[] = [];
    // ¿Su desborde es inofensivo? Lo es si está en una zona solo para lectores de pantalla
    // (.sr-only), si una zona con su propio scroll horizontal lo contiene, o si un ancestro que
    // recorta el contenido (overflow hidden/clip) cabe dentro de la pantalla: entonces el adorno
    // se corta dentro de su tarjeta y la página no se ensancha.
    const inofensivo = (el: Element) => {
      for (
        let padre: Element | null = el;
        padre && padre !== document.body;
        padre = padre.parentElement
      ) {
        if (padre.classList.contains("sr-only")) return true;
        const { overflowX } = getComputedStyle(padre);
        if (padre === el) continue;
        if (
          (overflowX === "auto" || overflowX === "scroll") &&
          padre.scrollWidth > padre.clientWidth
        )
          return true;
        if (
          (overflowX === "hidden" || overflowX === "clip") &&
          padre.getBoundingClientRect().right <= ancho + 1
        )
          return true;
      }
      return false;
    };
    for (const el of Array.from(document.querySelectorAll("body *"))) {
      const caja = el.getBoundingClientRect();
      const estilo = getComputedStyle(el);
      if (
        caja.width === 0 ||
        caja.height === 0 ||
        estilo.visibility === "hidden" ||
        estilo.display === "none"
      )
        continue;
      if (caja.right > ancho + 1 && !inofensivo(el)) {
        const clases =
          typeof el.className === "string"
            ? el.className.trim().split(/\s+/).slice(0, 2).join(".")
            : "";
        ofensores.push(
          `${el.tagName.toLowerCase()}${clases ? "." + clases : ""} (derecha ${Math.round(caja.right)} > ${ancho})`,
        );
      }
    }
    return {
      ancho,
      anchoDeLaPagina: document.documentElement.scrollWidth,
      ofensores: ofensores.slice(0, 6),
    };
  });
}

test("capturas de todas las rutas en 375, 768 y 1280 px", async ({ page, request }) => {
  test.setTimeout(240_000);
  fs.mkdirSync(CARPETA, { recursive: true });
  const alumno = await prepararAlumno(page, request);
  const informe: Record<string, Desborde> = {};
  const fallos: string[] = [];

  /** Mide el desborde de la pantalla actual y lo anota en el informe. */
  const registrar = async (clave: string) => {
    const desborde = await medirDesborde(page);
    informe[clave] = desborde;
    if (desborde.anchoDeLaPagina > desborde.ancho || desborde.ofensores.length > 0) {
      fallos.push(
        `${clave}: la página mide ${desborde.anchoDeLaPagina}px de ${desborde.ancho}; ${desborde.ofensores.join("; ")}`,
      );
    }
  };

  for (const ancho of ANCHOS) {
    await page.setViewportSize({ width: ancho, height: ALTO_INICIAL });
    for (const [nombre, ruta] of rutasDeLaAplicacion(alumno)) {
      await page.goto(ruta);
      await expect(page.getByText(/Cargando|Preparando|Calculando|Buscando|Eligiendo/)).toHaveCount(
        0,
        { timeout: 30_000 },
      );
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(700); // deja terminar las animaciones de entrada
      await page.screenshot({ path: path.join(CARPETA, `${nombre}-${ancho}.png`), fullPage: true });

      await registrar(`${nombre}-${ancho}`);
    }

    // La corrección «Tras confirmar»: se responde la parada 1 desde la interfaz y se captura.
    await page.goto(`/sesion/${await nuevaSesionDeElena(request, alumno.estudiante)}`);
    await page.getByRole("radiogroup").first().getByRole("radio").nth(1).click();
    await page.getByRole("button", { name: "Responder" }).click();
    await expect(page.getByText(/Por qué|Para recordar|Explicación/i).first()).toBeVisible({
      timeout: 15_000,
    });
    await page.waitForTimeout(900);
    await page.screenshot({
      path: path.join(CARPETA, `sesion-feedback-${ancho}.png`),
      fullPage: true,
    });
    await registrar(`sesion-feedback-${ancho}`);
  }
  fs.writeFileSync(path.join(CARPETA, "desbordes.json"), JSON.stringify(informe, null, 2));
  expect(fallos, `Rutas con desborde horizontal:\n${fallos.join("\n")}`).toEqual([]);
});
