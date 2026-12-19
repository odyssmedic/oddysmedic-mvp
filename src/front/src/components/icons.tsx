// Iconos de línea, todos decorativos: el significado siempre va también en texto.
import type { ReactNode } from "react";

// La brújula del logo, sola. Toma el color del texto (currentColor); los acentos siguen siendo aguamarina.
export function CompassMark({ className = "brand-mark" }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 38 38" aria-hidden="true" focusable="false">
      <circle cx="19" cy="19" r="16.5" fill="none" stroke="currentColor" strokeWidth="2.2" />
      <path d="M19 7.5 24 21l-5 9.5L14 21l5-13.5Z" fill="currentColor" />
      <path d="m19 7.5 5 13.5-5-2.9V7.5Z" fill="#43D6BE" />
      <path d="M16.2 16.2h5.6v5.6h-5.6z" fill="#43D6BE" />
      <path d="M19 14.5v9M14.5 19h9" stroke="#1A1840" strokeWidth="1.4" />
    </svg>
  );
}

// Una sola onda de ECG: línea base, P, QRS, T y vuelta a la base.
export const heartbeatPath = "M0 16H20q4 -6 8 0H34l3 4 5 -20 5 24 4 -8H60q5 -8 10 0H80";

function Icon({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      className={`icon ${className}`}
      fill="none"
      focusable="false"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.8"
      viewBox="0 0 20 20"
    >
      {children}
    </svg>
  );
}

export function ArrowRightIcon() {
  return (
    <Icon className="icon-arrow">
      <path d="M4 10h11m-4.5-4.5L15 10l-4.5 4.5" />
    </Icon>
  );
}

export function ArrowLeftIcon() {
  return (
    <Icon>
      <path d="M16 10H5m4.5-4.5L5 10l4.5 4.5" />
    </Icon>
  );
}

export function CheckIcon() {
  return (
    <Icon>
      <path d="m4.5 10.5 3.5 3.5 7.5-8" />
    </Icon>
  );
}

export function ClockIcon() {
  return (
    <Icon>
      <circle cx="10" cy="10" r="7.5" />
      <path d="M10 5.8V10l2.8 1.8" />
    </Icon>
  );
}

export function RouteIcon() {
  return (
    <Icon>
      <circle cx="4.5" cy="14.5" r="1.8" />
      <circle cx="15.5" cy="5.5" r="1.8" />
      <path d="M6.3 14.5H12a2.5 2.5 0 0 0 0-5H8a2.5 2.5 0 0 1 0-5h5.7" />
    </Icon>
  );
}

export function ChevronIcon() {
  return (
    <Icon className="icon-chevron">
      <path d="m5.5 8 4.5 4.5L14.5 8" />
    </Icon>
  );
}

export function BookmarkIcon() {
  return (
    <Icon>
      <path d="M5.5 3.5h9a1 1 0 0 1 1 1V16.5L10 13l-5.5 3.5V4.5a1 1 0 0 1 1-1Z" />
    </Icon>
  );
}

export function InfoIcon() {
  return (
    <Icon>
      <circle cx="10" cy="10" r="7.5" />
      <path d="M10 9.2v4.3M10 6.4v.1" />
    </Icon>
  );
}

export function CompassIcon() {
  return (
    <Icon>
      <circle cx="10" cy="10" r="7.5" />
      <path d="m12.8 7.2-1.5 4.1-4.1 1.5 1.5-4.1 4.1-1.5Z" />
    </Icon>
  );
}

export function TrendIcon({ direction }: { direction: "up" | "down" | "flat" }) {
  return (
    <Icon className={`icon-trend ${direction}`}>
      {direction === "up" && <path d="M10 16V4.5M5 9.5l5-5 5 5" />}
      {direction === "down" && <path d="M10 4v11.5M5 10.5l5 5 5-5" />}
      {direction === "flat" && <path d="M4 10h12" />}
    </Icon>
  );
}

export function EyeIcon({ hidden }: { hidden: boolean }) {
  return (
    <Icon>
      <path d="M2.5 10S5.2 4.8 10 4.8 17.5 10 17.5 10 14.8 15.2 10 15.2 2.5 10 2.5 10Z" />
      <circle cx="10" cy="10" r="2.2" />
      {hidden && <path d="m3.5 16.5 13-13" />}
    </Icon>
  );
}

export function RestartIcon() {
  return (
    <Icon>
      <path d="M16 10a6 6 0 1 1-1.9-4.4M16 3.5v3.2h-3.2" />
    </Icon>
  );
}

export function FlaskIcon() {
  return (
    <Icon>
      <path d="M8 3.5h4M8.8 3.5v4.6L4.6 15a1.3 1.3 0 0 0 1.1 2h8.6a1.3 1.3 0 0 0 1.1-2l-4.2-6.9V3.5" />
      <path d="M6.6 12.4h6.8" />
    </Icon>
  );
}

function PillIcon() {
  return (
    <Icon>
      <rect height="7" rx="3.5" transform="rotate(-45 10 10)" width="15" x="2.5" y="6.5" />
      <path d="m7.6 7.6 4.8 4.8" />
    </Icon>
  );
}

function MagnifierIcon() {
  return (
    <Icon>
      <circle cx="8.8" cy="8.8" r="5.3" />
      <path d="m12.8 12.8 4 4" />
    </Icon>
  );
}

function ChartIcon() {
  return (
    <Icon>
      <path d="M3.5 3.5v13h13" />
      <path d="m6.5 12.5 3-3.5 2.5 2 3.5-4.5" />
    </Icon>
  );
}

function StethoscopeIcon() {
  return (
    <Icon>
      <path d="M5 3.5v4.5a3.5 3.5 0 0 0 7 0V3.5M3.8 3.5H6.2M10.8 3.5h2.4" />
      <path d="M8.5 11.5v1.2A3.3 3.3 0 0 0 11.8 16h.4a3.3 3.3 0 0 0 3.3-3.3V11" />
      <circle cx="15.5" cy="9.4" r="1.6" />
    </Icon>
  );
}

function ListIcon() {
  return (
    <Icon>
      <path d="M7.5 5h9M7.5 10h9M7.5 15h9" />
      <path d="M3.5 5h.1M3.5 10h.1M3.5 15h.1" />
    </Icon>
  );
}

/**
 * Un ícono por competencia, para reconocerla de un vistazo.
 *
 * Se elige por el NOMBRE de la competencia, no por su código: los códigos del banco (COM-0003)
 * no dicen nada, y así funciona igual con los datos de demostración y con la API.
 */
export function CompetencyIcon({ name }: { name: string }) {
  const nombre = name.toLowerCase();
  if (nombre.includes("interpret")) return <ChartIcon />;
  if (nombre.includes("terap") || nombre.includes("manejo") || nombre.includes("tratamiento"))
    return <PillIcon />;
  if (nombre.includes("prueba") || nombre.includes("selecci")) return <MagnifierIcon />;
  if (nombre.includes("diagn") || nombre.includes("formulaci")) return <StethoscopeIcon />;
  if (nombre.includes("prioriz")) return <ListIcon />;
  return <CompassIcon />;
}
