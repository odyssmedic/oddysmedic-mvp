"""Lector mínimo de .xlsx con la biblioteca estándar de Python (sin openpyxl).

Un .xlsx es un zip con XML. Este módulo expone `hojas(ruta)`, que devuelve
{nombre_de_hoja: [fila, fila, ...]} con cada fila como lista de textos (celdas vacías = "").
Solo sirve para LEER y comparar el banco con lo que dice la API; no modifica nada.
"""
import re
import sys
import zipfile
import xml.etree.ElementTree as ET

NS = {"m": "http://schemas.openxmlformats.org/spreadsheetml/2006/main",
      "r": "http://schemas.openxmlformats.org/officeDocument/2006/relationships"}


def _columna(referencia: str) -> int:
    """'C7' -> 2 (índice de columna que empieza en 0)."""
    letras = re.match(r"[A-Z]+", referencia).group(0)
    indice = 0
    for letra in letras:
        indice = indice * 26 + (ord(letra) - 64)
    return indice - 1


def hojas(ruta: str) -> dict:
    with zipfile.ZipFile(ruta) as z:
        compartidas = []
        if "xl/sharedStrings.xml" in z.namelist():
            raiz = ET.fromstring(z.read("xl/sharedStrings.xml"))
            for si in raiz.findall("m:si", NS):
                compartidas.append("".join(t.text or "" for t in si.iter(f"{{{NS['m']}}}t")))
        libro = ET.fromstring(z.read("xl/workbook.xml"))
        relaciones = ET.fromstring(z.read("xl/_rels/workbook.xml.rels"))
        destino = {r.get("Id"): r.get("Target") for r in relaciones}
        resultado = {}
        for hoja in libro.find("m:sheets", NS):
            nombre = hoja.get("name")
            objetivo = destino[hoja.get(f"{{{NS['r']}}}id")].lstrip("/")
            archivo = objetivo if objetivo.startswith("xl/") else "xl/" + objetivo
            filas = []
            for fila in ET.fromstring(z.read(archivo)).iter(f"{{{NS['m']}}}row"):
                celdas = {}
                for c in fila.findall("m:c", NS):
                    valor = c.find("m:v", NS)
                    if c.get("t") == "s" and valor is not None:
                        texto = compartidas[int(valor.text)]
                    elif c.get("t") == "inlineStr":
                        texto = "".join(t.text or "" for t in c.iter(f"{{{NS['m']}}}t"))
                    else:
                        texto = valor.text if valor is not None else ""
                    celdas[_columna(c.get("r"))] = texto
                ancho = max(celdas) + 1 if celdas else 0
                filas.append([celdas.get(i, "") for i in range(ancho)])
            resultado[nombre] = filas
        return resultado


if __name__ == "__main__":
    for nombre, filas in hojas(sys.argv[1]).items():
        print(f"{nombre}: {len(filas) - 1} filas · columnas: {filas[0] if filas else []}")
