// «Reiniciar demo» sin recargar la página.
//
// Responsabilidad: App guarda una clave; al reiniciar, borra los datos de la demo y cambia la
// clave, con lo que React vuelve a montar todas las pantallas desde cero. Con backend no hay
// nada que reiniciar y el contexto vale null.
import { createContext, useContext } from "react";

export const ContextoDeReinicio = createContext<(() => void) | null>(null);

/** La función que reinicia la demo, o null si la fuente es la API. */
export function useReinicio() {
  return useContext(ContextoDeReinicio);
}
