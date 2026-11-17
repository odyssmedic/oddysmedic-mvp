// Prueba de navegación sin recargas (Etapa 1).
//
// Recorre TODAS las rutas del front como lo haría un alumno, haciendo clic en los enlaces reales, y
// falla si en algún paso el navegador vuelve a cargar el documento. Usa los datos de demostración, así
// que no necesita backend.
import { expect, test, type Page } from "@playwright/test";
import { vigilarRecargas } from "../sinRecarga";

/** Responde la parada actual con su primera opción. */
async function responderParada(page: Page) {
  await page.getByRole("radio").first().click();
  await page.getByRole("button", { name: "Responder" }).click();
}

test("navegar por todas las rutas no recarga la página", async ({ page }) => {
  await page.goto("/");
  const detector = await vigilarRecargas(page);

  // Portada → inicio del alumno.
  await page.getByRole("link", { name: "Empezar mi primer caso" }).click();
  await expect(page).toHaveURL("/inicio");
  await expect(page.getByRole("heading", { name: "Hola, Bruno" })).toBeVisible();
  await detector.comprobar("portada → /inicio");

  // Pestañas de la barra superior.
  const pestanas = page.getByRole("navigation", { name: "Navegación principal" });
  await pestanas.getByRole("link", { name: "Explorar" }).click();
  await expect(page).toHaveURL("/explorar");
  await detector.comprobar("pestaña Explorar");

  // Explorar en tres niveles: mundo → territorio → misiones. Las islas navegan por código.
  await page.getByRole("button", { name: /Medicina Interna/ }).click();
  await expect(page).toHaveURL("/explorar/medicina-interna");
  await detector.comprobar("isla Medicina Interna");

  await page.getByRole("button", { name: /Endocrinología/ }).click();
  await expect(page).toHaveURL("/explorar/medicina-interna/endocrinologia");
  await expect(page.getByRole("heading", { name: "Misiones" })).toBeVisible();
  await detector.comprobar("isla Endocrinología");

  // Migas: botón de volver y enlace al primer nivel.
  await page.getByRole("link", { name: "Volver a Medicina Interna" }).click();
  await expect(page).toHaveURL("/explorar/medicina-interna");
  await detector.comprobar("migas: volver");

  await page
    .getByRole("navigation", { name: "Ruta de navegación" })
    .getByRole("link", { name: "Mundos" })
    .click();
  await expect(page).toHaveURL("/explorar");
  await detector.comprobar("migas: Mundos");

  await pestanas.getByRole("link", { name: "Mi progreso" }).click();
  await expect(page).toHaveURL("/progreso");
  await expect(page.getByRole("heading", { name: "Tu progreso" })).toBeVisible();
  await detector.comprobar("pestaña Mi progreso");

  // El chip del territorio en la barra superior.
  await page.getByRole("banner").getByRole("link", { name: "Endocrinología" }).click();
  await expect(page).toHaveURL("/explorar/medicina-interna/endocrinologia");
  await detector.comprobar("chip del territorio");

  await pestanas.getByRole("link", { name: "Inicio", exact: true }).click();
  await expect(page).toHaveURL("/inicio");
  await detector.comprobar("pestaña Inicio");

  // El caso completo: ficha → tres paradas → resultado.
  await page.getByRole("link", { name: "Empezar caso" }).click();
  await expect(page).toHaveURL("/caso/elena");
  await detector.comprobar("/inicio → ficha del caso");

  await page.getByRole("link", { name: "Empezar caso" }).click();
  await expect(page).toHaveURL("/caso/elena/jugar");
  await detector.comprobar("ficha → jugar");

  await responderParada(page);
  await page.getByRole("button", { name: "Ir a la parada 2" }).click();
  await responderParada(page);
  await page.getByRole("button", { name: "Ir a la parada 3" }).click();
  await responderParada(page);
  await detector.comprobar("tres paradas respondidas");

  await page.getByRole("link", { name: "Ver resultado" }).click();
  await expect(page).toHaveURL("/caso/elena/resultado");
  await expect(page.getByRole("heading", { name: /Terminaste el caso/ })).toBeVisible();
  await detector.comprobar("jugar → resultado");

  await page.getByRole("link", { name: "Volver al inicio" }).click();
  await expect(page).toHaveURL("/inicio");
  await detector.comprobar("resultado → /inicio");

  // Menú de la cuenta: «Reiniciar demo» antes recargaba con window.location.reload().
  await page.getByRole("button", { name: /Bruno/ }).click();
  await page.getByRole("button", { name: "Reiniciar demo" }).click();
  await expect(page.getByRole("link", { name: "Empezar caso" })).toBeVisible();
  await detector.comprobar("Reiniciar demo");

  // Redirección: sin un caso terminado, /resultado debe llevar a la ficha sin recargar.
  // «Atrás» del navegador vuelve a la ruta del resultado, que ya no tiene respuestas.
  await page.goBack();
  await expect(page).toHaveURL("/caso/elena");
  await detector.comprobar("redirección desde /resultado sin caso terminado");

  await page.getByRole("link", { name: "Volver al inicio" }).click();
  await page.getByRole("button", { name: /Bruno/ }).click();
  await page.getByRole("link", { name: "Salir" }).click();
  await expect(page).toHaveURL("/");
  await detector.comprobar("Salir → portada");
});

test("el detector sí falla cuando hay una recarga de verdad", async ({ page }) => {
  // Control negativo: demuestra que la prueba anterior no pasa «por casualidad».
  await page.goto("/inicio");
  const detector = await vigilarRecargas(page);
  await detector.comprobar("recién cargada");

  await page.reload();

  await expect(detector.comprobar("tras recargar")).rejects.toThrow(/se recargó/);
});
