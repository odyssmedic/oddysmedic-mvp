// Pantallas de Explorar: Mundo → Territorio → Misiones.
//
// Responsabilidad: presentación. Cada pantalla pide sus datos a la fuente con useConsulta y
// dibuja los estados de carga, error y vacío. Las misiones se muestran con su título público:
// nunca el tema ni el diagnóstico (contrato de visibilidad).
import { useState } from "react";
import { Link, useParams } from "react-router";
import { MapaMundos } from "../components/MapaMundos";
import {
  DevDataToggle,
  Migas,
  Portrait,
  StopMark,
  estadoDeMarca,
  type Nivel,
} from "../components/comunes";
import { Consulta, Vacio } from "../components/EstadoDeCarga";
import { AvisoDeContinuacion } from "../components/experiencia";
import { CheckIcon, ClockIcon, CompassIcon, RouteIcon } from "../components/icons";
import { LoggedTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type { Mision } from "../datos/fuente";
import {
  islasDeMundos,
  islasDeTerritorios,
  RUTA_MUNDOS,
  rutaDeMundo,
  rutaDeTerritorio,
} from "../datos/islas";
import { useConsulta } from "../hooks/useConsulta";
import { formatDuration, pacienteConEdad } from "../utilidades/formato";

const nivelMundos: Nivel = { nombre: "Mundos", href: RUTA_MUNDOS };

/** Primer nivel: el mapa de mundos. No hay nivel anterior, así que no lleva migas. */
export function WorldsPage() {
  const fuente = useFuente();
  const mundos = useConsulta(() => fuente.mundos(), [fuente]);
  return (
    <div className="student-page">
      <LoggedTopbar />
      <main className="worlds-main">
        <Consulta consulta={mundos} textoCargando="Cargando los mundos…">
          {(datos) =>
            datos.mundos.length === 0 ? (
              <Vacio>
                Todavía no hay mundos. Cuando se cargue el banco de casos aparecerán aquí.
              </Vacio>
            ) : (
              <MapaMundos
                islas={islasDeMundos(datos)}
                subtitulo="Explora especialidades y avanza por sus territorios."
                titulo="Tus mundos"
              />
            )
          }
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}

/** Segundo nivel: los territorios de un mundo. */
export function TerritoriesPage() {
  const fuente = useFuente();
  const { mundo = "" } = useParams();
  const territorios = useConsulta(() => fuente.territorios(mundo), [fuente, mundo]);
  return (
    <div className="student-page">
      <LoggedTopbar />
      <main className="worlds-main">
        <Consulta consulta={territorios} textoCargando="Cargando los territorios…">
          {(datos) => (
            <>
              <Migas niveles={[nivelMundos, { nombre: datos.mundo.nombre }]} />
              {datos.territorios.length === 0 ? (
                <Vacio>Este mundo todavía no tiene territorios.</Vacio>
              ) : (
                <MapaMundos
                  islas={islasDeTerritorios(datos)}
                  subtitulo="Elige un territorio para practicar sus misiones."
                  titulo={datos.mundo.nombre}
                />
              )}
            </>
          )}
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}

const etiquetaDeEstado = {
  Completada: "Completada",
  Recomendada: "Recomendada para ti",
  Disponible: "Disponible",
} as const;
const claseDeEstado = {
  Completada: "completed",
  Recomendada: "recommended",
  Disponible: "available",
} as const;

/** Una misión de la lista: título público, paciente, paradas, tiempo y qué se puede hacer. */
export function MissionCard({ mission }: { mission: Mision }) {
  const paradas = mission.paradas || mission.marcas.length;
  const jugable = mission.paradas > 0;
  const headingId = `mision-${mission.id}`;
  return (
    <li className={`mission-card ${claseDeEstado[mission.estado]}`}>
      <article aria-labelledby={headingId}>
        <div className="mission-head">
          <Portrait paciente={mission.paciente} />
          <div className="mission-title">
            <h3 id={headingId}>{mission.titulo_publico}</h3>
            <p>{pacienteConEdad(mission.paciente)}</p>
          </div>
          <span className="mission-state">
            {mission.estado === "Completada" && <CheckIcon />}
            {mission.estado === "Recomendada" && <CompassIcon />}
            {etiquetaDeEstado[mission.estado]}
          </span>
        </div>
        <AvisoDeContinuacion mision={mission} />
        {mission.estado === "Recomendada" && mission.motivo && (
          <p className="mission-reason">
            <CompassIcon />
            Te lo sugerimos porque {mission.motivo}.
          </p>
        )}
        <div className="mission-foot">
          {paradas > 0 && (
            <ul className="mission-meta">
              <li>
                <RouteIcon />
                {paradas} paradas
              </li>
              {mission.tiempo_estimado_s > 0 && (
                <li>
                  <ClockIcon />~{formatDuration(mission.tiempo_estimado_s)}
                  <span className="sr-only"> estimados</span>
                </li>
              )}
            </ul>
          )}
          {mission.marcas.length > 0 && (
            <div aria-label="Resultado de cada parada" className="mission-route" role="group">
              {mission.marcas.map((marca, index) => (
                <span className={`recent-mark ${estadoDeMarca(marca)}`} key={index}>
                  <StopMark marca={marca} />
                </span>
              ))}
            </div>
          )}
          <div className="mission-action">
            {mission.ultima_sesion_id ? (
              <>
                <Link
                  className="button-link case-start-button"
                  to={`/sesion/${mission.ultima_sesion_id}/resultado`}
                >
                  Ver resultado
                </Link>
                {jugable && (
                  <Link className="mission-link" to={`/mision/${mission.id}`}>
                    Volver a jugar
                  </Link>
                )}
              </>
            ) : jugable ? (
              <Link
                className={`button-link ${mission.estado === "Recomendada" ? "next-case-button" : "case-start-button"}`}
                to={`/mision/${mission.id}`}
              >
                Empezar misión
              </Link>
            ) : (
              <button className="mission-soon" disabled type="button">
                Disponible muy pronto
              </button>
            )}
          </div>
        </div>
      </article>
    </li>
  );
}

type FiltroDeMisiones = "todas" | "por-hacer" | "hechas";

/**
 * Selector «Todas · Por hacer · Hechas» de la lista de misiones, con el número de cada grupo. Las
 * hechas quedan al final de la lista; con el filtro se ven (o se ocultan) sin tener que bajar.
 */
function FiltroDeLaLista({
  actual,
  cuentas,
  alCambiar,
}: {
  actual: FiltroDeMisiones;
  cuentas: Record<FiltroDeMisiones, number>;
  alCambiar: (filtro: FiltroDeMisiones) => void;
}) {
  const opciones: Array<[FiltroDeMisiones, string]> = [
    ["todas", "Todas"],
    ["por-hacer", "Por hacer"],
    ["hechas", "Hechas"],
  ];
  return (
    <div aria-label="Filtrar misiones" className="mission-filter" role="group">
      {opciones.map(([valor, texto]) => (
        <button
          aria-pressed={actual === valor}
          className={actual === valor ? "active" : ""}
          key={valor}
          onClick={() => alCambiar(valor)}
          type="button"
        >
          {texto} <span>{cuentas[valor]}</span>
        </button>
      ))}
    </div>
  );
}

/** La lista de misiones de un territorio con su filtro. */
function ListaDeMisiones({ misiones }: { misiones: Mision[] }) {
  const [filtro, setFiltro] = useState<FiltroDeMisiones>("todas");
  const hechas = misiones.filter(({ estado }) => estado === "Completada");
  const porHacer = misiones.filter(({ estado }) => estado !== "Completada");
  const visibles = { todas: misiones, "por-hacer": porHacer, hechas }[filtro];
  return (
    <>
      <FiltroDeLaLista
        actual={filtro}
        alCambiar={setFiltro}
        cuentas={{ todas: misiones.length, "por-hacer": porHacer.length, hechas: hechas.length }}
      />
      {visibles.length === 0 ? (
        <Vacio>
          {filtro === "hechas"
            ? "Todavía no completaste ninguna misión."
            : "¡Completaste todas las misiones de este territorio!"}
        </Vacio>
      ) : (
        <ul className="mission-list">
          {visibles.map((mision) => (
            <MissionCard key={mision.id} mission={mision} />
          ))}
        </ul>
      )}
    </>
  );
}

/** Tercer nivel: las misiones de un territorio. */
export function MissionsPage() {
  const fuente = useFuente();
  const { mundo = "", territorio = "" } = useParams();
  const misiones = useConsulta(() => fuente.misiones(territorio), [fuente, territorio]);
  return (
    <div className="student-page">
      <LoggedTopbar />
      <main className="explore-main">
        <Consulta consulta={misiones} textoCargando="Cargando las misiones…">
          {(datos) => (
            <>
              <Migas
                niveles={[
                  nivelMundos,
                  { nombre: datos.mundo.nombre, href: rutaDeMundo(datos.mundo.codigo || mundo) },
                  { nombre: datos.territorio.nombre },
                ]}
              />
              <header className="explore-head">
                <h1>{datos.territorio.nombre}</h1>
                <p>
                  Misiones para practicar decisiones clínicas. No te adelantamos el diagnóstico: lo
                  descubres en cada misión.
                </p>
              </header>
              <section aria-labelledby="missions-title" className="explore-missions">
                <h2 id="missions-title">Misiones</h2>
                {datos.misiones.length === 0 ? (
                  <Vacio>Este territorio todavía no tiene misiones.</Vacio>
                ) : (
                  <ListaDeMisiones misiones={datos.misiones} />
                )}
              </section>
            </>
          )}
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}

/** Ruta al territorio de una misión (para el chip de la barra superior). */
export function rutaDelTerritorioDe(mision: Mision) {
  return rutaDeTerritorio(mision.mundo.codigo, mision.territorio.codigo);
}
