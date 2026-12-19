// Del dato al dibujo: convierte mundos y territorios (de la API o del mock) en islas del mapa.
//
// Responsabilidad: decidir dónde va cada isla, qué ícono lleva y a qué ruta lleva. Las islas
// son decorativas: solo muestran nombres públicos, nunca un tema ni un diagnóstico.
import type { Mundos, Territorios } from "./fuente";
import { plural } from "../utilidades/formato";

export type IslaIcono =
  | "estetoscopio"
  | "osito"
  | "luna-gota"
  | "sirena"
  | "tiroides"
  | "corazon"
  | "microbio"
  | "rinon";

export type Posicion = { x: number; y: number };

export type IslaDato = {
  id: string;
  nombre: string;
  estado: "disponible" | "proximamente";
  icono: IslaIcono;
  /** Texto bajo el nombre de una isla disponible: «2 territorios · 34 misiones». */
  detalle: string;
  /** Centro de la cara superior de la isla, en % del lienzo. */
  pos: Posicion;
  /** Ancho del dibujo, en % del lienzo. La primera disponible es la más grande. */
  ancho: number;
  /** Cuándo aparece en la secuencia de entrada, en ms. */
  entrada: number;
  /** A dónde lleva. Solo las islas disponibles tienen ruta. */
  ruta?: string;
};

export const RUTA_MUNDOS = "/explorar";

/** /explorar/MUN-MI */
export function rutaDeMundo(mundo: string) {
  return `${RUTA_MUNDOS}/${encodeURIComponent(mundo)}`;
}

/** /explorar/MUN-MI/TER-ENDO */
export function rutaDeTerritorio(mundo: string, territorio: string) {
  return `${rutaDeMundo(mundo)}/${encodeURIComponent(territorio)}`;
}

// La primera isla al centro y las demás alrededor. Si hay más de cinco, se repite el patrón
// algo más abajo.
const DISPOSICION: Array<Pick<IslaDato, "pos" | "ancho" | "entrada">> = [
  { pos: { x: 50, y: 46 }, ancho: 28, entrada: 0 },
  { pos: { x: 17, y: 62 }, ancho: 18, entrada: 60 },
  { pos: { x: 83, y: 25 }, ancho: 18, entrada: 110 },
  { pos: { x: 74, y: 70 }, ancho: 18, entrada: 150 },
  { pos: { x: 22, y: 24 }, ancho: 16, entrada: 180 },
];

// Con una o dos islas (hoy: Medicina Interna y Emergencias; Endocrinología y su vecino) el mapa usa un
// lienzo más bajo y las islas más grandes y juntas, para no dejar medio mapa vacío.
const DISPOSICION_PEQUENA: Array<Pick<IslaDato, "pos" | "ancho" | "entrada">> = [
  { pos: { x: 58, y: 46 }, ancho: 32, entrada: 0 },
  { pos: { x: 24, y: 58 }, ancho: 22, entrada: 60 },
];

function lugar(indice: number, total: number) {
  if (total <= DISPOSICION_PEQUENA.length) return DISPOSICION_PEQUENA[indice];
  const base = DISPOSICION[indice % DISPOSICION.length];
  const vuelta = Math.floor(indice / DISPOSICION.length);
  return { ...base, pos: { x: base.pos.x, y: Math.min(85, base.pos.y + vuelta * 8) } };
}

// El banco no trae íconos de mundo: se eligen por el nombre. Un nombre desconocido usa el
// estetoscopio.
function iconoDeMundo(nombre: string): IslaIcono {
  const texto = nombre.toLowerCase();
  if (texto.includes("pediatr")) return "osito";
  if (texto.includes("gine") || texto.includes("obstet")) return "luna-gota";
  if (texto.includes("emergen") || texto.includes("urgen")) return "sirena";
  return "estetoscopio";
}

const ICONOS_CONOCIDOS: IslaIcono[] = [
  "estetoscopio",
  "osito",
  "luna-gota",
  "sirena",
  "tiroides",
  "corazon",
  "microbio",
  "rinon",
];

function iconoDeTerritorio(icono?: string): IslaIcono {
  return ICONOS_CONOCIDOS.includes(icono as IslaIcono) ? (icono as IslaIcono) : "estetoscopio";
}

/** Islas del mapa de mundos. */
export function islasDeMundos(datos: Mundos): IslaDato[] {
  return datos.mundos.map((mundo, indice, todos) => {
    const disponible = mundo.estado === "Disponible";
    return {
      id: mundo.codigo,
      nombre: mundo.nombre,
      estado: disponible ? "disponible" : "proximamente",
      icono: iconoDeMundo(mundo.nombre),
      detalle: `${plural(mundo.territorios, "territorio", "territorios")} · ${plural(mundo.misiones, "misión", "misiones")}`,
      ruta: disponible ? rutaDeMundo(mundo.codigo) : undefined,
      ...lugar(indice, todos.length),
    };
  });
}

/** Islas del mapa de territorios de un mundo. */
export function islasDeTerritorios(datos: Territorios): IslaDato[] {
  return datos.territorios.map((territorio, indice, todos) => {
    const disponible = territorio.estado === "Disponible";
    return {
      id: territorio.codigo,
      nombre: territorio.nombre,
      estado: disponible ? "disponible" : "proximamente",
      icono: iconoDeTerritorio(territorio.icono),
      detalle: plural(territorio.misiones, "misión", "misiones"),
      ruta: disponible ? rutaDeTerritorio(datos.mundo.codigo, territorio.codigo) : undefined,
      ...lugar(indice, todos.length),
    };
  });
}
