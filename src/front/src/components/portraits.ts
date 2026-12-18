// Retratos ilustrados de pacientes ficticios. Se generan en local y no hacen peticiones de red.
// Estilo: Open Peeps de Pablo Stanley (CC0 1.0), servido por DiceBear (código MIT).
//
// UNA sola función decide el retrato de todo el producto: `retratoDePaciente`. Recibe lo que el
// API sabe del paciente (nombre, sexo y edad) y devuelve siempre el mismo dibujo para el mismo
// paciente, en cualquier pantalla. Antes cada pantalla pasaba solo el nombre y los nombres sin
// aspecto elegido a mano salían de una semilla aleatoria: «Hugo» podía salir con peinado
// femenino y Elena (68 años) como un hombre joven.
import { createAvatar } from "@dicebear/core";
import { openPeeps } from "@dicebear/collection";
import { nombreDePaciente } from "../utilidades/formato";

type Tone = "aqua" | "lavender";

/** Lo mínimo que hace falta saber de un paciente para dibujarlo. Es un `Paciente` del API. */
export type PerfilDeRetrato = {
  alias: string;
  edad?: number;
  unidad_edad?: string;
  sexo?: string;
};

/** Tramos de edad con peinados distintos: el canoso solo aparece en los mayores. */
type TramoDeEdad = "joven" | "adulto" | "mayor";
/** Cómo se presenta el paciente; «neutro» cubre «Intersexual» y los casos sin sexo definido. */
type Presentacion = "femenino" | "masculino" | "neutro";

// Límites de los tramos, en años cumplidos.
const EDAD_ADULTO = 40;
const EDAD_MAYOR = 65;
const MESES_POR_ANIO = 12;
const DIAS_POR_ANIO = 365;
/** Sin edad definida se dibuja un adulto: ni un niño ni un anciano por error. */
const TRAMO_SIN_EDAD: TramoDeEdad = "adulto";

// Probabilidades (0–100) de los rasgos opcionales; las decide el nombre, no el azar.
const PROBABILIDAD_BARBA_ADULTO = 35;
const PROBABILIDAD_BARBA_MAYOR = 55;
const PROBABILIDAD_LENTES_MAYOR = 45;
const PROBABILIDAD_LENTES_OTROS = 10;
const CIEN = 100;

// Los valores permitidos de cada rasgo los define Open Peeps; sacarlos de sus tipos hace que un
// nombre mal escrito falle al compilar y no dibuje un retrato vacío.
type Peinado = NonNullable<openPeeps.Options["head"]>[number];
type Rostro = NonNullable<openPeeps.Options["face"]>[number];
type Barba = NonNullable<openPeeps.Options["facialHair"]>[number];
type Lentes = NonNullable<openPeeps.Options["accessories"]>[number];

type Peinados = Record<Presentacion, Record<TramoDeEdad, Peinado[]>>;

/** Peinados de Open Peeps agrupados por cómo se presenta el paciente y su tramo de edad. */
const peinados: Peinados = {
  femenino: {
    joven: ["long", "longCurly", "bangs", "bangs2", "bun", "buns", "mediumBangs"],
    adulto: ["medium1", "medium2", "medium3", "mediumBangs2", "mediumBangs3", "longBangs", "bun2"],
    mayor: ["grayBun", "grayMedium"],
  },
  masculino: {
    joven: ["short1", "short2", "short3", "short5", "pomp", "flatTop"],
    adulto: ["short4", "short2", "shaved2", "shaved3", "noHair1", "flatTop"],
    mayor: ["grayShort", "noHair2", "noHair3"],
  },
  neutro: {
    joven: ["mediumStraight", "short3"],
    adulto: ["mediumStraight", "short1"],
    mayor: ["grayShort", "grayMedium"],
  },
};

const coloresDeCabello = ["2c1b18", "4a312c", "724133", "a55728"];
const coloresDeCabelloCanoso = ["e8e1e1", "cfcaca"];
const coloresDePiel = ["ffdbb4", "edb98a", "d08b5b", "ae5d29", "694d3d"];
const coloresDeRopa = ["2e2a78", "8f8bc4", "43d6be"];
const rostrosSerenos: Rostro[] = ["calm", "smile", "cute"];
const rostrosMayores: Rostro[] = ["calm", "smile", "solemn"];
const barbas: Barba[] = ["chin", "goatee1", "moustache1", "moustache3", "full"];
const lentes: Lentes[] = ["glasses", "glasses2", "glasses3"];

/**
 * Número entero estable a partir de un texto (hash FNV-1a de 32 bits). Es la base de todo lo
 * «aleatorio» del retrato: el mismo texto da siempre el mismo número, en cualquier equipo.
 */
