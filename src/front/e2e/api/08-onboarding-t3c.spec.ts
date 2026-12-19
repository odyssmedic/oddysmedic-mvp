// Tarea 3C: bienvenida, tutorial que bloquea, origen del refuerzo y reduced-motion.
//
// Requisito: la demo preparada (`scripts/preparar_demo.sh`), con el banco de casos y el de examen.
import { expect, test, type Page } from "@playwright/test";
import { api, jugarMision, misionConRefuerzo, misiones, nuevoAlumno } from "./apoyo";

type SiguienteCaso = { mision: { id: string } };

/** Abre la primera misión que el motor recomienda y entra a su sesión (el tutorial queda pendiente). */
async function abrirPrimeraMision(
  page: Page,
  estudiante: string,
  request: Parameters<typeof api>[0],
) {
  const primera = await api<SiguienteCaso>(request, "GET", "/api/siguiente-caso", estudiante);
  await page.goto(`/mision/${primera.mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  await expect(page).toHaveURL(/\/sesion\/[0-9a-f-]+$/);
}

test("la bienvenida aparece una sola vez, se puede saltar y no dice «examen» ni «evaluación»", async ({
  page,
  request,
}) => {
  await nuevoAlumno(page, request, { bienvenida: true });
  await page.goto("/inicio");
  await expect(page).toHaveURL("/bienvenida");

  // Tres pantallas; ninguna usa el vocabulario de una prueba.
  const titulos: string[] = [];
  for (let n = 0; n < 3; n++) {
    titulos.push((await page.getByRole("heading", { level: 1 }).textContent()) ?? "");
    expect(await page.locator("main").innerText()).not.toMatch(/evaluaci[oó]n|examen/i);
    if (n < 2) await page.getByRole("button", { name: "Siguiente" }).click();
  }
  expect(new Set(titulos).size).toBe(3);
  await page.getByRole("button", { name: "Empezar" }).click();
  await expect(page).toHaveURL("/inicio");
  await expect(page.getByText("Tu siguiente misión")).toBeVisible();

  // No vuelve: ni al recargar ni al entrar a mano a /bienvenida.
  await page.reload();
  await expect(page).toHaveURL("/inicio");
  await page.goto("/bienvenida");
  await expect(page).toHaveURL("/inicio");
});

test("«Saltar» también la apaga; Bruno no la ve; «Reiniciar este perfil» la reactiva", async ({
  page,
}) => {
  // Alumno nuevo de la demo: la bienvenida se salta desde la primera pantalla.
  await page.goto("/entrar");
  await page.getByRole("button", { name: "Empezar como alumno nuevo" }).click();
  await expect(page).toHaveURL(/\/(bienvenida|inicio)$/);
  if (page.url().endsWith("/bienvenida")) {
    await page.getByRole("button", { name: "Saltar" }).click();
  }
  await expect(page).toHaveURL("/inicio");

  // Reiniciar el perfil la vuelve a mostrar.
  await page.getByRole("button", { name: "Reiniciar este perfil" }).click();
  await expect(page).toHaveURL("/bienvenida");
  await page.getByRole("button", { name: "Saltar" }).click();
  await expect(page).toHaveURL("/inicio");

  // Bruno entra directo al inicio.
  await page.goto("/entrar");
  await page.getByRole("button", { name: "Entrar como Bruno" }).click();
  await expect(page).toHaveURL("/inicio");
  await expect(page.getByRole("heading", { name: "Hola, Bruno" })).toBeVisible();
});

test("durante el tutorial no se puede responder; «Saltar tutorial» lo desbloquea", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  await abrirPrimeraMision(page, estudiante, request);
  const tutorial = page.getByRole("dialog", { name: /La historia del paciente/ });
  await expect(tutorial).toBeVisible();

  // Toda la aplicación queda inerte y el resto de la pantalla, oscurecido por el halo.
  await expect(page.locator("#root")).toHaveAttribute("inert", "");
  await expect(page.locator(".tutorial-halo")).toBeVisible();

  // Ni el clic ni el teclado llegan a las opciones.
  const opcion = page.getByRole("radiogroup").first().getByRole("radio").first();
  await opcion.click({ force: true });
  await page.keyboard.press("1");
  await expect(opcion).toHaveAttribute("aria-checked", "false");
  await expect(page.getByRole("button", { name: "Responder" })).toBeDisabled();

  await tutorial.getByRole("button", { name: "Saltar tutorial" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.locator("#root")).not.toHaveAttribute("inert", "");
  await opcion.click();
  await expect(opcion).toHaveAttribute("aria-checked", "true");
  await expect(page.getByRole("button", { name: "Responder" })).toBeEnabled();
});

for (const ancho of [1280, 375]) {
  test(`el tutorial recorre sus pasos con halo, sin tapar lo señalado, y el último lleva a la misión (${ancho} px)`, async ({
    page,
    request,
  }) => {
    await page.setViewportSize({ width: ancho, height: ancho === 375 ? 667 : 900 });
    const estudiante = await nuevoAlumno(page, request, { tutorial: true });
    await abrirPrimeraMision(page, estudiante, request);
    const tarjeta = page.getByRole("dialog");
    await expect(tarjeta).toBeVisible();

    let pasosConHalo = 0;
    for (let paso = 0; paso < 10; paso++) {
      const textoDelPaso = (await tarjeta.locator(".tutorial-count").textContent()) ?? "";
      const [, actual, total] = textoDelPaso.match(/Paso (\d+) de (\d+)/) ?? [];
      const halo = page.locator(".tutorial-halo");
      if (await halo.count()) {
        pasosConHalo++;
        // La tarjeta nunca se superpone al elemento señalado (el halo lo rodea). El scroll hacia el
        // elemento es suave: se espera a que termine antes de medir.
        const ventana = page.viewportSize()!;
        await expect
          .poll(
            async () => {
              const h = (await halo.boundingBox())!;
              const t = (await tarjeta.boundingBox())!;
              const seTocan =
                t.x < h.x + h.width &&
                t.x + t.width > h.x &&
                t.y < h.y + h.height &&
                t.y + t.height > h.y;
              const dentro = h.y >= 0 && h.y + h.height <= ventana.height;
              return !seTocan && dentro;
            },
            {
              message: `paso ${actual}: la tarjeta tapa el elemento señalado o este queda fuera de la ventana`,
              timeout: 4000,
            },
          )
          .toBe(true);
      } else {
        await expect(page.locator(".tutorial-velo")).toBeVisible();
      }
      if (actual === total) break;
      await tarjeta.getByRole("button", { name: "Siguiente" }).click();
    }
    expect(pasosConHalo).toBeGreaterThanOrEqual(3);

    // Paso de refuerzo y paso final.
    await expect(tarjeta.getByText("¡Ahora te toca a ti!")).toBeVisible();
    await expect(tarjeta.getByText("Prueba completando este caso.")).toBeVisible();
    await tarjeta.getByRole("button", { name: "Empezar" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    // La misión queda activa: se puede elegir una opción.
    const opcion = page.getByRole("radiogroup").first().getByRole("radio").first();
    await opcion.click();
    await expect(opcion).toHaveAttribute("aria-checked", "true");
  });
}

test("el paso del refuerzo anuncia la pregunta tipo examen", async ({ page, request }) => {
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  await abrirPrimeraMision(page, estudiante, request);
  const tarjeta = page.getByRole("dialog");
  for (let n = 0; n < 8; n++) {
    if (await tarjeta.getByText(/pregunta tipo examen/).isVisible()) break;
    await tarjeta.getByRole("button", { name: "Siguiente" }).click();
  }
  await expect(
    tarjeta.getByText(
      "Si te equivocas, al final puede aparecer una pregunta tipo examen. Te diremos de dónde viene.",
    ),
  ).toBeVisible();
});

test("el halo pulsa 3 veces y luego queda fijo; con reduced-motion queda fijo sin pulso", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  const animacionDelHalo = () =>
    page.evaluate(() => {
      const pulso = document.querySelector(".tutorial-halo-pulso");
      const estilo = pulso ? getComputedStyle(pulso) : null;
      return estilo
        ? { nombre: estilo.animationName, veces: estilo.animationIterationCount }
        : null;
    });

  await abrirPrimeraMision(page, estudiante, request);
  await expect(page.locator(".tutorial-halo")).toBeVisible();
  expect(await animacionDelHalo()).toEqual({ nombre: "halo-pulso", veces: "3" });

  // Con reduced-motion: halo fijo, sin pulso.
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await animacionDelHalo()).toEqual({ nombre: "none", veces: "1" });
  await expect(page.locator(".tutorial-halo")).toBeVisible();
});

test("el refuerzo muestra su origen y se explica una sola vez", async ({ page, request }) => {
  const candidata = await misionConRefuerzo(request);
  const estudiante = await nuevoAlumno(page, request);
  const mision = (await misiones(request, estudiante)).find(
    ({ codigo }) => codigo === candidata.codigo,
  )!;
  await page.goto(`/mision/${mision.id}`);
  await page.getByRole("button", { name: "Empezar misión" }).click();
  const paradas = Number((await page.locator(".stop-count").textContent())?.match(/de (\d+)/)?.[1]);
  for (let orden = 1; orden <= paradas; orden++) {
    await page.getByRole("radiogroup").first().getByRole("radio").nth(1).click();
    await page.getByRole("button", { name: "Responder" }).click();
    await expect(page.locator(".result-line")).toBeVisible();
    if (orden < paradas)
      await page.getByRole("button", { name: `Ir a la parada ${orden + 1}` }).click();
  }
  await page.getByRole("button", { name: "Ir al refuerzo" }).click();

  // Antes de la pregunta, una pantalla intermedia anuncia el refuerzo; la primera vez explica qué es y
  // dice de dónde viene la pregunta (es de ejemplo: «Práctica basada en el caso de <paciente>»).
  const modal = page.getByRole("dialog", { name: "Pregunta de refuerzo" });
  await expect(modal).toBeVisible();
  await expect(modal).toContainText("No forma parte del caso");
  await expect(modal).toContainText("Práctica basada en el caso de");
  // Mientras está abierta no se puede responder (la aplicación queda inerte).
  await expect(page.locator("#root")).toHaveAttribute("inert", "");
  await modal.getByRole("button", { name: "Ver la pregunta" }).click();
  await expect(modal).toHaveCount(0);
  await expect(page.locator(".refuerzo-origen")).toContainText("Práctica basada en el caso de");
  // Se guardó en el estudiante: tras recargar el modal vuelve a anunciar el refuerzo, pero ya sin la explicación.
  await page.reload();
  await expect(modal).toBeVisible();
  await expect(modal).not.toContainText("No forma parte del caso");
  await modal.getByRole("button", { name: "Ver la pregunta" }).click();
  await expect(page.locator(".refuerzo-origen")).toBeVisible();
});

test("al pasar de un paso a otro el foco y la tarjeta se deslizan (y con reduced-motion, no)", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request, { tutorial: true });
  await abrirPrimeraMision(page, estudiante, request);
  const tarjeta = page.getByRole("dialog");
  await expect(tarjeta).toBeVisible();
  const transicion = () =>
    page.evaluate(() => ({
      halo: getComputedStyle(document.querySelector(".tutorial-halo")!).transitionProperty,
      tarjeta: getComputedStyle(document.querySelector(".tutorial-card")!).transitionProperty,
    }));
  await tarjeta.getByRole("button", { name: "Siguiente" }).click();
  const con = await transicion();
  expect(con.halo).toContain("top");
  expect(con.tarjeta).toContain("top");

  await page.emulateMedia({ reducedMotion: "reduce" });
  const sin = await transicion();
  expect(sin.halo).toBe("none");
  expect(sin.tarjeta).toBe("none");
});

test("en explorar, el filtro separa las misiones hechas de las que faltan", async ({
  page,
  request,
}) => {
  const estudiante = await nuevoAlumno(page, request);
  const lista = await misiones(request, estudiante);
  await jugarMision(request, estudiante, lista[0].id, 0);
  await page.goto("/explorar/MUN-MI/TER-ENDO");

  const tarjetas = page.locator(".mission-list > li");
  await expect(tarjetas).toHaveCount(lista.length);
  await page.getByRole("button", { name: /^Hechas/ }).click();
  await expect(tarjetas).toHaveCount(1);
  await expect(tarjetas.first()).toContainText(lista[0].titulo_publico);
  await page.getByRole("button", { name: /^Por hacer/ }).click();
  await expect(tarjetas).toHaveCount(lista.length - 1);
  await expect(page.getByText(lista[0].titulo_publico, { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: /^Todas/ }).click();
  await expect(tarjetas).toHaveCount(lista.length);
});

test("el cronómetro de la sesión va al pie, no en la ruta de arriba", async ({ page, request }) => {
  const estudiante = await nuevoAlumno(page, request);
  await abrirPrimeraMision(page, estudiante, request);
  await expect(page.locator(".play-timer-pie [role='timer']")).toBeVisible();
  await expect(page.locator(".play-route [role='timer']")).toHaveCount(0);
  const cronometro = (await page.locator(".play-timer-pie").boundingBox())!;
  const ruta = (await page.locator(".play-route").boundingBox())!;
  expect(cronometro.y).toBeGreaterThan(ruta.y + ruta.height);
});
