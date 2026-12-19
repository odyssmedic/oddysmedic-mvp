// Pulido de resultado y progreso: línea de tiempo de paradas, frase de tiempo, mapa, decisiones, competencias y errores.
//
// Requisito: la demo preparada (Bruno sembrado). Los casos de «resultado» usan alumnos nuevos.
import { expect, test } from "@playwright/test";
import { api, jugarMision, misionConRefuerzo, misiones, nuevoAlumno } from "./apoyo";

test("resultado: frase de tiempo, línea de tiempo de paradas con explicación plegada y tarjeta de refuerzo", async ({
  page,
  request,
}) => {
  const candidata = await misionConRefuerzo(request);
  const estudiante = await nuevoAlumno(page, request);
  const mision = (await misiones(request, estudiante)).find(
    ({ codigo }) => codigo === candidata.codigo,
  )!;
  // Responder siempre con la opción 2 deja errores y abre el refuerzo.
  const sesion = await jugarMision(request, estudiante, mision.id, 1);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`/sesion/${sesion}/resultado`);

  // Tiempo: una frase, sin gráfico de barras.
  const tiempo = page.locator(".result-time");
  await expect(tiempo).toContainText(/(más rápido|más lento|dentro) de lo esperado \(≈ /);
  await expect(page.locator(".time-bars")).toHaveCount(0);
  // Con tiempos reales (una sesión jugada por la API dura ~0 s) se nombra la parada más lenta.
  if (!(await tiempo.locator(".time-total strong").innerText()).startsWith("0 s")) {
    await expect(tiempo.getByText(/Donde más te detuviste:/)).toBeVisible();
  }

  // Línea de tiempo: una tarjeta por parada, con su respuesta y la explicación cerrada.
  const tarjetas = page.locator(".stop-card");
  expect(await tarjetas.count()).toBeGreaterThanOrEqual(4);
  const primera = tarjetas.first();
  await expect(primera.getByText("Tu respuesta")).toBeVisible();
  await expect(primera.locator(".stop-card-explanation")).toHaveCount(0);
  await primera.getByRole("button", { name: "Ver explicación" }).click();
  await expect(primera.locator(".stop-card-explanation")).toBeVisible();
  // Una parada con error muestra la correcta.
  await expect(page.locator(".stop-card.wrong").first().getByText("Correcta")).toBeVisible();
  // El refuerzo tiene su propia tarjeta, con etiqueta y enunciado en texto normal.
  const refuerzo = page.locator(".stop-card.exam");
  await expect(refuerzo.getByText("Tipo examen")).toBeVisible();
  const peso = await refuerzo
    .locator(".stop-card-question")
    .evaluate((e) => getComputedStyle(e).fontWeight);
  expect(Number(peso)).toBeLessThanOrEqual(400);
});

test("resultado: la ruta va centrada y «Tu siguiente misión» queda fija al hacer scroll", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const mision = (await misiones(request, estudiante))[0];
  const sesion = await jugarMision(request, estudiante, mision.id, 1);
  await page.setViewportSize({ width: 1280, height: 700 });
  await page.goto(`/sesion/${sesion}/resultado`);

  const ruta = (await page.locator(".completed-route").boundingBox())!;
  const principal = (await page.locator(".result-main").boundingBox())!;
  const centroDeRuta = ruta.x + ruta.width / 2;
  expect(Math.abs(centroDeRuta - (principal.x + principal.width / 2))).toBeLessThan(4);

  const aside = page.locator(".next-case-result");
  await expect(aside).toBeVisible();
  const antes = (await aside.boundingBox())!;
  await page.mouse.wheel(0, 900);
  await expect
    .poll(async () => {
      const caja = (await aside.boundingBox())!;
      return caja.y >= 0 && caja.y < 200 && (await page.evaluate(() => window.scrollY)) > 300;
    })
    .toBe(true);
  expect(antes.y).toBeGreaterThan(200);
});

test("progreso: nodos «Por descubrir» del mismo tamaño, con silueta; solo el siguiente pulsa", async ({
  page,
  request,
}) => {
  // Un alumno con una misión hecha: tiene un nodo hecho, el siguiente y varios por descubrir.
  const estudiante = await nuevoAlumno(page, request);
  await jugarMision(request, estudiante, (await misiones(request, estudiante))[0].id, 0);
  await page.goto("/progreso");
  await expect(page.locator(".territory-stop.pending .territory-dot").first()).toBeVisible();

  const medida = async (selector: string) => (await page.locator(selector).first().boundingBox())!;
  const hecho = await medida(".territory-stop.done .territory-dot");
  const pendiente = await medida(".territory-stop.pending .territory-dot");
  expect(Math.abs(hecho.width - pendiente.width)).toBeLessThan(1);
  await expect(page.locator(".territory-stop.pending .silueta-paciente b").first()).toHaveText("?");

  const animacion = (selector: string) =>
    page.evaluate(
      (s) => getComputedStyle(document.querySelector(s)!, "::before").animationName,
      selector,
    );
  expect(await animacion(".territory-stop.current .territory-dot")).toBe("nodo-pulso");
  expect(await animacion(".territory-stop.pending .territory-dot")).toBe("none");
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await animacion(".territory-stop.current .territory-dot")).toBe("none");
});

test("progreso: decisiones con fecha, últimas 5 y «Ver todas»; errores 5 y «Ver más»; competencias por estado", async ({
  page,
}) => {
  await page.goto("/entrar");
  await page.getByRole("button", { name: "Entrar como Bruno" }).click();
  await expect(page).toHaveURL("/inicio");
  await page.goto("/progreso");

  // Decisiones del sistema.
  const decisiones = page.locator(".system-timeline > li");
  await expect(decisiones).toHaveCount(5);
  await expect(page.locator(".system-timeline time").first()).toContainText(
    /\d{1,2} \w+,? \d{2}:\d{2}/,
  );
  await expect(decisiones.first().locator(".chance-chip")).toContainText("P ");
  await page.getByRole("button", { name: /^Ver todas/ }).click();
  expect(await decisiones.count()).toBeGreaterThan(5);

  // Errores.
  const errores = page.locator(".error-list > li");
  await expect(errores).toHaveCount(5);
  await page.getByRole("button", { name: /^Ver más/ }).click();
  expect(await errores.count()).toBeGreaterThan(5);

  // Competencias: tarjetas agrupadas por estado, en este orden y con menor nivel primero.
  const grupos = await page.locator(".competency-group > h3").allInnerTexts();
  const nombres = grupos.map((t) => t.replace(/\s*\d+$/, "").trim());
  expect(nombres.indexOf("Refuerzo sugerido")).toBe(0);
  expect(nombres.at(-1)).toBe("Sin evidencia suficiente");
  const niveles = await page
    .locator('.competency-group[aria-label="Refuerzo sugerido"] .ring-small strong')
    .allInnerTexts();
  const numeros = niveles.map(Number);
  expect(numeros).toEqual([...numeros].sort((a, b) => a - b));
  await expect(page.locator(".progress-table")).toHaveCount(0);
});
