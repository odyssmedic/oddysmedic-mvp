// Arranque en frío (plan gratis de Render): si el servidor está dormido, la pantalla lo avisa y
// reintenta sola hasta que responde.
import { expect, test } from "@playwright/test";
import { nuevoAlumno, URL_API } from "./apoyo";

test("con el servidor dormido avisa, reintenta solo y carga al despertar", async ({
  page,
  request,
}) => {
  await nuevoAlumno(page, request);
  // Las dos primeras comprobaciones de salud fallan, como con el servidor apagado.
  let intentos = 0;
  await page.route(`${URL_API}/api/salud`, (ruta) =>
    ++intentos <= 2 ? ruta.abort("connectionrefused") : ruta.continue(),
  );
  await page.goto("/inicio");
  const aviso = page.getByText("Despertando el servidor, esto puede tardar hasta un minuto…");
  await expect(aviso).toBeVisible();
  // Sin tocar nada: reintenta, desaparece el aviso y carga el inicio.
  await expect(page.getByText("Tu siguiente misión")).toBeVisible({ timeout: 20_000 });
  await expect(aviso).toHaveCount(0);
  expect(intentos).toBe(3);
});

test("con el servidor despierto no aparece el aviso", async ({ page, request }) => {
  await nuevoAlumno(page, request);
  await page.goto("/inicio");
  await expect(page.getByText("Tu siguiente misión")).toBeVisible();
  await expect(page.getByText(/Despertando el servidor/)).toHaveCount(0);
});
