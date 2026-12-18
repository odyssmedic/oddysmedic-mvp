// Datos extremos para desarrollo: ?data=worst, empty, one o many.
//
// Responsabilidad: leer el parámetro una vez y recordarlo durante la pestaña (al navegar sin
// recargar, la URL ya no lo lleva). Fuera de desarrollo devuelve siempre null: en el build de
// producción no existe.
//
// Vive en datos/ y no en datos/mock/ a propósito: lo lee la interfaz (el selector de datos de
// desarrollo), y ningún archivo fuera de datos/mock/ debe importar el mock (lo comprueba
// e2e/api/04-sin-mock-con-api.spec.ts).

const CLAVE = "dev-data";

let parametro: string | null | undefined;

/** El juego de datos pedido en la URL, o null. */
export function datosDeDesarrollo(): string | null {
  if (!import.meta.env.DEV) return null;
  if (parametro !== undefined) return parametro;
  const enLaUrl = new URLSearchParams(window.location.search).get("data");
  try {
    if (enLaUrl) sessionStorage.setItem(CLAVE, enLaUrl);
    parametro = enLaUrl ?? sessionStorage.getItem(CLAVE);
  } catch {
    parametro = enLaUrl;
  }
  return parametro;
}

/** true con ?data=worst: nombres larguísimos y textos extremos. */
export function usarPeorCaso() {
  return datosDeDesarrollo() === "worst";
}
