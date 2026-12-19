// Aviso de «arranque en frío»: aparece solo mientras el servidor (plan gratis) está despertando.
//
// Responsabilidad: presentación. El reintento lo hace api/despertar.ts; aquí solo se muestra.
import { useSyncExternalStore } from "react";
import { despertadorDe } from "../api/cliente";

export function AvisoDeServidor({ urlDeLaApi }: { urlDeLaApi: string }) {
  const despertador = despertadorDe(urlDeLaApi);
  const estado = useSyncExternalStore(despertador.suscribir, despertador.estado);
  if (estado !== "despertando") return null;
  return (
    <div className="aviso-servidor" role="status">
      <span aria-hidden="true" className="aviso-servidor-punto" />
      Despertando el servidor, esto puede tardar hasta un minuto…
    </div>
  );
}
