// Identidad del alumno — TEMPORAL hasta la Tarea 4 (inicio de sesión con Supabase).
//
// Este es el ÚNICO módulo del front que sabe cómo se identifica al alumno. Hoy no hay login: la
// pantalla de entrada ofrece dos perfiles de la demo («Entrar como Bruno» y «Empezar como alumno
// nuevo»), el servidor devuelve el id del estudiante de ese perfil y aquí se guarda en
// localStorage. `crearCliente` lo envía en la cabecera X-Estudiante-Id (ver api/cliente.ts).
//
// Cuando exista el login real, este archivo se reemplaza: el servidor sabrá quién es el alumno por
// su sesión y nadie más tendrá que cambiar, porque el resto del front solo usa `identidad.*`.
// Los lugares ligados a este mecanismo son: pages/EntradaPage.tsx (la pantalla de entrada),
// datos/api.ts (el id y los endpoints /api/demo/*) y el menú de la cuenta (components/Topbar.tsx).

/** Clave de localStorage con el id del estudiante (la misma que usan las pruebas e2e). */
const CLAVE_ESTUDIANTE = "oddys-estudiante-id";
/** Clave de localStorage con los datos del perfil con el que se entró. */
const CLAVE_PERFIL = "oddys-perfil";

/** Evento que se dispara cuando el servidor dice que el alumno ya no existe (por ejemplo, tras reiniciar la base). */
export const EVENTO_IDENTIDAD_PERDIDA = "oddys-identidad-perdida";

/** Con quién se entró: lo que la interfaz muestra y de lo que depende «Reiniciar este perfil». */
export type PerfilDeEntrada = {
  perfil: "bruno" | "nuevo";
  nombre: string;
  /** Solo el perfil vacío se puede reiniciar; reiniciar a Bruno borraría su historia. */
  reiniciable: boolean;
};

/** Lee una clave de localStorage; tolera que no exista (modo privado). */
function leer(clave: string): string | null {
  try {
    return localStorage.getItem(clave);
  } catch {
    return null;
  }
}

/** Escribe o borra una clave de localStorage; sin almacenamiento, no hace nada. */
function escribir(clave: string, valor: string | null) {
  try {
    if (valor === null) localStorage.removeItem(clave);
    else localStorage.setItem(clave, valor);
  } catch {
    // Sin almacenamiento, la identidad vale solo para esta pestaña (no se recuerda).
  }
}

export const identidad = {
  /** El id del estudiante con el que se entró, o null si no se ha entrado. */
  estudianteId(): string | null {
    return leer(CLAVE_ESTUDIANTE);
  },

  /** El perfil con el que se entró, o null (un alumno anónimo, o nadie). */
  perfil(): PerfilDeEntrada | null {
    const texto = leer(CLAVE_PERFIL);
    if (!texto) return null;
    try {
      return JSON.parse(texto) as PerfilDeEntrada;
    } catch {
      return null;
    }
  },

  /** Recuerda con quién se entró. */
  guardar(estudianteId: string, perfil: PerfilDeEntrada) {
    escribir(CLAVE_ESTUDIANTE, estudianteId);
    escribir(CLAVE_PERFIL, JSON.stringify(perfil));
  },

  /** Olvida la identidad (salir, o el servidor ya no conoce al estudiante). */
  olvidar() {
    escribir(CLAVE_ESTUDIANTE, null);
    escribir(CLAVE_PERFIL, null);
  },

  /** Avisa a la aplicación de que hay que volver a la pantalla de entrada. */
  avisarQueSePerdio() {
    this.olvidar();
    window.dispatchEvent(new Event(EVENTO_IDENTIDAD_PERDIDA));
  },
};
