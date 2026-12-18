// Pantalla: la portada pública («/»).
//
// Solo presentación: no pide datos. Las especialidades «Muy pronto» son texto de marketing.
import type { ReactNode } from "react";
import { Link } from "react-router";
import { CompassLogo, CompassRose, Portrait } from "../components/comunes";
import type { PerfilDeRetrato } from "../components/portraits";
import { heartbeatPath } from "../components/icons";
import { useFuente } from "../datos/contexto";

const heroDonePath = "M74 380C150 380 130 250 250 250";

// La ruta es punteada: una máscara con el mismo trazo la revela. Luego late antes de la parada actual.
function HeroRoute() {
  return (
    <svg className="route" viewBox="0 0 640 480" fill="none" aria-hidden="true">
      <mask id="hero-route-reveal" maskUnits="userSpaceOnUse" x="0" y="0" width="640" height="480">
        <path
          className="hero-route-draw"
          d={heroDonePath}
          pathLength="1"
          stroke="white"
          strokeWidth="10"
        />
      </mask>
      <path
        className="hero-route-dashes"
        d={heroDonePath}
        mask="url(#hero-route-reveal)"
        stroke="#43D6BE"
        strokeWidth="3"
        strokeDasharray="7 8"
        strokeLinecap="round"
      />
      <path
        className="heartbeat-path"
        d={heartbeatPath}
        pathLength="1"
        transform="translate(250 234)"
      />
      <path
        d="M424 250C500 250 480 130 548 130"
        stroke="#8F8BC4"
        strokeWidth="3"
        strokeDasharray="7 8"
        strokeLinecap="round"
      />
      <circle cx="60" cy="380" r="15" fill="#43D6BE" />
      <path
        d="m53 380 5 5 10-11"
        stroke="#1A1840"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="560" cy="130" r="10" fill="white" stroke="#C9C6E3" strokeWidth="3" />
      <text x="60" y="420" textAnchor="middle">
        Diagnóstico
      </text>
      <text x="376" y="188" textAnchor="middle">
        Tratamiento
      </text>
      <text x="560" y="166" textAnchor="middle">
        Seguimiento
      </text>
    </svg>
  );
}

/** La paciente de la vista previa: la misma Elena (68 años) que se ve dentro de la aplicación. */
const ELENA: PerfilDeRetrato = { alias: "Elena", sexo: "Femenino", edad: 68, unidad_edad: "Años" };

/**
 * Un paciente de muestra para cada especialidad que aún no está disponible. Son figuras de la
 * portada, no pacientes del banco; llevan sexo y edad para que el retrato salga coherente.
 */
const PACIENTES_PROXIMOS: PerfilDeRetrato[] = [
  { alias: "Cardiología", sexo: "Masculino", edad: 58, unidad_edad: "Años" },
  { alias: "Neurología", sexo: "Femenino", edad: 45, unidad_edad: "Años" },
  { alias: "Emergencias", sexo: "Masculino", edad: 30, unidad_edad: "Años" },
];

function SpecialtyCard({
  title,
  description,
  patient,
  active = false,
}: {
  title: string;
  description: string;
  patient: PerfilDeRetrato;
  active?: boolean;
}) {
  const fuente = useFuente();
  const content = (
    <>
      <Portrait paciente={patient} />
      <div>
        <h3>{title}</h3>
        <p>{description}</p>
      </div>
    </>
  );
  // Solo la especialidad disponible lleva a algún sitio; las demás dicen «Muy pronto».
  return active ? (
    <Link className="specialty-card active" to={fuente.entrada ? "/entrar" : "/inicio"}>
      {content}
    </Link>
  ) : (
    <article className="specialty-card">{content}</article>
  );
}

function ButtonLink({ children, secondary = false }: { children: ReactNode; secondary?: boolean }) {
  // Con backend se entra por la pantalla de perfiles de la demo (TEMPORAL hasta la Tarea 4); sin
  // backend (la demo de Vercel) se va directo al inicio.
  const fuente = useFuente();
  return (
    <Link
      className={`button-link ${secondary ? "secondary" : ""}`}
      to={fuente.entrada ? "/entrar" : "/inicio"}
    >
      {children}
    </Link>
  );
}

export function LandingPage() {
  return (
    <main>
      <header className="topbar">
        <div className="nav-content">
          <Link aria-label="Ir al inicio" to="/">
            <CompassLogo />
          </Link>
          <nav aria-label="Navegación principal">
            <a href="#misiones">Misiones</a>
            <a href="#como-funciona">Cómo funciona</a>
          </nav>
          <div className="nav-actions">
            <ButtonLink secondary>Ingresar</ButtonLink>
            <ButtonLink>Crear cuenta</ButtonLink>
          </div>
        </div>
      </header>

      <section className="hero" id="como-funciona">
        <div className="hero-inner">
          <div className="hero-copy">
            <h1>Decide como en la consulta, caso a caso</h1>
            <p>
              Cada misión avanza por paradas: diagnóstico, tratamiento y seguimiento. El sistema
              aprende de tus respuestas y elige tu siguiente misión.
            </p>
            <ButtonLink>Empezar mi primera misión</ButtonLink>
          </div>
          <div className="case-map" aria-label="Vista previa de una misión" role="group">
            <div className="map-grid" />
            <CompassRose />
            <HeroRoute />
            <Portrait paciente={ELENA} className="hero-portrait" />
            <div className="case-card treatment-card">
              <span className="small-label">Ahora: tratamiento</span>
              <strong>Elena, 68 años, con cansancio persistente</strong>
              <span className="card-meta">Parada 2 de 3</span>
            </div>
          </div>
        </div>
      </section>

      <section className="specialties" id="misiones">
        <div className="section-inner">
          <h2>Elige por dónde empezar</h2>
          <div className="specialty-grid">
            {/* Antes decía «26 casos», escrito a mano. La cifra real está dentro, en Explorar. */}
            <SpecialtyCard title="Endocrinología" description="Disponible" patient={ELENA} active />
            <SpecialtyCard
              title="Cardiología"
              description="Muy pronto"
              patient={PACIENTES_PROXIMOS[0]}
            />
            <SpecialtyCard
              title="Neurología"
              description="Muy pronto"
              patient={PACIENTES_PROXIMOS[1]}
            />
            <SpecialtyCard
              title="Emergencias"
              description="Muy pronto"
              patient={PACIENTES_PROXIMOS[2]}
            />
          </div>
        </div>
      </section>
    </main>
  );
}
