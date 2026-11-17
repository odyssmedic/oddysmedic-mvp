// Configuración de Playwright (pruebas de extremo a extremo en un navegador real).
//
// Hay dos «proyectos»:
//   - demo: levanta el front solo, con los datos de demostración (sin backend). Aquí vive la prueba de
//           navegación sin recargas.
//   - api:  usa el front y el backend ya levantados con docker compose (ver README de la raíz).
//           Solo se ejecuta si se define E2E_FRONT_URL; así `pnpm test:e2e` funciona sin backend.
import { defineConfig, devices } from "@playwright/test";

const PUERTO_DEMO = 4173;
const urlFrontConApi = process.env.E2E_FRONT_URL;

export default defineConfig({
  testDir: "./e2e",
  // Un fallo en CI no debe pasar por un `test.only` olvidado.
  forbidOnly: Boolean(process.env.CI),
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  use: {
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "demo",
      testMatch: /demo[\\/].*\.spec\.ts/,
      use: { ...devices["Desktop Chrome"], baseURL: `http://localhost:${PUERTO_DEMO}` },
    },
    ...(urlFrontConApi
      ? [
          {
            name: "api",
            testMatch: /api[\\/].*\.spec\.ts/,
            use: { ...devices["Desktop Chrome"], baseURL: urlFrontConApi },
          },
        ]
      : []),
  ],
  webServer: {
    // El puerto se pasa por PORT porque vite.config.ts lo lee de ahí (con strictPort).
    // VITE_API_URL vacío fuerza los datos de demostración aunque exista un .env local.
    command: "node node_modules/vite/bin/vite.js",
    env: { PORT: String(PUERTO_DEMO), VITE_API_URL: "" },
    url: `http://localhost:${PUERTO_DEMO}`,
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
});
