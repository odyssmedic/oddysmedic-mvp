// Barras superiores: la de navegación del alumno y la «de foco» mientras juega un caso.
//
// Responsabilidad: dibujar la navegación. El nombre del alumno y «Reiniciar demo» salen de la
// fuente de datos: con backend no hay alumno con nombre (aún no hay inicio de sesión) ni datos
// que reiniciar.
import { useEffect, useId, useRef, useState } from "react";
import { Link, NavLink } from "react-router";
import { useFuente } from "../datos/contexto";
import { RUTA_MUNDOS } from "../datos/islas";
import { CompassLogo, Portrait } from "./comunes";
import type { PerfilDeRetrato } from "./portraits";
import { useReinicio } from "./reinicio";

/** El retrato del alumno invitado: no es un paciente, pero se dibuja con la misma función. */
const RETRATO_DEL_ALUMNO: PerfilDeRetrato = {
  alias: "Bruno",
  sexo: "Masculino",
  edad: 28,
  unidad_edad: "Años",
};

/** Quién es el alumno, para mostrarlo en la barra. TODO(auth): saldrá de la sesión. */
export function useAlumno() {
  const fuente = useFuente();
  return fuente.demo
    ? { nombre: "Bruno", detalle: "5.º año" }
    : { nombre: "Tú", detalle: "Invitado" };
}

/**
 * Menú de la cuenta. Es un menú desplegable, no un role="menu": sus enlaces se recorren con Tab
 * y Escape lo cierra.
 */
function AccountMenu({ compact = false }: { compact?: boolean }) {
  const alumno = useAlumno();
  const onReiniciar = useReinicio();
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    const closeOutside = (event: MouseEvent) => {
      if (!wrapRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setOpen(false);
      triggerRef.current?.focus();
    };
    document.addEventListener("mousedown", closeOutside);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("mousedown", closeOutside);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [open]);

  return (
    <div
      className="account"
      onBlur={(event) => {
        const next = event.relatedTarget;
        if (next && !event.currentTarget.contains(next)) setOpen(false);
      }}
      ref={wrapRef}
    >
      <button
        aria-controls={menuId}
        aria-expanded={open}
        aria-label={compact ? `${alumno.nombre}, ${alumno.detalle}` : undefined}
        className="account-trigger"
        onClick={() => setOpen((current) => !current)}
        ref={triggerRef}
        type="button"
      >
        <Portrait paciente={RETRATO_DEL_ALUMNO} />
        {!compact && (
          <span className="account-name">
            <strong>{alumno.nombre}</strong>
            <small>{alumno.detalle}</small>
          </span>
        )}
        <svg aria-hidden="true" className="account-chevron" fill="none" viewBox="0 0 12 12">
          <path d="m3 4.5 3 3 3-3" stroke="currentColor" strokeLinecap="round" strokeWidth="1.6" />
        </svg>
      </button>
      <div className={`account-menu ${open ? "open" : ""}`} id={menuId}>
        <Link onClick={() => setOpen(false)} to="/progreso">
          Mi progreso
        </Link>
        {onReiniciar && (
          <button
            onClick={() => {
              setOpen(false);
              onReiniciar();
            }}
            type="button"
          >
            Reiniciar demo
          </button>
        )}
        <Link to="/">Salir</Link>
      </div>
    </div>
  );
}

const pestanas = [
  { id: "inicio", label: "Inicio", to: "/inicio" },
  { id: "explorar", label: "Explorar", to: RUTA_MUNDOS },
  { id: "progreso", label: "Mi progreso", to: "/progreso" },
];

/**
 * La barra del alumno. NavLink marca la pestaña activa sola, según la ruta. En las pantallas de
 * un caso no hay pestaña activa.
 */
export function LoggedTopbar({
  territorio,
}: {
  /** El chip del territorio actual: a dónde lleva y cómo se llama. */
  territorio?: { nombre: string; ruta: string };
}) {
  return (
    <header className="topbar logged-topbar">
      <div className="nav-content">
        <Link aria-label="Ir al inicio" to="/inicio">
          <CompassLogo />
        </Link>
        <nav aria-label="Navegación principal" className="logged-nav">
          {pestanas.map((pestana) => (
            <NavLink
              className={({ isActive }) => (isActive ? "active" : "")}
              end={pestana.id !== "explorar"}
              key={pestana.id}
              to={pestana.to}
            >
              {pestana.label}
            </NavLink>
          ))}
        </nav>
        <div className="topbar-right">
          {territorio && (
            <Link className="territory-chip" to={territorio.ruta}>
              <span aria-hidden="true" />
              {territorio.nombre}
            </Link>
          )}
          <AccountMenu />
        </div>
      </div>
    </header>
  );
}

/** La barra mientras se juega un caso: logo, título del caso y salir. */
export function FocusTopbar({ titulo }: { titulo: string }) {
  return (
    <header className="focus-topbar">
      <div className="focus-nav">
        <Link aria-label="Ir al inicio" to="/inicio">
          <CompassLogo />
        </Link>
        <span title={titulo}>{titulo}</span>
        <div className="focus-actions">
          <Link to="/inicio">Salir</Link>
          <AccountMenu compact />
        </div>
      </div>
    </header>
  );
}
