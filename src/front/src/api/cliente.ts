// Capa api: el cliente HTTP tipado de la API de OddysMedic.
//
// Responsabilidad: hablar con el backend y nada más. Los tipos NO se escriben a mano: salen de
// docs/openapi.yaml con `pnpm generar:api`, que regenera ./esquema.d.ts. Si el backend cambia
// un campo, se regenera el esquema y TypeScript señala cada pantalla afectada.
//
// openapi-fetch es un `fetch` que conoce el esquema: `cliente.GET("/api/mundos")` sabe qué
// devuelve, y `cliente.GET("/api/misiones/{id}", { params: { path: { id } } })` exige el id.
import createClient from "openapi-fetch";
import { crearDespertador, type Despertador } from "./despertar";
import type { components, paths } from "./esquema";

/** Todos los esquemas de la API, por nombre: `Esquemas["Mision"]`. */
export type Esquemas = components["schemas"];

/** Cabecera con la que se identifica al alumno mientras no haya inicio de sesión. */
export const CABECERA_ESTUDIANTE = "X-Estudiante-Id";

/**
 * Error que devuelve la API, ya interpretado.
 *
 * `estado` es el código HTTP (0 si no hubo respuesta: servidor caído o sin red). `codigo` es el
 * código estable del cuerpo de error (`no_encontrado`, `conflicto`...) y `mensaje` está escrito
 * para mostrarse a una persona.
 */
export class ErrorDeApi extends Error {
  constructor(
    readonly estado: number,
    readonly codigo: string,
    mensaje: string,
    readonly campo?: string,
  ) {
    super(mensaje);
    this.name = "ErrorDeApi";
  }
}

/**
 * Crea un cliente tipado apuntando a una dirección.
 *
 * @param urlBase dirección del backend, por ejemplo `http://localhost:8088`.
 * @param estudiante función que devuelve el id del alumno (o null): se llama en cada petición
 *   para poner la cabecera.
 * @returns el cliente de openapi-fetch.
 */
export function crearCliente(
  urlBase: string,
  estudiante: () => string | null,
  despertador: Despertador = despertadorDe(urlBase),
) {
  const cliente = createClient<paths>({ baseUrl: urlBase.replace(/\/$/, "") });
  // Un «middleware» de openapi-fetch: corre antes de cada petición.
  cliente.use({
    async onRequest({ request }) {
      // Si el servidor está dormido (plan gratis), se espera a que despierte antes de enviar.
      await despertador.asegurar();
      const id = estudiante();
      if (id) request.headers.set(CABECERA_ESTUDIANTE, id);
      return request;
    },
    onResponse({ response }) {
      if (response.status < 500) despertador.registrarRespuesta();
    },
  });
  return cliente;
}

/** El despertador de cada dirección de API: la pantalla escucha el mismo que usa el cliente. */
const despertadores = new Map<string, Despertador>();

export function despertadorDe(urlBase: string): Despertador {
  const base = urlBase.replace(/\/$/, "");
  let despertador = despertadores.get(base);
  if (!despertador) {
    despertador = crearDespertador({
      comprobar: (señal) => fetch(`${base}/api/salud`, { signal: señal, cache: "no-store" }),
    });
    despertadores.set(base, despertador);
  }
  return despertador;
}

export type Cliente = ReturnType<typeof crearCliente>;

/**
 * Convierte la respuesta de openapi-fetch en el dato, o lanza un ErrorDeApi.
 *
 * openapi-fetch no lanza excepciones: devuelve `{ data, error, response }`. Esta función hace
 * que el resto del front trabaje con promesas normales que fallan cuando la API falla.
 */
export async function desenvolver<T>(
  peticion: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let resultado: { data?: T; error?: unknown; response: Response };
  try {
    resultado = await peticion;
  } catch {
    throw new ErrorDeApi(
      0,
      "sin_conexion",
      "No pudimos conectar con el servidor. Revisa tu conexión e inténtalo de nuevo.",
    );
  }
  const { data, error, response } = resultado;
  if (error !== undefined || !response.ok) {
    const cuerpo = (error ?? {}) as Partial<Esquemas["Error"]>;
    throw new ErrorDeApi(
      response.status,
      cuerpo.codigo ?? "error_interno",
      cuerpo.mensaje ?? "Ocurrió un problema inesperado. Inténtalo de nuevo.",
      cuerpo.campo,
    );
  }
  return data as T;
}
