// Movimientos del mes contable, agrupados por día como en la app de Wallet.
import { h, api, pesos, tile, selectorMes, seg, fechaLarga, sheet, empty, nombreMes, toast } from "./lib";
import { estiloTipo } from "./icons";
import { state, refrescar, esSocia } from "./state";

type Filtro = "todo" | "ventas" | "gastos" | "otros";
let filtro: Filtro = "todo";

const grupo = (t: string): Filtro =>
  t === "venta" || t === "abono" || t === "devolucion" || t === "anulacion" ? "ventas"
    : t === "gasto" || t === "comision_bold" || t === "cargo_bancario" || t === "reintegro" ? "gastos" : "otros";

export async function vistaMovimientos(root: HTMLElement) {
  const lista: any[] = await api("GET", `/api/movimientos?mes=${state.mes}`);
  const cuerpo = h("div", {});
  const pintar = (animar = false) => {
    cuerpo.className = animar ? "entra" : "";
    const vis = lista.filter((m) => filtro === "todo" || grupo(m.tipo) === filtro);
    if (!vis.length) {
      cuerpo.replaceChildren(h("div", { class: "group" }, empty("list", "sky", "Nada registrado aquí", `No hay movimientos ${filtro === "todo" ? "" : "de este tipo "}en ${nombreMes(state.mes).toLowerCase()}.`)));
      return;
    }
    const porDia = new Map<string, any[]>();
    for (const m of vis) porDia.set(m.fecha_pago, [...(porDia.get(m.fecha_pago) ?? []), m]);
    cuerpo.replaceChildren(...[...porDia].map(([dia, ms]) => h("section", {},
      h("h2", { class: "sec" }, fechaLarga(dia), h("small", { class: "num" }, pesos(ms.reduce((s, m) => s + (m.cuenta ? m.signo * m.monto : 0), 0)))),
      h("div", { class: "group" }, ms.map(fila)))));
  };
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Movimientos"), h("p", {}, "Por mes contable, no por fecha de pago")),
      selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, state.cat!.hoy.slice(0, 7))),
    seg([["todo", "Todo"], ["ventas", "Ventas"], ["gastos", "Gastos"], ["otros", "Otros"]], filtro, (f) => { filtro = f; pintar(true); }, "Filtrar movimientos"),
    cuerpo);
  pintar();
}

export function fila(m: any) {
  const [ic, col, nombre] = estiloTipo[m.tipo] ?? ["info", "sky", m.tipo];
  const titulo = m.descripcion || m.categoria || nombre;
  const sub = [m.categoria && m.descripcion ? m.categoria : nombre, m.cuenta || m.bolsillo, m.registrado_por].filter(Boolean).join(" · ");
  const valor = m.cuenta ? m.signo * m.monto : m.signo * m.monto;
  return h("button", { class: "row", onclick: () => detalle(m) },
    tile(ic, col),
    h("div", { class: "txt" }, h("div", { class: "t" }, titulo), h("div", { class: "s" }, sub)),
    h("div", { class: "v " + (valor > 0 ? "pos" : "") }, (valor > 0 ? "+" : "−") + pesos(Math.abs(valor)).replace("−", "")));
}

function detalle(m: any) {
  const [ic, col, nombre] = estiloTipo[m.tipo] ?? ["info", "sky", m.tipo];
  const linea = (k: string, v: any) => v ? h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "s" }, k)), h("div", { class: "v", style: "font-weight:600;font-size:15px" }, v)) : "";
  const creado = new Date(m.creado_en).toLocaleString("es-CO", { dateStyle: "medium", timeStyle: "short" });
  sheet(nombre, h("div", { class: "stack-gap" },
    h("div", { class: "group amount" }, h("div", { style: "display:flex;justify-content:center;margin-bottom:8px" }, tile(ic, col, true)),
      h("div", { style: "font-size:40px;font-weight:800;letter-spacing:-.04em" }, pesos(m.monto)),
      h("div", { class: "lbl" }, m.descripcion || m.categoria || nombre)),
    h("div", { class: "group" },
      linea("Cuenta", m.cuenta), linea("Bolsillo", m.bolsillo), linea("Categoría", m.categoria),
      linea("Fecha de pago", fechaLarga(m.fecha_pago)), linea("Mes contable", nombreMes(m.mes_contable)),
      linea("Registró", `${m.registrado_por}, ${creado}`), linea("Estado", m.estado)),
    m.comprobante ? (/\.pdf$/.test(m.comprobante)
      ? h("a", { class: "pill big", href: `/api/comprobantes/${m.comprobante}`, target: "_blank", rel: "noopener" }, "Abrir comprobante PDF")
      : h("img", { class: "receipt", src: `/api/comprobantes/${m.comprobante}`, alt: "Comprobante" })) : "",
    esSocia() ? anular(m) : h("p", { class: "foot" }, "Si algo quedó mal, avísale a una socia para anularlo.")));
}

// Anular: para pruebas o registros mal digitados en meses abiertos. Queda copia
// con el motivo y quién lo anuló; un vale partido por cupo se anula por partes.
function anular(m: any) {
  const motivo = h("textarea", { id: "an-mo", maxlength: 300, placeholder: "Por qué se anula (prueba, valor mal digitado…)" });
  const btn = h("button", { class: "pill big", type: "submit", style: "color:#A8473A" }, "Anular registro");
  return h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!motivo.value.trim()) return toast("Escribe por qué se anula.", true);
    btn.disabled = true;
    try {
      await api("POST", `/api/movimientos/${m.id}/anular`, { motivo: motivo.value });
      toast("Registro anulado");
      document.querySelector(".scrim")?.remove();
      refrescar();
    } catch (err: any) { toast(err.message, true); btn.disabled = false; }
  } },
    h("h2", { class: "sec" }, "¿Quedó mal?"),
    h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "an-mo" }, "Motivo"), motivo)),
    btn,
    h("p", { class: "foot" }, "Se quita de las cuentas pero queda una copia con el motivo y quién lo anuló. Los meses cerrados se corrigen con un ajuste."));
}
