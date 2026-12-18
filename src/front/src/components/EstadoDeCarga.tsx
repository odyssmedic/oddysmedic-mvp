// Estados de carga, error y vacío: los mismos en todas las pantallas.
//
// Responsabilidad: que «cargando», «algo falló» y «no hay nada» se vean y se anuncien igual en
// todo el producto. Los mensajes van en lenguaje llano, sin códigos técnicos.
import type { ReactNode } from "react";
import type { EstadoDeConsulta } from "../hooks/useConsulta";

/**
 * Mientras llegan los datos: siluetas grises quietas (un título y unos bloques) en lugar de una
 * pantalla en blanco o un modal. `role="status"` anuncia el texto a los lectores de pantalla, que no
 * ven las siluetas; el texto queda en el DOM pero fuera de la vista.
 */
export function Cargando({ texto = "Cargando…" }: { texto?: string }) {
  return (
    <div className="siluetas-pantalla" role="status">
      <span aria-hidden="true" className="silueta titulo" />
      <span aria-hidden="true" className="silueta" />
      <span aria-hidden="true" className="silueta" style={{ width: "80%" }} />
      <span aria-hidden="true" className="silueta bloque" />
      <span className="sr-only">{texto}</span>
    </div>
  );
}

/** Algo falló. Si hay forma de reintentar, ofrece el botón. */
export function ErrorDeCarga({
  mensaje,
  onReintentar,
}: {
  mensaje: string;
  onReintentar?: () => void;
}) {
  return (
    <div className="estado-error" role="alert">
      <p>{mensaje}</p>
      {onReintentar && (
        <button className="calculation-toggle" onClick={onReintentar} type="button">
          Reintentar
        </button>
      )}
    </div>
  );
}

/** No hay nada que mostrar todavía. */
export function Vacio({ children }: { children: ReactNode }) {
  return <p className="metric-empty estado-vacio">{children}</p>;
}

/**
 * Dibuja lo que corresponde a cada estado de una consulta.
 *
 * Uso:
 *   const mundos = useConsulta(() => fuente.mundos(), []);
 *   <Consulta consulta={mundos}>{(datos) => <Mapa datos={datos} />}</Consulta>
 */
export function Consulta<T>({
  consulta,
  children,
  textoCargando,
}: {
  consulta: EstadoDeConsulta<T> & { recargar: () => void };
  children: (datos: T) => ReactNode;
  textoCargando?: string;
}) {
  if (consulta.estado === "cargando") return <Cargando texto={textoCargando} />;
  if (consulta.estado === "error")
    return <ErrorDeCarga mensaje={consulta.error.message} onReintentar={consulta.recargar} />;
  return <>{children(consulta.datos)}</>;
}
