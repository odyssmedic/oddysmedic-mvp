// Pantalla: entrada a la demo («/entrar»). TEMPORAL hasta la Tarea 4 (inicio de sesión real).
//
// Responsabilidad: presentación. En vez de un login, ofrece dos perfiles claros:
//   - «Entrar como Bruno»: un alumno con varias semanas de progreso.
//   - «Empezar como alumno nuevo»: un perfil vacío, para mostrar en vivo cómo el motor arranca
//     desde cero (se puede reiniciar desde el menú de la cuenta o desde el inicio).
// La identidad que se elige queda guardada en datos/identidad.ts; cuando exista el login real,
// esta pantalla se reemplaza por el formulario de acceso.
import { Navigate, useNavigate } from "react-router";
import { CompassLogo, Portrait } from "../components/comunes";
import { Consulta, ErrorDeCarga } from "../components/EstadoDeCarga";
import type { PerfilDeRetrato } from "../components/portraits";
import { useFuente } from "../datos/contexto";
import type { PerfilDemo } from "../datos/fuente";
import { useAccion, useConsulta } from "../hooks/useConsulta";

/** Cómo se dibuja cada perfil (Bruno es un joven; el alumno nuevo no tiene sexo ni edad definidos). */
const retratoDe: Record<PerfilDemo["perfil"], PerfilDeRetrato> = {
  bruno: { alias: "Bruno", sexo: "Masculino", edad: 28, unidad_edad: "Años" },
  nuevo: { alias: "Alumno nuevo" },
};

/** El texto del botón de cada perfil. */
const textoDelBoton: Record<PerfilDemo["perfil"], string> = {
  bruno: "Entrar como Bruno",
  nuevo: "Empezar como alumno nuevo",
};

export function EntradaPage() {
  const fuente = useFuente();
  const navegar = useNavigate();
  const entrada = fuente.entrada;
  const perfiles = useConsulta(
    () => entrada?.perfiles() ?? Promise.resolve({ perfiles: [] }),
    [entrada],
  );
  const entrar = useAccion(async (perfil: PerfilDemo["perfil"]) => {
    await entrada?.entrar(perfil);
    navegar("/inicio");
  });

  // Sin backend (la demo de Vercel) no hay perfiles que elegir: se entra directo.
  if (!entrada) return <Navigate replace to="/inicio" />;

  return (
    <main className="entrada-page">
      <header className="entrada-cabecera">
        <CompassLogo />
      </header>
      <div className="entrada-contenido">
        <h1>¿Con quién quieres entrar?</h1>
        <p className="entrada-lead">
          Esta demo no pide cuenta: elige un perfil. Bruno ya tiene historia; el alumno nuevo
          empieza de cero.
        </p>
        <Consulta consulta={perfiles} textoCargando="Preparando los perfiles…">
          {(datos) => (
            <ul className="entrada-opciones">
              {datos.perfiles.map((perfil) => (
                <li className="card entrada-opcion" key={perfil.perfil}>
                  <Portrait paciente={retratoDe[perfil.perfil]} />
                  <h2>{perfil.nombre}</h2>
                  <p>{perfil.descripcion}</p>
                  <button
                    className="button-link entrada-boton"
                    disabled={!perfil.disponible || entrar.enCurso}
                    onClick={() => void entrar.ejecutar(perfil.perfil)}
                    type="button"
                  >
                    {textoDelBoton[perfil.perfil]}
                  </button>
                  {!perfil.disponible && (
                    <p className="entrada-aviso">
                      Este perfil todavía no está preparado. Pide que ejecuten
                      <code> scripts/preparar_demo.sh</code>.
                    </p>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Consulta>
        {entrar.error && <ErrorDeCarga mensaje={entrar.error.message} />}
      </div>
    </main>
  );
}
