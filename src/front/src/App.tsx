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
import { Navigate, Outlet, Route, Routes, useLocation, useNavigate } from "react-router";
import { AvisoDeServidor } from "./components/AvisoDeServidor";
import { ContextoDeReinicio } from "./components/reinicio";
import { useFuente } from "./datos/contexto";
import { EVENTO_IDENTIDAD_PERDIDA } from "./datos/identidad";
import { RUTA_MUNDOS } from "./datos/islas";
import { CargaPage } from "./pages/admin/CargaPage";
import { Cargando } from "./components/EstadoDeCarga";
import { useConsulta } from "./hooks/useConsulta";
import { BienvenidaPage } from "./pages/BienvenidaPage";
import { EntradaPage } from "./pages/EntradaPage";
import { MissionsPage, TerritoriesPage, WorldsPage } from "./pages/ExplorarPages";
import { StudentHome } from "./pages/InicioPage";
import { JugarPage } from "./pages/JugarPage";
import { LandingPage } from "./pages/LandingPage";
import { MisionPage } from "./pages/MisionPage";
import { ProgressPage } from "./pages/ProgresoPage";
import { ResultadoPage } from "./pages/ResultadoPage";

/** Título de la pestaña del navegador según la ruta. */
function tituloDe(ruta: string) {
  if (ruta === "/entrar") return "Entrar";
  if (ruta === "/inicio") return "Inicio";
  if (ruta === "/bienvenida") return "Bienvenida";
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

/**
 * Protege las pantallas del alumno: con backend, si aún no se eligió un perfil (o el servidor ya no
 * conoce al estudiante, por ejemplo tras reiniciar la base) se vuelve a la pantalla de entrada.
 * TEMPORAL hasta la Tarea 4: con el login real, esta comprobación pasa a ser «¿hay sesión?».
 */
function RequiereAlumno() {
  const fuente = useFuente();
  const navegar = useNavigate();
  useEffect(() => {
    const volver = () => navegar("/entrar", { replace: true });
    window.addEventListener(EVENTO_IDENTIDAD_PERDIDA, volver);
    return () => window.removeEventListener(EVENTO_IDENTIDAD_PERDIDA, volver);
  }, [navegar]);
  if (fuente.entrada && !fuente.entrada.hayAlumno()) return <Navigate replace to="/entrar" />;
  return <Outlet />;
}

/**
 * El inicio del alumno. Un alumno nuevo pasa antes por la bienvenida (D-48): el servidor dice si está
 * pendiente, y solo entonces se desvía; si ya la vio (o la omitió) entra directo.
 */
function InicioConBienvenida() {
  const fuente = useFuente();
  const estado = useConsulta(() => fuente.estadoDelAlumno(), [fuente]);
  if (estado.estado === "cargando") return <Cargando />;
  if (estado.estado === "listo" && estado.datos.bienvenida_pendiente)
    return <Navigate replace to="/bienvenida" />;
  return <StudentHome />;
}

export default function App() {
  const fuente = useFuente();
  const ubicacion = useLocation();
  // Cambiar esta clave vuelve a montar todas las pantallas: así «Reiniciar demo» no recarga.
  const [vuelta, setVuelta] = useState(0);
  // Con la demo sin backend, «Reiniciar demo» borra lo jugado en el navegador. Con backend,
  // «Reiniciar este perfil» (solo el perfil nuevo) borra su progreso en el servidor. En ambos
  // casos se vuelven a montar las pantallas, sin recargar la página.
  const reiniciar = fuente.demo
    ? () => {
        fuente.demo?.reiniciar();
        setVuelta((n) => n + 1);
      }
    : fuente.entrada
      ? () => {
          const volverAMontar = () => setVuelta((n) => n + 1);
          fuente.entrada?.reiniciar().then(volverAMontar, volverAMontar);
        }
      : null;

  return (
    <ContextoDeReinicio.Provider value={reiniciar}>
      <RouteEffects />
      {/* Solo con backend: avisa mientras el servidor gratis despierta. */}
      {import.meta.env.VITE_API_URL && (
        <AvisoDeServidor urlDeLaApi={import.meta.env.VITE_API_URL} />
      )}
      {/* Un fundido corto al cambiar de pantalla (la clave es la ruta: dentro de /sesion/:id, pasar de
          parada no vuelve a animar). */}
      <div className="transicion-de-pantalla" key={`${vuelta}:${ubicacion.pathname}`}>
        <Routes key={vuelta}>
          <Route element={<LandingPage />} path="/" />
          <Route element={<EntradaPage />} path="/entrar" />
          {/* Las pantallas del alumno exigen haber elegido un perfil (ver RequiereAlumno). */}
          <Route element={<RequiereAlumno />}>
            <Route element={<InicioConBienvenida />} path="/inicio" />
            <Route element={<BienvenidaPage />} path="/bienvenida" />
            <Route element={<WorldsPage />} path={RUTA_MUNDOS} />
            <Route element={<TerritoriesPage />} path={`${RUTA_MUNDOS}/:mundo`} />
            <Route element={<MissionsPage />} path={`${RUTA_MUNDOS}/:mundo/:territorio`} />
            <Route element={<MisionPage />} path="/mision/:id" />
            <Route element={<JugarPage />} path="/sesion/:id" />
            <Route element={<ResultadoPage />} path="/sesion/:id/resultado" />
            <Route element={<ProgressPage />} path="/progreso" />
          </Route>
          {/*
          Pantalla de administración. No aparece en ninguna navegación: solo se entra escribiendo
          la ruta. TODO(auth): proteger esta ruta cuando exista el rol de administrador (ver
          pages/admin/CargaPage.tsx).
        */}
          <Route element={<CargaPage />} path="/admin/carga" />
          {/* Una ruta desconocida vuelve a la portada. */}
          <Route element={<Navigate replace to="/" />} path="*" />
        </Routes>
      </div>
    </ContextoDeReinicio.Provider>
  );
}
