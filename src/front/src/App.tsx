// La aplicación: rutas y nada más.
//
// Capas del front (de abajo arriba):
//
//   api/          cliente HTTP tipado, generado desde docs/openapi.yaml
//   datos/        FuenteDeDatos y sus dos implementaciones (API real y demo sin backend)
//   hooks/        useConsulta y useAccion: estados de carga, error y listo
//   components/   piezas de presentación reutilizables
//   pages/        una pantalla por ruta; solo presentación
//
// Este archivo decide qué pantalla corresponde a cada ruta. Antes también tenía todas las
// pantallas y los datos (3 100 líneas); ver docs/PLAN.md.
import { useEffect, useState } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router";
import { ContextoDeReinicio } from "./components/reinicio";
import { useFuente } from "./datos/contexto";
import { RUTA_MUNDOS } from "./datos/islas";
import { CargaPage } from "./pages/admin/CargaPage";
import { MissionsPage, TerritoriesPage, WorldsPage } from "./pages/ExplorarPages";
import { StudentHome } from "./pages/InicioPage";
import { JugarPage } from "./pages/JugarPage";
import { LandingPage } from "./pages/LandingPage";
import { MisionPage } from "./pages/MisionPage";
import { ProgressPage } from "./pages/ProgresoPage";
import { ResultadoPage } from "./pages/ResultadoPage";

/** Título de la pestaña del navegador según la ruta. */
function tituloDe(ruta: string) {
  if (ruta === "/inicio") return "Inicio";
  if (ruta === "/progreso") return "Tu progreso";
  if (ruta.startsWith("/admin")) return "Carga del banco";
  if (ruta.startsWith(RUTA_MUNDOS)) return "Explorar";
  if (ruta.endsWith("/resultado")) return "Resultado de la misión";
  if (ruta.startsWith("/sesion")) return "Misión en curso";
  if (ruta.startsWith("/mision")) return "Misión";
  return "";
}

/** Al cambiar de ruta: título del documento y scroll arriba, como hacía la recarga completa. */
function RouteEffects() {
  const { pathname } = useLocation();
  useEffect(() => {
    const titulo = tituloDe(pathname);
    document.title = titulo ? `${titulo} · OddysMedic` : "OddysMedic";
    window.scrollTo(0, 0);
  }, [pathname]);
  return null;
}

export default function App() {
  const fuente = useFuente();
  // Cambiar esta clave vuelve a montar todas las pantallas: así «Reiniciar demo» no recarga.
  const [vuelta, setVuelta] = useState(0);
  const reiniciar = fuente.demo
    ? () => {
        fuente.demo?.reiniciar();
        setVuelta((n) => n + 1);
      }
    : null;

  return (
    <ContextoDeReinicio.Provider value={reiniciar}>
      <RouteEffects />
      <Routes key={vuelta}>
        <Route element={<LandingPage />} path="/" />
        <Route element={<StudentHome />} path="/inicio" />
        <Route element={<WorldsPage />} path={RUTA_MUNDOS} />
        <Route element={<TerritoriesPage />} path={`${RUTA_MUNDOS}/:mundo`} />
        <Route element={<MissionsPage />} path={`${RUTA_MUNDOS}/:mundo/:territorio`} />
        <Route element={<MisionPage />} path="/mision/:id" />
        <Route element={<JugarPage />} path="/sesion/:id" />
        <Route element={<ResultadoPage />} path="/sesion/:id/resultado" />
        <Route element={<ProgressPage />} path="/progreso" />
        {/*
          Pantalla de administración. No aparece en ninguna navegación: solo se entra escribiendo
          la ruta. TODO(auth): proteger esta ruta cuando exista el rol de administrador (ver
          pages/admin/CargaPage.tsx).
        */}
        <Route element={<CargaPage />} path="/admin/carga" />
        {/* Una ruta desconocida vuelve a la portada. */}
        <Route element={<Navigate replace to="/" />} path="*" />
      </Routes>
    </ContextoDeReinicio.Provider>
  );
}
