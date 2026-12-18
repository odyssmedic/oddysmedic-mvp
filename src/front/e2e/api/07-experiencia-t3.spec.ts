// Tarea 3: diagnóstico de inicio, tutorial, continuaciones, refuerzo tipo examen y perla clínica.
//
// Requisito: la demo preparada (`scripts/preparar_demo.sh`): el banco de casos Y el banco de examen
// de ejemplo cargados. Cada prueba usa un alumno nuevo (no toca a Bruno ni al perfil «nuevo»).
import { expect, test, type Page } from "@playwright/test";
import {
  api,
  jugarMision,
  misiones,
  misionConRefuerzo,
  nuevoAlumno,
  type MisionDeLista,
} from "./apoyo";

type SiguienteCaso = {
  mision: { id: string; codigo: string; titulo_publico: string };
  regla: string;
  diagnostico?: { mision_actual: number; total: number };
};
/** Las continuaciones visibles del banco: no pueden ser la primera recomendación de nadie. */
const CONTINUACIONES = ["MIS-0020", "MIS-0021"];

async function responderConLaOpcion(page: Page, indice: number) {
  await page.getByRole("radiogroup").first().getByRole("radio").nth(indice).click();
  await page.getByRole("button", { name: "Responder" }).click();
}

test("el alumno nuevo ve «Conociendo tu nivel» y nunca empieza por una continuación", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  await page.goto("/inicio");

  await expect(page.getByText("Conociendo tu nivel · misión 1 de 5")).toBeVisible();
  // El lenguaje no es de examen.
  await expect(page.getByText(/evaluaci[oó]n|examen/i)).toHaveCount(0);

  // Las 5 primeras recomendaciones usan la regla de diagnóstico y ninguna es una continuación.
  for (let ronda = 1; ronda <= 5; ronda++) {
    const siguiente = await api<SiguienteCaso>(request, "GET", "/api/siguiente-caso", estudiante);
    expect(siguiente.regla).toBe("diagnostico");
    expect(siguiente.diagnostico).toEqual({ mision_actual: ronda, total: 5 });
    expect(CONTINUACIONES).not.toContain(siguiente.mision.codigo);
    await jugarMision(request, estudiante, siguiente.mision.id, 0);
  }
  // La sexta ya no es diagnóstico y el indicador desaparece del inicio.
  const sexta = await api<SiguienteCaso>(request, "GET", "/api/siguiente-caso", estudiante);
  expect(sexta.regla).not.toBe("diagnostico");
  expect(sexta.diagnostico).toBeUndefined();
  await page.goto("/inicio");
  await expect(page.getByText(/Conociendo tu nivel/)).toHaveCount(0);
});

test("explorar muestra «Continúa la historia» y sugiere la misión anterior, sin impedir entrar", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const lista = await misiones(request, estudiante);
  const continuacion = lista.find(({ codigo }) => codigo === CONTINUACIONES[0]);
  expect(continuacion?.continuacion?.anterior_titulo).toBeTruthy();

  await page.goto("/explorar/MUN-MI/TER-ENDO");
  const tarjeta = page.getByRole("article").filter({
    has: page.getByRole("heading", { name: continuacion!.titulo_publico, exact: true }),
  });
  await expect(tarjeta.getByText(/Continúa la historia de/)).toBeVisible();
  const sugerencia = tarjeta.getByRole("link", {
    name: `«${continuacion!.continuacion!.anterior_titulo}»`,
  });
  await expect(sugerencia).toBeVisible();
  // «Empezar misión» sigue disponible: no se impide el ingreso.
  await expect(tarjeta.getByRole("link", { name: "Empezar misión" })).toBeVisible();

  // El enlace lleva a la ficha de la misión anterior; la ficha de la continuación repite el aviso.
  await sugerencia.click();
  await expect(page).toHaveURL(new RegExp(`/mision/${continuacion!.continuacion!.anterior_id}$`));
  await page.goto(`/mision/${continuacion!.id}`);
  await expect(page.getByText(/Continúa la historia de/)).toBeVisible();
  await expect(page.getByText(/Te recomendamos empezar por/)).toBeVisible();

  // Tras completar la anterior, ya no se sugiere empezar por ella.
  await jugarMision(request, estudiante, continuacion!.continuacion!.anterior_id!, 0);
  await page.goto(`/mision/${continuacion!.id}`);
  await expect(page.getByText(/Continúa la historia de/)).toBeVisible();
  await expect(page.getByText(/Te recomendamos empezar por/)).toHaveCount(0);
});

test("el tutorial sale en la primera misión, se puede saltar y no vuelve", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  const primera = await api<SiguienteCaso>(request, "GET", "/api/siguiente-caso", estudiante);

  await page.goto(`/mision/${primera.mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page).toHaveURL(/\/sesion\/[0-9a-f-]+$/);
  const tutorial = page.getByRole("dialog", { name: "Tutorial de la primera misión" });
  await expect(tutorial).toBeVisible();
  await expect(tutorial.getByText(/Paso 1 de \d/)).toBeVisible();
  await tutorial.getByRole("button", { name: "Siguiente" }).click();
  await expect(tutorial.getByText(/Paso 2 de \d/)).toBeVisible();

  // Saltarlo lo apaga (en el servidor): recargar la misma sesión ya no lo muestra.
  await tutorial.getByRole("button", { name: "Saltar tutorial" }).click();
  await expect(tutorial).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Tutorial de la primera misión" })).toHaveCount(0);

  // Una segunda misión tampoco lo muestra.
  await jugarMision(request, estudiante, primera.mision.id, 0);
  const segunda = await api<SiguienteCaso>(request, "GET", "/api/siguiente-caso", estudiante);
  await page.goto(`/mision/${segunda.mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page).toHaveURL(/\/sesion\/[0-9a-f-]+$/);
  await expect(page.locator(".question-area")).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Tutorial de la primera misión" })).toHaveCount(0);
});

