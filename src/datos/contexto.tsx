// Capa de datos: cómo llega la fuente de datos a las pantallas.
//
// Responsabilidad: elegir UNA fuente al arrancar (API o demo, según VITE_API_URL) y ponerla a
// disposición de todos los componentes con un contexto de React. Las pantallas la piden con
// useFuente(); nunca crean una por su cuenta.
import { createContext, useContext, type ReactNode } from "react";
import { ApiDataSource } from "./api";
import type { FuenteDeDatos } from "./fuente";
import { MockDataSource } from "./mock";

/**
 * Crea la fuente de datos según la configuración.
 *
 * - Con VITE_API_URL (por ejemplo `http://localhost:8088`): ApiDataSource, el backend real.
 * - Sin ella: MockDataSource, la demo en el navegador (así funciona el despliegue de Vercel).
 *
 * VITE_API_URL se lee al COMPILAR (Vite la incrusta en el JavaScript): para cambiarla hay que
 * volver a construir el front.
 */
export function crearFuente(urlDeLaApi = import.meta.env.VITE_API_URL): FuenteDeDatos {
  return urlDeLaApi ? new ApiDataSource(urlDeLaApi) : new MockDataSource();
}

const ContextoDeFuente = createContext<FuenteDeDatos | null>(null);

/** Envuelve la aplicación y le da la fuente de datos. */
export function ProveedorDeFuente({
  fuente,
  children,
}: {
  fuente: FuenteDeDatos;
  children: ReactNode;
}) {
  return <ContextoDeFuente.Provider value={fuente}>{children}</ContextoDeFuente.Provider>;
}

/**
 * Hook: la fuente de datos de la aplicación.
 *
 * @returns la FuenteDeDatos que eligió crearFuente.
 * @throws si se usa fuera de ProveedorDeFuente (es un error de programación, no de datos).
 */
export function useFuente(): FuenteDeDatos {
  const fuente = useContext(ContextoDeFuente);
  if (!fuente) throw new Error("useFuente debe usarse dentro de <ProveedorDeFuente>");
  return fuente;
}
