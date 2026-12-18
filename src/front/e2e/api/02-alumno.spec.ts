// Flujo del alumno contra el backend real: inicio → misión → 3 paradas → resultado →
// siguiente caso. Cada prueba usa un navegador nuevo, así que es un alumno nuevo.
import { expect, test, type Page } from "@playwright/test";
import { vigilarRecargas } from "../sinRecarga";
import { nuevoAlumno } from "./apoyo";

// El caso de Elena: 3 paradas y corrección «Tras confirmar». La primera opción es la correcta.
const MISION = "Consulta por cansancio";

async function responderConLaPrimeraOpcion(page: Page) {
  await page.getByRole("radiogroup").first().getByRole("radio").first().click();
  await page.getByRole("button", { name: "Responder" }).click();
}

test("alumno: inicio, misión, tres paradas, resultado y siguiente caso", async ({
  page,
  request,
}) => {
  // Un alumno nuevo solo para esta prueba (el perfil «nuevo» de la demo se comparte).
  await nuevoAlumno(page, request);
  await page.goto("/inicio");

  // Inicio: el motor ya recomienda un caso.
  await expect(page.getByText("Tu siguiente misión")).toBeVisible();
  await expect(page.getByText(/Lo elegimos porque/)).toBeVisible();

  // Explorar hasta la misión.
  await page
    .getByRole("navigation", { name: "Navegación principal" })
    .getByRole("link", { name: "Explorar" })
    .click();
  await page.getByRole("button", { name: /Medicina Interna/ }).click();
  await page.getByRole("button", { name: /Endocrinología/ }).click();
  await page
    .getByRole("article")
    .filter({ has: page.getByRole("heading", { name: MISION }) })
    .getByRole("link", { name: "Empezar misión" })
    .click();
  await expect(page.getByRole("heading", { name: MISION })).toBeVisible();
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page).toHaveURL(/\/sesion\/[0-9a-f-]+$/);

  // Parada 1: la variante la eligió el motor y la corrección llega al responder.
  await expect(page.getByText(/Para ti elegimos (la versión|una versión)/)).toBeVisible();
  await expect(page.getByRole("tab", { name: /Laboratorio/ })).toBeVisible();
  await responderConLaPrimeraOpcion(page);
  await expect(page.getByText("Correcto.")).toBeVisible();
  await expect(page.getByText("Para recordar")).toBeVisible();

  // Recargar a mitad del caso retoma el caso donde iba: la parada 1 ya está respondida, así
  // que abre en la 2 (el plan y el avance viven en el servidor, no en el navegador).
  await page.reload();
  await expect(page.getByText("Parada 2 de 3")).toBeVisible();
  await expect(page.getByRole("button", { name: "Responder" })).toBeVisible();
  const detector = await vigilarRecargas(page);

  await responderConLaPrimeraOpcion(page);
  await page.getByRole("button", { name: "Ir a la parada 3" }).click();
  await responderConLaPrimeraOpcion(page);
  await detector.comprobar("tres paradas");

  // Resultado.
  await page.getByRole("link", { name: "Ver resultado" }).click();
  await expect(page.getByRole("heading", { name: /Terminaste la misión/ })).toBeVisible();
  await expect(page.getByText("Acertaste 3 de 3 decisiones.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Tus competencias" })).toBeVisible();

  // Calificación del caso (feedback_sesion).
  await page.getByRole("radio", { name: /5 de 5/ }).click();
  await page.getByLabel("Comentario (opcional)").fill("Prueba e2e");
  await page.getByRole("button", { name: "Enviar calificación" }).click();
  await expect(page.getByText(/Calificaste la misión con 5 de 5/)).toBeVisible();

  // Siguiente caso, recomendado por el motor.
  await expect(page.getByText(/Te lo sugerimos porque/)).toBeVisible();
  await page.getByRole("link", { name: "Empezar siguiente misión" }).click();
  await expect(page).toHaveURL(/\/mision\//);
  await expect(page.getByRole("button", { name: "Empezar misión" })).toBeVisible();
  await detector.comprobar("resultado → siguiente caso");

  // El progreso refleja lo jugado.
  await page
    .getByRole("navigation", { name: "Navegación principal" })
    .getByRole("link", { name: "Mi progreso" })
    .click();
  await expect(page.getByText(/Misiones completadas: 1 de 27/)).toBeVisible();
  await detector.comprobar("siguiente caso → progreso");
});