test("la perla «tras error» solo aparece después de responder; y el resultado trae la perla clínica", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  // El tutorial no es el tema de esta prueba: se apaga por la API.
  await api(request, "POST", "/api/tutorial/completar", estudiante);
  const lista = await misiones(request, estudiante);
  const elena = lista.find(({ codigo }) => codigo === "MIS-0001")!;

  await page.goto(`/mision/${elena.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page.locator(".question-area")).toBeVisible();
  // Antes de responder no hay perlas en pantalla.
  await expect(page.getByText("Perla clínica")).toHaveCount(0);
  // La opción 2 de la parada 1 tiene el error probable que dispara la perla automática.
  await responderConLaOpcion(page, 1);
  await expect(page.getByText("No es la correcta. Revisa por qué.")).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Perla clínica" })).toBeVisible();

  // El resultado de una misión con perla «Fin de misión» trae la tarjeta, con el aviso de borrador.
  const lucia = lista.find(({ codigo }) => codigo === "MIS-0004")!;
  const sesion = await jugarMision(request, estudiante, lucia.id, 0);
  await page.goto(`/sesion/${sesion}/resultado`);
  const perla = page.getByRole("region", { name: "Perla clínica" });
  await expect(perla).toBeVisible();
  await expect(perla.getByText("Contenido sin validación médica.")).toBeVisible();
});

test("al fallar se agrega un refuerzo tipo examen; al acertar todo no", async ({
  page,
  request,
}) => {
  const candidata = await misionConRefuerzo(request);
  const estudiante = await nuevoAlumno(page, request);
  await api(request, "POST", "/api/tutorial/completar", estudiante);
  const lista = await misiones(request, estudiante);
  const mision = lista.find(({ codigo }) => codigo === candidata.codigo)!;

  await page.goto(`/mision/${mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  const paradas = Number((await page.locator(".stop-count").textContent())?.match(/de (\d+)/)?.[1]);
  expect(paradas).toBeGreaterThan(0);

  for (let orden = 1; orden <= paradas; orden++) {
    await responderConLaOpcion(page, 1);
    await expect(page.locator(".result-line")).toBeVisible();
    if (orden < paradas)
      await page.getByRole("button", { name: `Ir a la parada ${orden + 1}` }).click();
  }
  // Tras la última parada del caso: no hay «Ver resultado», sino el refuerzo.
  await expect(page.getByRole("link", { name: "Ver resultado" })).toHaveCount(0);
  await page.getByRole("button", { name: "Ir al refuerzo" }).click();
  await expect(page.getByText("Refuerzo · una pregunta tipo examen")).toBeVisible();
  await expect(page.getByText(/^Refuerzo 1 de \d$/)).toBeVisible();
  // Sin paciente ni datos: el panel «Lo que sabes de…» no aparece.
  await expect(page.locator(".knowledge-panel")).toHaveCount(0);
  // Antes de responder no hay corrección ni perla.
  await expect(page.getByText("Explicación")).toHaveCount(0);
  await expect(page.getByRole("radiogroup").first().getByRole("radio")).toHaveCount(5); // 4 + «No sé»

  // Se responde cada pregunta de refuerzo; la última lleva al resultado.
  for (let n = 0; n < 2; n++) {
    await responderConLaOpcion(page, 0);
    await expect(page.locator(".result-line")).toBeVisible();
    await expect(page.getByText("Explicación")).toBeVisible();
    const verResultado = page.getByRole("link", { name: "Ver resultado" });
    if (await verResultado.isVisible()) {
      await verResultado.click();
      break;
    }
    await page.getByRole("button", { name: /Ir a la parada|Ir al refuerzo/ }).click();
  }
  await expect(page.getByRole("heading", { name: /Terminaste la misión/ })).toBeVisible();
  await expect(page.getByText(/Refuerzo: acertaste \d de \d preguntas? tipo examen/)).toBeVisible();

  // Quien acierta todo no recibe refuerzo: Elena (la primera opción es la correcta).
  const elena = lista.find(({ codigo }) => codigo === "MIS-0001")!;
  const sesion = await api<{ id: string; paradas: unknown[] }>(
    request,
    "POST",
    "/api/sesiones",
    estudiante,
    {
      mision_id: elena.id,
    },
  );
  let ultima: { sesion_finalizada: boolean; siguiente_orden?: number } | undefined;
  for (let orden = 1; orden <= sesion.paradas.length; orden++) {
    const parada = await api<{ opciones: Array<{ id: string }> }>(
      request,
      "GET",
      `/api/sesiones/${sesion.id}/paradas/${orden}`,
      estudiante,
    );
    ultima = await api(request, "POST", `/api/sesiones/${sesion.id}/intentos`, estudiante, {
      orden,
      tipo_respuesta: "Opción",
      opcion_id: parada.opciones[0].id,
      confianza: "Algo",
    });
  }
  expect(ultima).toMatchObject({ sesion_finalizada: true });
  expect(ultima?.siguiente_orden).toBeUndefined();
});
