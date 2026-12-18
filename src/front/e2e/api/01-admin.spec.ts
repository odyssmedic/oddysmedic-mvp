// Flujo de administración contra el backend real (docker compose).
//
// Sube docs/banco.xlsx por la pantalla /admin/carga, lo valida y lo carga. Corre primero (los
// archivos se ejecutan en orden alfabético) para que el flujo del alumno tenga contenido.
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "@playwright/test";

const BANCO =
  process.env.E2E_BANCO ??
  path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../../docs/banco.xlsx");

test("administración: subir el banco, validarlo y cargarlo", async ({ page }) => {
  await page.goto("/admin/carga");
  await expect(page.getByRole("heading", { name: "Carga del banco de casos" })).toBeVisible();

  // Sin validar, no se puede cargar.
  const cargar = page.getByRole("button", { name: "Cargar a la base" });
  await expect(cargar).toBeDisabled();

  await page.locator('input[type="file"]').setInputFiles(BANCO);
  await expect(
    page.getByRole("region", { name: "Archivo y entorno" }).getByText("banco.xlsx"),
  ).toBeVisible();
  await page.getByRole("button", { name: "Validar" }).click();

  // El banco real no tiene bloqueos: el reporte solo trae avisos.
  await expect(page.getByText("Listo para cargar.")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByRole("table", { name: /Problemas y avisos/ })).toBeVisible();
  await expect(page.locator("tr.bloquea")).toHaveCount(0);

  // Filtro por regla.
  await page.getByLabel("Regla").selectOption("K28");
  await expect(page.getByText("Mostrando 15 de 116.")).toBeVisible();

  // Cargar pide confirmación.
  await expect(cargar).toBeEnabled();
  await cargar.click();
  const dialogo = page.getByRole("dialog", { name: "¿Cargar el banco?" });
  await expect(dialogo).toBeVisible();
  await dialogo.getByRole("button", { name: "Sí, cargar" }).click();

  await expect(page.getByText("Cargado en la base.")).toBeVisible({ timeout: 60_000 });
  const resultado = page.getByRole("region", { name: "Resultado" });
  await expect(resultado.getByRole("rowheader", { name: "Misiones", exact: true })).toBeVisible();

  // La ejecución aparece en el historial.
  const historial = page.getByRole("region", { name: "Historial de cargas" });
  await expect(historial.getByText("Cargado en la base").first()).toBeVisible();
});
