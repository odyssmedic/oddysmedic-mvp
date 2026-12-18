// Tarea 1B: el feedback es inmediato en TODAS las misiones, la edad se ve en todas las tarjetas y
// el retrato de un paciente es el mismo en todas las pantallas.
//
// La misión de Hugo está marcada «Al finalizar» en el Excel; antes de la Tarea 1B respondía solo
// «Respuesta registrada. Verás la corrección al terminar el caso.»
import { expect, test, type Page } from "@playwright/test";
import { abrirSesion, jugarMision, misionDelPaciente, nuevoAlumno } from "./apoyo";

/** El retrato (data URI) que se dibuja dentro de un bloque de la pantalla. */
async function retratoEn(page: Page, selector: string): Promise<string> {
  const src = await page.locator(`${selector} .portrait img`).first().getAttribute("src");
  if (!src) throw new Error(`No hay retrato dentro de «${selector}»`);
  return src;
}

test("misión «Al finalizar» en el Excel: la corrección llega al responder cada parada", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const hugo = await misionDelPaciente(request, estudiante, "Hugo");
  await page.goto(`/sesion/${await abrirSesion(request, estudiante, hugo.id)}`);

  await page.getByRole("radiogroup").first().getByRole("radio").nth(1).click();
  await page.getByRole("button", { name: "Responder" }).click();

  // Nada de «Verás la corrección al terminar»: acierto o error, y el porqué.
  await expect(page.getByText(/Verás la corrección/)).toHaveCount(0);
  await expect(page.getByText(/^(Correcto\.|No es la correcta)/)).toBeVisible();
  await expect(page.getByText("Explicación", { exact: true })).toBeVisible();
  await expect(page.getByText("Para recordar")).toBeVisible();
  // La opción correcta siempre trae su explicación; la elegida, si fue otra, también.
  await expect(page.locator(".correct-feedback")).toHaveCount(1);
  await expect(page.locator(".correct-feedback p")).not.toBeEmpty();
  if ((await page.locator(".wrong-feedback").count()) > 0) {
    await expect(page.locator(".wrong-feedback p")).not.toBeEmpty();
  }
  // Y se puede seguir a la parada 2 (la sesión sigue abierta).
  await expect(page.getByRole("button", { name: "Ir a la parada 2" })).toBeVisible();
});

test("Hugo es el mismo en la lista, la ficha, la sesión y el resultado, con su edad", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const hugo = await misionDelPaciente(request, estudiante, "Hugo");
  expect(hugo.paciente.edad, "Hugo debe traer su edad aunque su primera parada no la liste").toBe(
    48,
  );

  // Lista de misiones: «Hugo, 48 años» y su retrato.
  await page.goto("/explorar/MUN-MI/TER-ENDO");
  const tarjeta = page
    .locator("article")
    .filter({ has: page.getByRole("heading", { name: hugo.titulo_publico }) });
  await expect(tarjeta.getByText("Hugo, 48 años")).toBeVisible();
  const enLaLista = await tarjeta.locator(".portrait img").getAttribute("src");

  // Ficha de la misión.
  await page.goto(`/mision/${hugo.id}`);
  await expect(page.locator(".patient-name")).toHaveText("Hugo, 48 años");
  expect(await retratoEn(page, ".patient-card")).toBe(enLaLista);

  // Sesión.
  const sesionId = await jugarMision(request, estudiante, hugo.id, 0, 0);
  await page.goto(`/sesion/${sesionId}`);
  expect(await retratoEn(page, ".knowledge-head")).toBe(enLaLista);

  // Resultado (se termina la misión por la API).
  const terminada = await jugarMision(request, estudiante, hugo.id, 0);
  await page.goto(`/sesion/${terminada}/resultado`);
  expect(await retratoEn(page, ".case-stamp")).toBe(enLaLista);
  await expect(page.getByRole("heading", { name: /Terminaste la misión/ })).toBeVisible();

  // Inicio (misiones recientes) y progreso.
  await page.goto("/inicio");
  await expect(page.locator(".recent-meta").first()).toContainText("Hugo, 48 años");
  expect(await retratoEn(page, ".recent-case")).toBe(enLaLista);
});

test("Elena (68 años) es la misma señora en todas partes", async ({ page, request }) => {
  const estudiante = await nuevoAlumno(page, request);
  const elena = await misionDelPaciente(request, estudiante, "Elena");
  await jugarMision(request, estudiante, elena.id, 0);

  await page.goto("/explorar/MUN-MI/TER-ENDO");
  const tarjeta = page
    .locator("article")
    .filter({ has: page.getByRole("heading", { name: elena.titulo_publico }) });
  await expect(tarjeta.getByText("Elena, 68 años")).toBeVisible();
  const enLaLista = await tarjeta.locator(".portrait img").getAttribute("src");

  await page.goto("/inicio");
  expect(await retratoEn(page, ".recent-case")).toBe(enLaLista);
  await page.goto("/progreso");
  await expect(page.locator(".territory-stop.done .portrait img").first()).toHaveAttribute(
    "src",
    enLaLista ?? "",
  );
});

test("«Misiones completadas: N de M» cuenta misiones, las mismas que lista el territorio", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const elena = await misionDelPaciente(request, estudiante, "Elena");
  await jugarMision(request, estudiante, elena.id, 0);

  await page.goto("/explorar/MUN-MI/TER-ENDO");
  await expect(page.locator(".mission-list > li").first()).toBeVisible();
  const enLaLista = await page.locator(".mission-list > li").count();
  await page.goto("/inicio");
  await expect(page.getByText(`Misiones completadas: 1 de ${enLaLista}`)).toBeVisible();
  await page.goto("/progreso");
  await expect(page.getByText(`Misiones completadas: 1 de ${enLaLista}.`)).toBeVisible();
});
