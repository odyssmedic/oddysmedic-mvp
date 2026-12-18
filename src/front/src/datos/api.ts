// Capa de datos: ApiDataSource, la implementación que usa el backend real.
//
// Responsabilidad: traducir cada método de FuenteDeDatos a su endpoint. No calcula nada: el motor,
// la corrección y las cifras del progreso las decide el servidor. El navegador solo muestra.
import { crearCliente, desenvolver, ErrorDeApi, type Cliente } from "../api/cliente";
import type { FuenteDeDatos, SolicitudDeImportacion } from "./fuente";

/** Clave de localStorage donde se recuerda el id del alumno anónimo. */
const CLAVE_ESTUDIANTE = "oddys-estudiante-id";

/**
 * Guarda y recupera el id del alumno.
 *
 * TODO(auth): mientras no haya inicio de sesión, cada navegador crea un alumno anónimo la
 * primera vez y lo recuerda en localStorage. Con autenticación, este objeto desaparece: el
 * servidor sabrá quién es el alumno por su sesión.
 */
class IdentidadLocal {
  private enCurso: Promise<string> | null = null;

  constructor(private readonly crear: () => Promise<string>) {}

  /** El id guardado, o null. localStorage puede no existir (modo privado): se tolera. */
  leer(): string | null {
    try {
      return localStorage.getItem(CLAVE_ESTUDIANTE);
    } catch {
      return null;
    }
  }

  /** Devuelve el id guardado o crea uno. Si varias pantallas lo piden a la vez, se crea uno solo. */
  async asegurar(): Promise<string> {
    const guardado = this.leer();
    if (guardado) return guardado;
    this.enCurso ??= this.crear().then((id) => {
      try {
        localStorage.setItem(CLAVE_ESTUDIANTE, id);
      } catch {
        // Sin almacenamiento el id vale solo para esta pestaña.
      }
      return id;
    });
    return this.enCurso;
  }

  /** Olvida el id (por ejemplo, si la base se reinició y el alumno ya no existe). */
  olvidar() {
    this.enCurso = null;
    try {
      localStorage.removeItem(CLAVE_ESTUDIANTE);
    } catch {
      // nada que borrar
    }
  }
}

export class ApiDataSource implements FuenteDeDatos {
  readonly tipo = "api" as const;
  private readonly cliente: Cliente;
  private readonly identidad: IdentidadLocal;
  private idEnMemoria: string | null = null;

  /** @param urlBase dirección del backend (VITE_API_URL). */
  constructor(urlBase: string) {
    this.cliente = crearCliente(urlBase, () => this.idEnMemoria ?? this.identidad.leer());
    this.identidad = new IdentidadLocal(async () => {
      const creado = await desenvolver(this.cliente.POST("/api/estudiantes"));
      return creado.id;
    });
  }

  /**
   * Ejecuta una petición que necesita identificar al alumno.
   *
   * Si el servidor dice que el alumno no existe (por ejemplo, porque se borró la base), se crea
   * uno nuevo y se reintenta una vez.
   */
  private async comoAlumno<T>(peticion: () => Promise<T>): Promise<T> {
    this.idEnMemoria = await this.identidad.asegurar();
    try {
      return await peticion();
    } catch (error) {
      if (error instanceof ErrorDeApi && error.codigo === "estudiante_desconocido") {
        this.identidad.olvidar();
        this.idEnMemoria = await this.identidad.asegurar();
        return peticion();
      }
      throw error;
    }
  }

  mundos() {
    return desenvolver(this.cliente.GET("/api/mundos"));
  }

  territorios(mundo: string) {
    return desenvolver(
      this.cliente.GET("/api/mundos/{codigo}/territorios", { params: { path: { codigo: mundo } } }),
    );
  }

  misiones(territorio: string) {
    return this.comoAlumno(() =>
      desenvolver(
        this.cliente.GET("/api/territorios/{codigo}/misiones", {
          params: { path: { codigo: territorio } },
        }),
      ),
    );
  }

  mision(id: string) {
    return this.comoAlumno(() =>
      desenvolver(this.cliente.GET("/api/misiones/{id}", { params: { path: { id } } })),
    );
  }

  iniciarSesion(misionId: string) {
    return this.comoAlumno(() =>
      desenvolver(this.cliente.POST("/api/sesiones", { body: { mision_id: misionId } })),
    );
  }

  sesion(id: string) {
    return this.comoAlumno(() =>
      desenvolver(this.cliente.GET("/api/sesiones/{id}", { params: { path: { id } } })),
    );
  }

  parada(sesionId: string, orden: number) {
    return this.comoAlumno(() =>
      desenvolver(
        this.cliente.GET("/api/sesiones/{id}/paradas/{orden}", {
          params: { path: { id: sesionId, orden } },
        }),
      ),
    );
  }

  enviarIntento(sesionId: string, intento: Parameters<FuenteDeDatos["enviarIntento"]>[1]) {
    return this.comoAlumno(() =>
      desenvolver(
        this.cliente.POST("/api/sesiones/{id}/intentos", {
          params: { path: { id: sesionId } },
          body: intento,
        }),
      ),
    );
  }

  resultado(sesionId: string) {
    return this.comoAlumno(() =>
      desenvolver(
        this.cliente.GET("/api/sesiones/{id}/resultado", { params: { path: { id: sesionId } } }),
      ),
    );
  }

  calificar(sesionId: string, feedback: Parameters<FuenteDeDatos["calificar"]>[1]) {
    return this.comoAlumno(() =>
      desenvolver(
        this.cliente.POST("/api/sesiones/{id}/feedback", {
          params: { path: { id: sesionId } },
          body: feedback,
        }),
      ),
    );
  }

  siguienteCaso() {
    return this.comoAlumno(() => desenvolver(this.cliente.GET("/api/siguiente-caso")));
  }

  progreso() {
    return this.comoAlumno(() => desenvolver(this.cliente.GET("/api/progreso")));
  }

  /**
   * Sube el banco como formulario multipart.
   *
   * TODO(auth): cuando exista el rol de administrador, esta petición tendrá que llevar la
   * credencial del admin. Hoy el servidor la acepta sin comprobar nada (RequireAdmin).
   */
  importar({ archivo, modo, entorno }: SolicitudDeImportacion) {
    return desenvolver(
      this.cliente.POST("/api/admin/importaciones", {
        // openapi-fetch envía FormData tal cual si se le indica cómo serializar el cuerpo.
        body: { archivo: archivo as unknown as string, modo, entorno },
        bodySerializer(cuerpo) {
          const formulario = new FormData();
          formulario.append("archivo", archivo);
          formulario.append("modo", cuerpo.modo);
          formulario.append("entorno", cuerpo.entorno);
          return formulario;
        },
      }),
    );
  }

  importaciones() {
    return desenvolver(this.cliente.GET("/api/admin/importaciones"));
  }
}
