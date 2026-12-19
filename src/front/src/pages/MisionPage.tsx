// Pantalla: ficha de una misión antes de empezarla («/mision/:id»).
//
// Responsabilidad: presentación. Muestra al paciente con lo que su variante inicial permite ver,
// la ruta de paradas y las competencias que practica. «Empezar misión» pide a la fuente que inicie
// la sesión (el motor fija ahí las variantes) y lleva a jugarla.
import { useState, type CSSProperties } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { CompetencyStatus, DevDataToggle, Portrait } from "../components/comunes";
import { Consulta, ErrorDeCarga } from "../components/EstadoDeCarga";
import { AvisoDeContinuacion, IndicadorDeDiagnostico } from "../components/experiencia";
import { ClockIcon, CompetencyIcon, RouteIcon } from "../components/icons";
import { LoggedTopbar } from "../components/Topbar";
import { useFuente } from "../datos/contexto";
import type { MisionDetalle } from "../datos/fuente";
import { useAccion, useConsulta } from "../hooks/useConsulta";
import { formatDuration, pacienteConEdad } from "../utilidades/formato";
import { rutaDelTerritorioDe } from "./ExplorarPages";

/** «Probar como»: solo existe en la demo sin backend. */
function SelectorDeAlumno({ alActualizar }: { alActualizar: () => void }) {
  const fuente = useFuente();
  const [actual, setActual] = useState(() => fuente.demo?.alumnoActual() ?? "");
  if (!fuente.demo) return null;
  const { alumnos, elegirAlumno } = fuente.demo;
  return (
    <div className="demo-learner">
      <span className="demo-learner-tag">Demo</span>
      <span id="demo-learner-label">Probar como:</span>
      <div aria-labelledby="demo-learner-label" className="demo-learner-options" role="radiogroup">
        {alumnos.map((alumno) => (
          <label className={actual === alumno.id ? "active" : ""} key={alumno.id}>
            <input
              checked={actual === alumno.id}
              className="sr-only"
              name="demo-learner"
              onChange={() => {
                elegirAlumno(alumno.id);
                setActual(alumno.id);
                alActualizar();
              }}
              type="radio"
            />
            {alumno.nombre}
          </label>
        ))}
      </div>
    </div>
  );
}

function FichaDeMision({
  detalle,
  alActualizar,
}: {
  detalle: MisionDetalle;
  alActualizar: () => void;
}) {
  const fuente = useFuente();
  const navegar = useNavigate();
  const { mision } = detalle;
  const iniciar = useAccion(() => fuente.iniciarSesion(mision.id));
  // La edad ya va junto al nombre («Elena, 68 años»); aquí solo lo demás.
  const datosVisibles = [
    mision.paciente.sexo === "Femenino"
      ? "Mujer"
      : mision.paciente.sexo === "Masculino"
        ? "Hombre"
        : mision.paciente.sexo,
    mision.paciente.contexto_asistencial,
  ].filter((dato): dato is string => Boolean(dato));

  async function empezar() {
    const sesion = await iniciar.ejecutar();
    if (sesion) navegar(`/sesion/${sesion.id}`);
  }

  return (
    <>
      <p className="breadcrumb">
        {mision.territorio.nombre} / {mision.titulo_publico}
      </p>
      <header className="patient-card">
        <Portrait paciente={mision.paciente} />
        <div className="patient-card-body">
          {detalle.diagnostico && <IndicadorDeDiagnostico etapa={detalle.diagnostico} />}
          <h1>{mision.titulo_publico}</h1>
          <p className="patient-name">{pacienteConEdad(mision.paciente)}</p>
          {mision.paciente.motivo_consulta && (
            <div className="patient-story">
              <span>Motivo de consulta</span>
              <p>{mision.paciente.motivo_consulta}</p>
            </div>
          )}
          {datosVisibles.length > 0 && (
            <ul className="patient-chips">
              {datosVisibles.map((dato) => (
                <li key={dato}>{dato}</li>
              ))}
            </ul>
          )}
          <AvisoDeContinuacion mision={mision} />
          <div className="patient-tags">
            <span className="patient-tag">Paciente ficticio</span>
            <span className="patient-tag">Contenido sin validación médica</span>
          </div>
        </div>
        <div className="case-start">
          {mision.paradas > 0 ? (
            <button
              className="button-link case-start-button"
              disabled={iniciar.enCurso}
              onClick={empezar}
              type="button"
            >
              {iniciar.enCurso ? "Preparando la misión…" : "Empezar misión"}
            </button>
          ) : (
            <button className="mission-soon" disabled type="button">
              Disponible muy pronto
            </button>
          )}
          {iniciar.error && <ErrorDeCarga mensaje={iniciar.error.message} />}
          <ul className="case-meta">
            {mision.tiempo_estimado_s > 0 && (
              <li>
                <ClockIcon />
                Unos {formatDuration(mision.tiempo_estimado_s)}
              </li>
            )}
            <li>
              <RouteIcon />
              {detalle.paradas.length} paradas
            </li>
          </ul>
          <Link className="case-start-back" to="/inicio">
            Volver al inicio
          </Link>
        </div>
      </header>
      <div className="case-details">
        <section className="case-intro-section route-section">
          <h2>Tu ruta</h2>
          <div
            className="case-route"
            aria-label="Ruta de la misión"
            style={{ "--paradas": detalle.paradas.length } as CSSProperties}
          >
            <div className="case-route-line" />
            {detalle.paradas.map((parada) => (
              <div className="case-route-stop" key={parada.orden}>
                <span className="case-route-dot" />
                <strong>{parada.titulo}</strong>
                <small>Parada {parada.orden}</small>
              </div>
            ))}
          </div>
        </section>
        {detalle.competencias.length > 0 && (
          <section className="case-intro-section practice-section">
            <h2>Qué vas a practicar</h2>
            <p className="practice-lead">
              Las competencias que trabajarás en esta misión y cómo vas en cada una.
            </p>
            <ul className="practice-chips">
              {detalle.competencias.map((competencia) => (
                <li key={competencia.codigo}>
                  <CompetencyIcon name={competencia.nombre} />
                  <span title={competencia.nombre}>{competencia.nombre}</span>
                  <CompetencyStatus competency={competencia} />
                </li>
              ))}
            </ul>
          </section>
        )}
        <div className="case-info-strip">
          <p>Puedes responder «No sé»: también nos ayuda a elegir tu siguiente misión.</p>
        </div>
      </div>
      <SelectorDeAlumno alActualizar={alActualizar} />
    </>
  );
}

export function MisionPage() {
  const fuente = useFuente();
  const { id = "" } = useParams();
  const detalle = useConsulta(() => fuente.mision(id), [fuente, id]);
  return (
    <div className="case-intro-page">
      <LoggedTopbar
        territorio={
          detalle.estado === "listo"
            ? {
                nombre: detalle.datos.mision.territorio.nombre,
                ruta: rutaDelTerritorioDe(detalle.datos.mision),
              }
            : undefined
        }
      />
      <main className="case-intro">
        <Consulta consulta={detalle} textoCargando="Cargando la misión…">
          {(datos) => <FichaDeMision alActualizar={detalle.recargar} detalle={datos} />}
        </Consulta>
        <DevDataToggle />
      </main>
    </div>
  );
}
