// Hooks de datos: pedir algo a la fuente y seguir su estado.
//
// Responsabilidad: que todas las pantallas manejen la carga igual, con tres estados explícitos:
// «cargando», «error» y «listo». La pantalla decide qué dibujar en cada uno (ver
// components/EstadoDeCarga.tsx); el hook solo lleva la cuenta.
import { useCallback, useEffect, useRef, useState, type DependencyList } from "react";
import { ErrorDeApi } from "../api/cliente";

export type EstadoDeConsulta<T> =
  | { estado: "cargando" }
  | { estado: "error"; error: ErrorDeApi }
  | { estado: "listo"; datos: T };

/** Convierte cualquier error en un ErrorDeApi con un mensaje para la persona. */
export function comoErrorDeApi(error: unknown): ErrorDeApi {
  if (error instanceof ErrorDeApi) return error;
  return new ErrorDeApi(0, "error_interno", "Ocurrió un problema inesperado. Inténtalo de nuevo.");
}

/**
 * Hook: ejecuta una consulta al montar (y cada vez que cambian sus dependencias).
 *
 * @param consulta función que devuelve la promesa con los datos.
 * @param dependencias cuándo volver a consultar (como en useEffect).
 * @returns el estado actual y `recargar`, para el botón «Reintentar» o tras un cambio.
 *
 * Si las dependencias cambian antes de que llegue la respuesta anterior, esa respuesta se
 * descarta: así una pantalla nunca muestra datos de una petición vieja.
 */
export function useConsulta<T>(consulta: () => Promise<T>, dependencias: DependencyList) {
  const [resultado, setResultado] = useState<EstadoDeConsulta<T>>({ estado: "cargando" });
  const [vuelta, setVuelta] = useState(0);
  // La función cambia en cada render; se guarda en una ref para no tenerla como dependencia.
  const ultimaConsulta = useRef(consulta);
  ultimaConsulta.current = consulta;

  useEffect(() => {
    let vigente = true;
    setResultado({ estado: "cargando" });
    ultimaConsulta
      .current()
      .then((datos) => vigente && setResultado({ estado: "listo", datos }))
      .catch(
        (error: unknown) =>
          vigente && setResultado({ estado: "error", error: comoErrorDeApi(error) }),
      );
    return () => {
      vigente = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- las dependencias las decide quien llama
  }, [...dependencias, vuelta]);

  const recargar = useCallback(() => setVuelta((n) => n + 1), []);
  return { ...resultado, recargar } as EstadoDeConsulta<T> & { recargar: () => void };
}

/**
 * Hook: una acción que se dispara a mano (enviar una respuesta, iniciar una misión).
 *
 * @param accion la operación asíncrona.
 * @returns `ejecutar`, si está `enCurso`, y el último `error` (null si no hubo).
 * Mientras está en curso, otra llamada se ignora: evita el doble envío por doble clic.
 */
export function useAccion<A extends unknown[], T>(accion: (...argumentos: A) => Promise<T>) {
  const [enCurso, setEnCurso] = useState(false);
  const [error, setError] = useState<ErrorDeApi | null>(null);
  const ocupado = useRef(false);

  const ejecutar = useCallback(
    async (...argumentos: A): Promise<T | undefined> => {
      if (ocupado.current) return undefined;
      ocupado.current = true;
      setEnCurso(true);
      setError(null);
      try {
        return await accion(...argumentos);
      } catch (fallo) {
        setError(comoErrorDeApi(fallo));
        return undefined;
      } finally {
        ocupado.current = false;
        setEnCurso(false);
      }
    },
    [accion],
  );
  return { ejecutar, enCurso, error, limpiarError: () => setError(null) };
}
