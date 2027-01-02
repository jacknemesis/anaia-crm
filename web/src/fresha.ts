// Fresha: su informe de pagos frente a las ventas registradas. Subirlo no crea
// ventas; cada una entra cuando una socia la aprueba.
import { h, api, pesos, tile, toast, sheet, empty, fechaLarga, seg, plural, diaCorto } from "./lib";
import { icon, estiloCuenta } from "./icons";
import { state, refrescar } from "./state";

interface Dia { fecha: string; cuenta: string; fresha: number; registrado: number; diferencia: number; estado: "cuadra" | "falta" | "hoy" | "revisar" | "sobra" }
interface Mes { dias: Dia[]; canjes: number; pagos: number; desde: string; hasta: string; subido: string; cerrado: boolean }
interface Pago { fecha: string; clienta: string; metodo: string; clase: string; cuenta: string; monto: number }

const nombres: Record<string, string> = { bancolombia: "Bancolombia", bold_datafono: "Datáfono", caja: "Efectivo", bold: "Bold cuenta", otros: "Otros" };
const nombre = (c: string) => nombres[c] ?? c;
const destinos: [string, string][] = [["bancolombia", "Bancolombia"], ["bold_datafono", "Datáfono"], ["caja", "Efectivo"]];

export const cargarFresha = (): Promise<Mes | null> => api<Mes>("GET", `/api/fresha?mes=${state.mes}`).catch(() => null);
export const porAprobar = (m: Mes | null) => m && !m.cerrado ? m.dias.filter((d) => d.estado === "falta").length : 0;

export function filaFresha(m: Mes | null) {
  const n = porAprobar(m);
  return h("div", {}, h("h2", { class: "sec" }, "Ventas de Fresha"),
    h("div", { class: "group" }, h("button", { class: "row", onclick: () => (location.hash = "#/conciliar/fresha") }, tile("scale", n ? "peach" : "mint"),
      h("div", { class: "txt" }, h("div", { class: "t" }, !m?.hasta ? "Subir el informe de pagos" : n ? `${plural(n, "venta", "ventas")} por aprobar` : "Comparar con Fresha"),
        h("div", { class: "s" }, m?.hasta ? `Informe del ${diaCorto(m.desde)} al ${diaCorto(m.hasta)}` : "Este mes todavía no tiene informe")), icon("right"))));
}

export function vistaFresha(m: Mes | null): Node[] {
  if (!m) return [h("div", { class: "group" }, empty("alert", "rose", "No se pudo leer", "Vuelve a entrar en un momento."))];
  const de = (...e: string[]) => m.dias.filter((d) => e.includes(d.estado));
  const lista = (titulo: string, ds: Dia[], nota = "") => ds.length ? [h("h2", { class: "sec" }, titulo), h("div", { class: "group" }, ds.map((d) => fila(d, m.cerrado))), nota ? h("p", { class: "foot" }, nota) : ""] : [];
  return [
    subir(m),
    ...lista("Faltan por registrar", de("falta"), m.cerrado ? "Este mes ya está cerrado: no se pueden aprobar ventas." : ""),
    ...lista("Revisar antes", de("revisar"), "El mes tiene ventas registradas de más en otra fecha o cuenta, y estas pueden ser las mismas. Por eso no se proponen. Si el informe no cubre todo el mes, sube el mes completo."),
    ...lista("Registrado de más frente a Fresha", de("sobra"), "Puede ser una propina, un recargo de Bold, varios días sumados en uno o un pago que cambió en Fresha."),
    ...lista("Hoy", de("hoy"), "Se pueden aprobar mañana, cuando el día haya terminado."),
    ...lista("Ya cuadran", de("cuadra")),
    m.canjes ? h("p", { class: "foot" }, `Aparte, ${pesos(m.canjes)} en canjes. No es plata que haya entrado en esas fechas.`) : "",
  ].filter((x) => x !== "") as Node[];
}

function fila(d: Dia, cerrado: boolean) {
  const [ic, col] = estiloCuenta[d.cuenta] ?? ["alert", "butter"];
  return h("button", { class: "row", onclick: () => abrir(d, cerrado) }, tile(ic, col),
    h("div", { class: "txt" }, h("div", { class: "t larga" }, `${nombre(d.cuenta)}, ${diaCorto(d.fecha)}`),
      h("div", { class: "s larga" }, d.estado === "cuadra" ? "Igual en los dos lados" : `Fresha ${pesos(d.fresha)}, registrado ${pesos(d.registrado)}`)),
    h("div", { class: "v" + (d.estado === "sobra" ? " neg" : "") }, pesos(d.estado === "cuadra" ? d.fresha : Math.abs(d.diferencia))), icon("right"));
}

