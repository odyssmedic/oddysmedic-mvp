// Capa de datos: ApiDataSource, la implementación que usa el backend real.
//
// Responsabilidad: traducir cada método de FuenteDeDatos a su endpoint. No calcula nada: el motor,
// la corrección y las cifras del progreso las decide el servidor. El navegador solo muestra.
import { crearCliente, desenvolver, ErrorDeApi, type Cliente } from "../api/cliente";
import type { FuenteDeDatos, OpcionesDeEntrada, SolicitudDeImportacion } from "./fuente";
import { identidad, type PerfilDeEntrada } from "./identidad";

export class ApiDataSource implements FuenteDeDatos {
  readonly tipo = "api" as const;
  private readonly cliente: Cliente;

  /** @param urlBase dirección del backend (VITE_API_URL). */
  constructor(urlBase: string) {
    // El id del alumno lo guarda el módulo de identidad (temporal hasta la Tarea 4).
    this.cliente = crearCliente(urlBase, () => identidad.estudianteId());
  }

  /**
   * Los perfiles de la demo (pantalla de entrada). TEMPORAL hasta la Tarea 4: con el login real,
   * esto se reemplaza por la sesión y `entrada` desaparece de la interfaz.
   */
  readonly entrada: OpcionesDeEntrada = {
    perfiles: () => desenvolver(this.cliente.GET("/api/demo/perfiles")),
    entrar: async (perfil) => {
      const entrada = await desenvolver(
        this.cliente.POST("/api/demo/entrar", { body: { perfil } }),
      );
      identidad.guardar(entrada.estudiante_id, {
        perfil: entrada.perfil,
        nombre: entrada.nombre,
        reiniciable: entrada.reiniciable,
      });
      return entrada;
    },
    reiniciar: async () => {
      await this.comoAlumno(() => desenvolver(this.cliente.POST("/api/demo/reiniciar")));
    },
    hayAlumno: () => identidad.estudianteId() !== null,
    actual: (): PerfilDeEntrada | null => identidad.perfil(),
    salir: () => identidad.olvidar(),
  };

  /**
   * Ejecuta una petición que necesita identificar al alumno.
   *
   * Sin alumno (no se ha entrado) o si el servidor ya no lo conoce (por ejemplo, porque se reinició
   * la base), se olvida la identidad y se avisa a la aplicación, que vuelve a la pantalla de entrada.
   */
  private async comoAlumno<T>(peticion: () => Promise<T>): Promise<T> {
    if (!identidad.estudianteId()) {
      identidad.avisarQueSePerdio();
      throw new ErrorDeApi(401, "sin_estudiante", "Elige un perfil para entrar.");
    }
    try {
      return await peticion();
    } catch (error) {
      if (error instanceof ErrorDeApi && error.codigo === "estudiante_desconocido") {
        identidad.avisarQueSePerdio();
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

  completarTutorial() {
    return this.comoAlumno(async () => {
      await desenvolver(this.cliente.POST("/api/tutorial/completar"));
    });
  }

  estadoDelAlumno() {
    return this.comoAlumno(() => desenvolver(this.cliente.GET("/api/estado-del-alumno")));
  }

  completarBienvenida() {
    return this.comoAlumno(async () => {
      await desenvolver(this.cliente.POST("/api/bienvenida/completar"));
    });
  }

  refuerzoExplicado() {
    return this.comoAlumno(async () => {
      await desenvolver(this.cliente.POST("/api/refuerzo/explicado"));
    });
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
