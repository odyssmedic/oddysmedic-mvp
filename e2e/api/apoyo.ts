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

/** Una misión de la lista del territorio, con el paciente que la protagoniza. */
export type MisionDeLista = {
  id: string;
  titulo_publico: string;
  paciente: { alias: string; edad?: number; sexo?: string };
};

/** Crea un alumno nuevo y se lo entrega al navegador (llamar ANTES del primer `page.goto`). */
export async function nuevoAlumno(page: Page, request: APIRequestContext): Promise<string> {
  const { id: estudiante } = await api<{ id: string }>(request, "POST", "/api/estudiantes");
  await page.addInitScript(
    ([clave, id]) => window.localStorage.setItem(clave, id),
    [CLAVE_ESTUDIANTE, estudiante],
  );
  return estudiante;
}

/** Busca la misión de un paciente por su nombre («Hugo», «Elena»…). */
export async function misionDelPaciente(
  request: APIRequestContext,
  estudiante: string,
  nombre: string,
): Promise<MisionDeLista> {
  const lista = await api<{ misiones: MisionDeLista[] }>(
    request,
    "GET",
    "/api/territorios/TER-ENDO/misiones",
    estudiante,
  );
  const mision = lista.misiones.find(({ paciente }) => paciente.alias.startsWith(nombre));
  if (!mision) throw new Error(`No hay una misión del paciente «${nombre}»`);
  return mision;
}

/**
 * Juega una misión completa por la API: cada parada se responde con la opción de ese número
 * (0 = la primera). Devuelve el id de la sesión terminada.
 */
export async function jugarMision(
  request: APIRequestContext,
  estudiante: string,
  misionId: string,
  indiceDeOpcion = 0,
  paradasAResponder = Infinity,
): Promise<string> {
  const sesion = await api<{ id: string; paradas: unknown[] }>(
    request,
    "POST",
    "/api/sesiones",
    estudiante,
    { mision_id: misionId },
  );
  const hasta = Math.min(sesion.paradas.length, paradasAResponder);
  for (let orden = 1; orden <= hasta; orden++) {
    const parada = await api<{ opciones: Array<{ id: string }> }>(
      request,
      "GET",
      `/api/sesiones/${sesion.id}/paradas/${orden}`,
      estudiante,
    );
    await api(request, "POST", `/api/sesiones/${sesion.id}/intentos`, estudiante, {
      orden,
      tipo_respuesta: "Opción",
      opcion_id: parada.opciones[indiceDeOpcion % parada.opciones.length].id,
      confianza: "Algo",
    });
  }
  return sesion.id;
}

/** Abre una sesión nueva de una misión sin responder nada. */
export async function abrirSesion(
  request: APIRequestContext,
  estudiante: string,
  misionId: string,
): Promise<string> {
  const sesion = await api<{ id: string }>(request, "POST", "/api/sesiones", estudiante, {
    mision_id: misionId,
  });
  return sesion.id;
}
