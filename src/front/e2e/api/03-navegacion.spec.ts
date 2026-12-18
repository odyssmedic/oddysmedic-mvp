// Navegación sin recargas con el backend real.
import { expect, test } from "@playwright/test";
import { vigilarRecargas } from "../sinRecarga";
import { saltarBienvenida } from "./apoyo";

const PESTANAS: Array<[string, string]> = [
  ["Explorar", "/explorar"],
  ["Mi progreso", "/progreso"],
  ["Inicio", "/inicio"],
];

test("con backend, navegar por todas las secciones no recarga la página", async ({ page }) => {
  await page.goto("/");
  const detector = await vigilarRecargas(page);

  // La portada lleva a la pantalla de entrada; se entra como alumno nuevo.
  await page.getByRole("link", { name: "Empezar mi primera misión" }).click();
  await expect(page).toHaveURL("/entrar");
  await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
  // El alumno nuevo pasa antes por la bienvenida (D-48): se salta.
  await saltarBienvenida(page);
  await expect(page.getByText("Tu siguiente misión")).toBeVisible();
  const pestanas = page.getByRole("navigation", { name: "Navegación principal" });

  for (const [pestana, url] of PESTANAS) {
    await pestanas.getByRole("link", { name: pestana, exact: true }).click();
    await expect(page).toHaveURL(url);
    await detector.comprobar(`pestaña ${pestana}`);
  }

  await pestanas.getByRole("link", { name: "Explorar" }).click();
  await page.getByRole("button", { name: /Medicina Interna/ }).click();
  await page.getByRole("button", { name: /Endocrinología/ }).click();
  await expect(page.getByRole("heading", { name: "Misiones" })).toBeVisible();
  await page.getByRole("link", { name: "Empezar misión" }).first().click();
  await expect(page).toHaveURL(/\/mision\//);
  await page.getByRole("link", { name: "Volver al inicio" }).click();
  await expect(page).toHaveURL("/inicio");
  await detector.comprobar("explorar → misión → inicio");
});