function numeroDeTexto(texto: string): number {
  let hash = 2166136261;
  for (let i = 0; i < texto.length; i++) {
    hash ^= texto.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return hash >>> 0;
}

/** Elige un elemento de una lista según el nombre del paciente y un «rasgo» (cabello, piel…). */
function elegir<T>(lista: T[], alias: string, rasgo: string): T {
  return lista[numeroDeTexto(`${alias}|${rasgo}`) % lista.length];
}

/** ¿Se da un rasgo opcional (barba, lentes)? Depende del nombre, con la probabilidad indicada. */
function sePresenta(probabilidad: number, alias: string, rasgo: string): boolean {
  return numeroDeTexto(`${alias}|${rasgo}`) % CIEN < probabilidad;
}

/** La edad del paciente en años (los meses y días se convierten); `undefined` si no hay edad. */
function edadEnAnios(perfil: PerfilDeRetrato): number | undefined {
  if (perfil.edad === undefined) return undefined;
  switch ((perfil.unidad_edad ?? "").toLowerCase()) {
    case "meses":
      return perfil.edad / MESES_POR_ANIO;
    case "días":
    case "dias":
      return perfil.edad / DIAS_POR_ANIO;
    default:
      return perfil.edad;
  }
}

function tramoDeEdad(perfil: PerfilDeRetrato): TramoDeEdad {
  const anios = edadEnAnios(perfil);
  if (anios === undefined) return TRAMO_SIN_EDAD;
  if (anios >= EDAD_MAYOR) return "mayor";
  if (anios >= EDAD_ADULTO) return "adulto";
  return "joven";
}

function presentacionDe(perfil: PerfilDeRetrato): Presentacion {
  if (perfil.sexo === "Femenino") return "femenino";
  if (perfil.sexo === "Masculino") return "masculino";
  return "neutro";
}

/** Las opciones de Open Peeps de un paciente. Pura: mismo perfil, mismas opciones. */
function opcionesDe(perfil: PerfilDeRetrato): openPeeps.Options {
  const alias = nombreLimpio(perfil);
  const tramo = tramoDeEdad(perfil);
  const presentacion = presentacionDe(perfil);
  const opciones: openPeeps.Options = {
    head: [elegir(peinados[presentacion][tramo], alias, "peinado")],
    face: [elegir(tramo === "mayor" ? rostrosMayores : rostrosSerenos, alias, "rostro")],
    skinColor: [elegir(coloresDePiel, alias, "piel")],
    headContrastColor: [
      elegir(tramo === "mayor" ? coloresDeCabelloCanoso : coloresDeCabello, alias, "cabello"),
    ],
    clothingColor: [elegir(coloresDeRopa, alias, "ropa")],
    // Todo lo opcional queda apagado salvo lo que se decide abajo.
    accessoriesProbability: 0,
    facialHairProbability: 0,
    maskProbability: 0,
  };
  // Barba solo en hombres adultos y mayores (nunca en mujeres ni en quien no tiene sexo definido).
  const probabilidadDeBarba =
    tramo === "mayor"
      ? PROBABILIDAD_BARBA_MAYOR
      : tramo === "adulto"
        ? PROBABILIDAD_BARBA_ADULTO
        : 0;
  if (presentacion === "masculino" && sePresenta(probabilidadDeBarba, alias, "barba")) {
    opciones.facialHair = [elegir(barbas, alias, "tipo-de-barba")];
    opciones.facialHairProbability = CIEN;
  }
  const probabilidadDeLentes =
    tramo === "mayor" ? PROBABILIDAD_LENTES_MAYOR : PROBABILIDAD_LENTES_OTROS;
  if (sePresenta(probabilidadDeLentes, alias, "lentes")) {
    opciones.accessories = [elegir(lentes, alias, "tipo-de-lentes")];
    opciones.accessoriesProbability = CIEN;
  }
  return opciones;
}

const dibujados = new Map<string, string>();

/**
 * El nombre sin las marcas del banco: «Elena (ficticia)» y «Elena» son la misma paciente y deben
 * dibujarse igual (ver nombreDePaciente).
 */
function nombreLimpio(perfil: PerfilDeRetrato): string {
  return nombreDePaciente(perfil.alias);
}

/** Lo que identifica un retrato: dos perfiles con esto igual se dibujan igual. */
function claveDe(perfil: PerfilDeRetrato): string {
  return [nombreLimpio(perfil), perfil.sexo ?? "", tramoDeEdad(perfil)].join("|");
}

/**
 * EL retrato de un paciente: una imagen (data URI) que depende solo de su nombre, su sexo y su
 * tramo de edad. Todas las pantallas lo piden con esta función, así «Elena, 68 años» es la misma
 * señora mayor en el inicio, en el resultado y en el progreso.
 */
export function retratoDePaciente(perfil: PerfilDeRetrato): string {
  const clave = claveDe(perfil);
  let uri = dibujados.get(clave);
  if (!uri) {
    uri = createAvatar(openPeeps, { seed: nombreLimpio(perfil), ...opcionesDe(perfil) }).toDataUri();
    dibujados.set(clave, uri);
  }
  return uri;
}

/** Tono del círculo de fondo: también depende solo del nombre, para que no cambie entre pantallas. */
export function tonoDeRetrato(perfil: PerfilDeRetrato): Tone {
  return numeroDeTexto(`${nombreLimpio(perfil)}|fondo`) % 2 === 0 ? "aqua" : "lavender";
}
