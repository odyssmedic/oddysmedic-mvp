// Tarea 2: la entrada por perfiles de la demo, las misiones visibles y el reinicio del perfil nuevo.
//
// Requisito: la demo debe estar preparada (`scripts/preparar_demo.sh`): Bruno tiene que existir.
// Estas pruebas NO reinician a Bruno; la de reiniciar usa el perfil «nuevo».
import { expect, test } from "@playwright/test";
import { saltarBienvenida, URL_API } from "./apoyo";

/** Los códigos de las misiones que no tienen ninguna casilla con 2+ variantes (no se ofrecen). */
const MISIONES_OCULTAS = [
  "MIS-0002",
  "MIS-0007",
  "MIS-0008",
  "MIS-0009",
  "MIS-0023",
  "MIS-0026",
  "MIS-0028",
];

test("sin perfil, las pantallas del alumno llevan a la entrada", async ({ page }) => {
  await page.goto("/inicio");
  await expect(page).toHaveURL("/entrar");
  await expect(page.getByRole("heading", { name: "¿Con quién quieres entrar?" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Entrar como Bruno" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Empezar como alumno nuevo" })).toBeVisible();
});

test("entrar como Bruno: historia, siguiente misión de refuerzo y misiones recientes", async ({
  page,
}) => {
  await page.goto("/entrar");
  const bruno = page.getByRole("button", { name: "Entrar como Bruno" });
  await expect(bruno, "Bruno no está sembrado: corre scripts/preparar_demo.sh").toBeEnabled();
  await bruno.click();
  await expect(page).toHaveURL("/inicio");

  await expect(page.getByRole("heading", { name: "Hola, Bruno" })).toBeVisible();
  // Su siguiente misión es un refuerzo por un error repetido (regla 1).
  await expect(page.getByText("Tu siguiente misión")).toBeVisible();
  await expect(page.getByText(/repetiste el error/)).toBeVisible();
  // Tiene misiones recientes y no se le ofrece reiniciar su perfil.
  await expect(page.locator(".recent-case").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Reiniciar este perfil" })).toHaveCount(0);

  // Su progreso: ~14 misiones completadas.
  await page.goto("/progreso");
  await expect(page.getByText(/Misiones completadas: 1[2-5] de/).first()).toBeVisible();
});

test("entrar como nuevo y reiniciar este perfil deja el progreso en cero", async ({
  page,
  request,
}) => {
  await page.goto("/entrar");
  await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
  await saltarBienvenida(page);
  await expect(page.getByRole("heading", { name: "Hola, Alumno nuevo" })).toBeVisible();

  // Se juega una parada por la API con el mismo estudiante para dejar progreso.
  const id = await page.evaluate(() => localStorage.getItem("oddys-estudiante-id"));
  const cabecera = { "X-Estudiante-Id": id ?? "" };
  const siguiente = await (
    await request.get(`${URL_API}/api/siguiente-caso`, { headers: cabecera })
  ).json();
  const sesion = await (
    await request.post(`${URL_API}/api/sesiones`, {
      headers: cabecera,
      data: { mision_id: siguiente.mision.id },
    })
  ).json();
  const parada = await (
    await request.get(`${URL_API}/api/sesiones/${sesion.id}/paradas/1`, { headers: cabecera })
  ).json();
  await request.post(`${URL_API}/api/sesiones/${sesion.id}/intentos`, {
    headers: cabecera,
    data: {
      orden: 1,
      tipo_respuesta: "Opción",
      opcion_id: parada.opciones[0].id,
      confianza: "Algo",
    },
  });
  const antes = await (await request.get(`${URL_API}/api/progreso`, { headers: cabecera })).json();
  expect(antes.historial.length).toBeGreaterThan(0);

  // Reiniciar este perfil, sin recargar la página.
  await page.reload();
  await page.getByRole("button", { name: "Reiniciar este perfil" }).click();
  // Reiniciar el perfil también reactiva la bienvenida (D-48).
  await expect(page).toHaveURL("/bienvenida");
  await saltarBienvenida(page);
  await expect(page.getByText("Aquí verás las misiones que vayas terminando.")).toBeVisible();
  const despues = await (
    await request.get(`${URL_API}/api/progreso`, { headers: cabecera })
  ).json();
  expect(despues.historial).toHaveLength(0);
  expect(despues.competencias.every((c: { respuestas: number }) => c.respuestas === 0)).toBe(true);
});

test("ninguna misión oculta aparece ni se recomienda", async ({ page, request }) => {
  await page.goto("/entrar");
  await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
  // Se espera a haber entrado: solo entonces el id del estudiante ya está guardado.
  await saltarBienvenida(page);
  const id = await page.evaluate(() => localStorage.getItem("oddys-estudiante-id"));
  const cabecera = { "X-Estudiante-Id": id ?? "" };

  // Explorar: 27 misiones, ninguna oculta.
  await page.goto("/explorar/MUN-MI/TER-ENDO");
  await expect(page.locator(".mission-list > li").first()).toBeVisible();
  expect(await page.locator(".mission-list > li").count()).toBe(27);
  const lista = await (
    await request.get(`${URL_API}/api/territorios/TER-ENDO/misiones`, { headers: cabecera })
  ).json();
  const codigos: string[] = lista.misiones.map((m: { codigo: string }) => m.codigo);
  for (const oculta of MISIONES_OCULTAS) expect(codigos).not.toContain(oculta);

  // La recomendación nunca es una oculta, y el total «N de M» coincide con la lista.
  const siguiente = await (
    await request.get(`${URL_API}/api/siguiente-caso`, { headers: cabecera })
  ).json();
  expect(MISIONES_OCULTAS).not.toContain(siguiente.mision.codigo);
  await page.goto("/inicio");
  await expect(page.getByText(/Misiones completadas: \d+ de 27/)).toBeVisible();
});
