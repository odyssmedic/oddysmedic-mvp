// Apoyo para las pruebas contra el backend real: crea un alumno y le deja sesiones listas.
//
// Las pantallas /mision/:id, /sesion/:id y /sesion/:id/resultado necesitan ids que solo existen
// en la base. En vez de recorrer la interfaz para obtenerlos, estas funciones llaman a la API
// directamente (como lo haría el front) y después le dan el alumno al navegador a través de
// localStorage, que es donde ApiDataSource lo recuerda.
import type { APIRequestContext, Page } from "@playwright/test";

/** Dirección de la API (la misma que se compiló en el front). */
export const URL_API = process.env.E2E_API_URL ?? "http://localhost:8088";

/** Clave de localStorage donde ApiDataSource recuerda al alumno (ver src/datos/api.ts). */
const CLAVE_ESTUDIANTE = "oddys-estudiante-id";

/** Título público de la misión de Elena: 3 paradas y corrección «Tras confirmar». */
export const MISION_ELENA = "Consulta por cansancio";

export type AlumnoListo = {
  estudiante: string;
  /** Una misión cualquiera, sin iniciar. */
  misionId: string;
  /** Una sesión con la parada 1 mostrada y sin responder. */
  sesionAbiertaId: string;
  /** Una sesión terminada (todas las paradas respondidas). */
  sesionTerminadaId: string;
  /** Una sesión «Tras confirmar» con la parada 1 ya respondida (se ve la corrección). */
  sesionCorregidaId: string;
};

/** Hace una petición a la API como el alumno y devuelve el JSON. */
async function api<T>(
  request: APIRequestContext,
  metodo: "GET" | "POST",
  ruta: string,
  estudiante?: string,
  datos?: unknown,
): Promise<T> {
  const respuesta = await request.fetch(`${URL_API}${ruta}`, {
    method: metodo,
    headers: estudiante ? { "X-Estudiante-Id": estudiante } : undefined,
    data: datos,
  });
  if (!respuesta.ok()) {
    throw new Error(`${metodo} ${ruta} respondió ${respuesta.status()}: ${await respuesta.text()}`);
  }
  return (await respuesta.json()) as T;
}

/**
 * Crea un alumno nuevo con una sesión abierta y otra terminada, y se lo entrega al navegador.
 * Debe llamarse ANTES del primer `page.goto`.
 */
export async function prepararAlumno(page: Page, request: APIRequestContext): Promise<AlumnoListo> {
  const { id: estudiante } = await api<{ id: string }>(request, "POST", "/api/estudiantes");
  const lista = await api<{ misiones: Array<{ id: string; titulo_publico: string }> }>(
    request,
    "GET",
    "/api/territorios/TER-ENDO/misiones",
    estudiante,
  );
  const elena = lista.misiones.find((m) => m.titulo_publico === MISION_ELENA) ?? lista.misiones[0];
  const otra = lista.misiones.find((m) => m.id !== elena.id) ?? elena;

  // Sesión terminada: se responde cada parada con su primera opción.
  const terminada = await api<{ id: string; paradas: unknown[] }>(
    request,
    "POST",
    "/api/sesiones",
    estudiante,
    { mision_id: elena.id },
  );
  for (let orden = 1; orden <= terminada.paradas.length; orden++) {
    const parada = await api<{ opciones: Array<{ id: string }> }>(
      request,
      "GET",
      `/api/sesiones/${terminada.id}/paradas/${orden}`,
      estudiante,
    );
    await api(request, "POST", `/api/sesiones/${terminada.id}/intentos`, estudiante, {
      orden,
      tipo_respuesta: "Opción",
      opcion_id: parada.opciones[0].id,
      confianza: "Algo",
    });
  }

  // Sesión con la parada 1 respondida: en una misión «Tras confirmar» se ve la corrección.
  const corregida = await api<{ id: string }>(request, "POST", "/api/sesiones", estudiante, {
    mision_id: elena.id,
  });
  const primera = await api<{ opciones: Array<{ id: string }> }>(
    request,
    "GET",
    `/api/sesiones/${corregida.id}/paradas/1`,
    estudiante,
  );
  await api(request, "POST", `/api/sesiones/${corregida.id}/intentos`, estudiante, {
    orden: 1,
    tipo_respuesta: "Opción",
    opcion_id: primera.opciones[1].id,
    confianza: "Mucho",
  });

  // Sesión abierta: se muestra la parada 1 y no se responde.
  const abierta = await api<{ id: string }>(request, "POST", "/api/sesiones", estudiante, {
    mision_id: otra.id,
  });
  await api(request, "GET", `/api/sesiones/${abierta.id}/paradas/1`, estudiante);

  await page.addInitScript(
    ([clave, id]) => window.localStorage.setItem(clave, id),
    [CLAVE_ESTUDIANTE, estudiante],
  );
  return {
    estudiante,
    misionId: otra.id,
    sesionAbiertaId: abierta.id,
    sesionTerminadaId: terminada.id,
    sesionCorregidaId: corregida.id,
  };
}

/** Todas las rutas de la aplicación, con los ids del alumno preparado. */
export function rutasDeLaAplicacion(alumno: AlumnoListo): Array<[nombre: string, ruta: string]> {
  return [
    ["landing", "/"],
    ["inicio", "/inicio"],
    ["explorar", "/explorar"],
    ["explorar-territorios", "/explorar/MUN-MI"],
    ["explorar-misiones", "/explorar/MUN-MI/TER-ENDO"],
    ["mision", `/mision/${alumno.misionId}`],
    ["sesion", `/sesion/${alumno.sesionAbiertaId}`],
    ["sesion-corregida", `/sesion/${alumno.sesionCorregidaId}`],
    ["resultado", `/sesion/${alumno.sesionTerminadaId}/resultado`],
    ["progreso", "/progreso"],
    ["admin-carga", "/admin/carga"],
  ];
}

/**
 * Abre una sesión nueva de la misión de Elena («Tras confirmar») sin responder nada, para que
 * una prueba pueda responder la parada 1 desde la interfaz y ver la corrección.
 */
export async function nuevaSesionDeElena(
  request: APIRequestContext,
  estudiante: string,
): Promise<string> {
  const lista = await api<{ misiones: Array<{ id: string; titulo_publico: string }> }>(
    request,
    "GET",
    "/api/territorios/TER-ENDO/misiones",
    estudiante,
  );
  const elena = lista.misiones.find((m) => m.titulo_publico === MISION_ELENA) ?? lista.misiones[0];
  const sesion = await api<{ id: string }>(request, "POST", "/api/sesiones", estudiante, {
    mision_id: elena.id,
  });
  return sesion.id;
}
