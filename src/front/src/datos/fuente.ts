// Capa de datos: la interfaz que usan todas las pantallas.
//
// Responsabilidad: decir QUÉ datos existen, sin decir de dónde vienen. Hay dos implementaciones:
//
//   ApiDataSource  (./api.ts)   llama al backend real. Se usa cuando VITE_API_URL tiene valor.
//   MockDataSource (./mock/)    usa los datos de demostración y el motor del navegador, para que
//                               la demo de Vercel funcione sin backend.
//
// Las pantallas solo conocen esta interfaz (vía el hook useFuente). Así ninguna pantalla sabe si
// hay servidor o no, y cambiar de una fuente a otra no toca la interfaz gráfica.
//
// Los tipos son los de la API (generados de docs/openapi.yaml): el mock devuelve exactamente la
// misma forma que el backend.
import type { Esquemas } from "../api/cliente";

export type Mundos = Esquemas["Mundos"];
export type Territorios = Esquemas["Territorios"];
export type Misiones = Esquemas["Misiones"];
export type Mision = Esquemas["Mision"];
export type Paciente = Esquemas["Paciente"];
export type MisionDetalle = Esquemas["MisionDetalle"];
export type Sesion = Esquemas["Sesion"];
export type Parada = Esquemas["Parada"];
export type Dato = Esquemas["Dato"];
export type EnviarIntento = Esquemas["EnviarIntento"];
export type Intento = Esquemas["Intento"];
export type Correccion = Esquemas["Correccion"];
export type Resultado = Esquemas["Resultado"];
export type FeedbackDeSesion = Esquemas["FeedbackDeSesion"];
export type SiguienteCaso = Esquemas["SiguienteCaso"];
export type Progreso = Esquemas["Progreso"];
export type Competencia = Esquemas["Competencia"];
export type Importacion = Esquemas["Importacion"];
export type Importaciones = Esquemas["Importaciones"];
export type Hallazgo = Esquemas["Hallazgo"];

/** Lo que se pide al importar un banco desde la pantalla de administración. */
export type SolicitudDeImportacion = {
  archivo: File;
  modo: "validar" | "cargar";
  entorno: "demo" | "prod";
};

/** Un alumno de demostración: solo existe en el modo sin backend («Probar como»). */
export type AlumnoDeDemo = { id: string; nombre: string };

/**
 * Opciones exclusivas del modo demostración. ApiDataSource no las tiene: con backend real no se
 * puede «ser otro alumno» ni reiniciar los datos.
 */
export type OpcionesDeDemo = {
  alumnos: AlumnoDeDemo[];
  alumnoActual: () => string;
  elegirAlumno: (id: string) => void;
  /** Borra todo lo jugado en esta pestaña. */
  reiniciar: () => void;
};

/** Todo lo que el front puede pedir. Cada método equivale a un endpoint de la API. */
export interface FuenteDeDatos {
  /** "api" o "demo": solo para mostrar avisos (por ejemplo, en la pantalla de administración). */
  readonly tipo: "api" | "demo";

  // Navegación
  mundos(): Promise<Mundos>;
  territorios(mundo: string): Promise<Territorios>;
  misiones(territorio: string): Promise<Misiones>;
  mision(id: string): Promise<MisionDetalle>;

  // Jugar una misión
  iniciarSesion(misionId: string): Promise<Sesion>;
  sesion(id: string): Promise<Sesion>;
  parada(sesionId: string, orden: number): Promise<Parada>;
  enviarIntento(sesionId: string, intento: EnviarIntento): Promise<Intento>;
  resultado(sesionId: string): Promise<Resultado>;
  calificar(sesionId: string, feedback: FeedbackDeSesion): Promise<FeedbackDeSesion>;

  // Progreso
  siguienteCaso(): Promise<SiguienteCaso>;
  progreso(): Promise<Progreso>;

  // Administración (solo con backend)
  importar(solicitud: SolicitudDeImportacion): Promise<Importacion>;
  importaciones(): Promise<Importaciones>;

  /** Solo existe en el modo demostración. */
  readonly demo?: OpcionesDeDemo;
}
