/// <reference types="vite/client" />

// Variables de entorno que el front lee al compilar (Vite las incrusta en el JavaScript).
interface ImportMetaEnv {
  /**
   * Dirección del backend, por ejemplo http://localhost:8088. Vacía o ausente: el front usa
   * los datos de demostración (MockDataSource) y funciona sin servidor.
   */
  readonly VITE_API_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
