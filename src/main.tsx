// Punto de entrada del front: monta la aplicación con su router y su fuente de datos.
import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router";
import App from "./App";
import { crearFuente, ProveedorDeFuente } from "./datos/contexto";
import "./index.css";

// Una sola fuente para toda la vida de la página: la API si hay VITE_API_URL, la demo si no.
const fuente = crearFuente();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    {/* BrowserRouter intercepta la navegación: cambiar de ruta no recarga el documento. */}
    <BrowserRouter>
      <ProveedorDeFuente fuente={fuente}>
        <App />
      </ProveedorDeFuente>
    </BrowserRouter>
  </React.StrictMode>,
);