async function abrir(d: Dia, cerrado: boolean) {
  let pagos: Pago[];
  try { pagos = await api("GET", `/api/fresha/pagos?fecha=${d.fecha}&cuenta=${d.cuenta}`); }
  catch (e: any) { return toast(e.message, true); }
  let destino = d.cuenta === "otros" ? "" : d.cuenta, close = () => {};
  const ok = h("button", { class: "pill primary big", onclick: async () => {
    if (!destino) return toast("Elige a qué cuenta entró.", true);
    ok.disabled = true;
    try {
      await api("POST", "/api/fresha/aprobar", { fecha: d.fecha, cuenta: d.cuenta, destino, monto: d.diferencia });
      toast("Venta registrada"); close(); refrescar();
    } catch (e: any) { toast(e.message, true); ok.disabled = false; }
  } }, `Registrar venta de ${pesos(d.diferencia)}`);
  close = sheet(`${nombre(d.cuenta)}, ${fechaLarga(d.fecha)}`, h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `Fresha tiene ${pesos(d.fresha)} y están registrados ${pesos(d.registrado)}.`),
    pagos.length ? h("div", { class: "group" }, pagos.map((p) => h("div", { class: "row plain" },
      h("div", { class: "txt" }, h("div", { class: "t" }, p.clienta || "Sin nombre"), h("div", { class: "s" }, p.clase === "reembolso" ? `Reembolso, ${p.metodo}` : p.metodo)),
      h("div", { class: "v" }, pesos(p.monto))))) : "",
    d.estado === "falta" && !cerrado ? [
      d.cuenta === "otros" ? [h("h2", { class: "sec" }, "¿A qué cuenta entró?"), seg(destinos, "", (v) => { destino = v; }, "Cuenta")] : "",
      ok] : ""));
}

// ---------- subir el informe ----------

function subir(m: Mes) {
  const archivo = h("input", { type: "file", accept: ".xlsx,.csv", hidden: true, onchange: async () => {
    const f = archivo.files?.[0];
    archivo.value = "";
    if (!f) return;
    boton.disabled = true;
    try {
      const fd = new FormData();
      fd.set("archivo", f);
      revisar(f, await api("POST", "/api/fresha/leer", fd));
    } catch (e: any) { toast(e.message, true); }
    boton.disabled = false;
  } });
  const boton = h("button", { class: "pill primary big", onclick: () => archivo.click() }, icon("download"), m.hasta ? "Subir un informe más reciente" : "Subir informe de Fresha");
  return h("section", { class: "subir" },
    h("p", { style: "margin-bottom:14px" }, m.hasta ? `${plural(m.pagos, "pago leído", "pagos leídos")}, del ${diaCorto(m.desde)} al ${diaCorto(m.hasta)}.` : "En Fresha entra a Informes, Finanzas, Transacciones de pago. Elige el mes completo y en Opciones descárgalo en Excel o CSV."),
    boton, archivo);
}

function revisar(f: File, r: { informe: { pagos: Pago[]; desde: string; hasta: string; avisos: string[] }; antes: { pagos: number; total: number } }) {
  const i = r.informe, total = new Map<string, number>();
  let canjes = 0;
  for (const p of i.pagos) if (p.clase === "canje") canjes += p.monto; else total.set(p.metodo, (total.get(p.metodo) ?? 0) + p.monto);
  const suma = [...total.values()].reduce((a, b) => a + b, 0);
  const linea = (k: string, v: string) => h("div", { class: "row plain" }, h("div", { class: "txt t" }, k), h("div", { class: "v" }, v));
  const aviso = (t: string) => h("div", { class: "alert" }, tile("info", "butter"), h("div", { class: "t" }, t));
  const avisos = [...i.avisos];
  if (i.pagos.length < r.antes.pagos) avisos.push(`Antes había ${plural(r.antes.pagos, "pago", "pagos")} en esas fechas y este archivo trae ${i.pagos.length}. Revisa que no tenga filtros puestos.`);
  let close = () => {};
  const ok = h("button", { class: "pill primary big", onclick: async () => {
    ok.disabled = true;
    try {
      const fd = new FormData();
      fd.set("archivo", f);
      await api("POST", "/api/fresha", fd);
      state.mes = i.hasta.slice(0, 7);
      toast("Informe comparado"); close(); refrescar();
    } catch (e: any) { toast(e.message, true); ok.disabled = false; }
  } }, "Comparar con lo registrado");
  close = sheet("Revisa el informe", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `${plural(i.pagos.length, "pago", "pagos")}, del ${diaCorto(i.desde)} al ${diaCorto(i.hasta)}. Estos totales deben ser los mismos del Resumen de pagos de Fresha.`),
    avisos.length ? h("div", { class: "group" }, avisos.map(aviso)) : "",
    h("div", { class: "group" }, [...total].sort((a, b) => b[1] - a[1]).map(([k, v]) => linea(k, pesos(v))), linea("Total", pesos(suma)), canjes ? linea("Canjes, aparte", pesos(canjes)) : ""),
    h("p", { class: "foot" }, r.antes.pagos ? "Reemplaza lo leído de Fresha en esas fechas. Las ventas registradas no cambian." : "No registra ventas. Después apruebas las que falten."),
    ok));
}
