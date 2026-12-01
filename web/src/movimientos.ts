// Movimientos del mes contable como un hilo de chat por día: cada registro es
// el mensaje que antes se mandaba al grupo (quién, valor, categoría, cuenta,
// foto y si ya apareció en el banco).
import { h, api, pesos, selectorMes, fechaLarga, sheet, empty, nombreMes, toast, tile } from "./lib";
import { icon, estiloTipo, marca } from "./icons";
import { state, refrescar, esSocia } from "./state";

type Filtro = "todo" | "gastos" | "ventas" | "vales" | "sinfoto";
let filtro: Filtro = "todo";

const esVenta = (t: string) => t === "venta" || t === "abono" || t === "devolucion" || t === "anulacion";
const esGasto = (t: string) => t === "gasto" || t === "comision_bold" || t === "cargo_bancario" || t === "reintegro";
const esVale = (m: any) => /^vales?\b/i.test(m.categoria || "") || /\bvale\b/i.test(m.descripcion || "");
const esBanco = (m: any) => !!m.cuenta_clave && m.cuenta_clave !== "caja" && m.cuenta_clave !== "caja_mayor";
// Foto obligatoria en todo pago por banco; las ventas del turno entran por el cierre del día.
const sinFoto = (m: any) => esBanco(m) && !m.comprobante && m.signo < 0 && m.tipo !== "traslado";

const pasa: Record<Filtro, (m: any) => boolean> = {
  todo: () => true,
  gastos: (m) => esGasto(m.tipo) && !esVale(m),
  ventas: (m) => esVenta(m.tipo),
  vales: esVale,
  sinfoto: sinFoto,
};
const FILTROS: [Filtro, string][] = [["todo", "Todo"], ["gastos", "Gastos"], ["ventas", "Ventas"], ["vales", "Vales"], ["sinfoto", "Sin foto"]];

const hora = (iso: string) => new Date(iso).toLocaleTimeString("es-CO", { hour: "numeric", minute: "2-digit" });
const TONOS = ["", "oro", "sal", "ro"];
const tonoDe = (n: string) => TONOS[[...n].reduce((a, c) => a + c.charCodeAt(0), 0) % TONOS.length];

export async function vistaMovimientos(root: HTMLElement) {
  const lista: any[] = await api("GET", `/api/movimientos?mes=${state.mes}`);
  // Qué movimientos ya aparecieron en el banco: salen de las líneas emparejadas del cruce.
  const enBanco = new Set<number>();
  try {
    const c = await api("GET", `/api/conciliacion?mes=${state.mes}`);
    for (const l of c.lineas ?? []) if (l.estado === "emparejada" && l.movimiento_id) enBanco.add(l.movimiento_id);
  } catch { /* sin cruce todavía: no se marca nada */ }

  const cuerpo = h("div", { class: "hilo" });
  const cuenta = h("span", { class: "pildora clara" });
  const chips = h("div", { class: "filtros", role: "group", "aria-label": "Filtrar movimientos" });

  const pintar = () => {
    const vis = lista.filter((m) => pasa[filtro](m));
    cuenta.textContent = String(vis.length);
    chips.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", String((b as HTMLElement).dataset.v === filtro)));
    if (!vis.length) {
      cuerpo.replaceChildren(h("div", { class: "group" }, filtro === "sinfoto"
        ? empty("check", "mint", "Todo tiene foto", "Cada pago por banco de este mes ya tiene su captura.")
        : empty("chat", "sky", "Nada por aquí", `No hay movimientos ${filtro === "todo" ? "" : "de este tipo "}en ${nombreMes(state.mes).toLowerCase()}.`)));
      return;
    }
    const porDia = new Map<string, any[]>();
    for (const m of vis) porDia.set(m.fecha_pago, [...(porDia.get(m.fecha_pago) ?? []), m]);
    cuerpo.replaceChildren(...[...porDia].map(([dia, ms]) => {
      const neto = ms.reduce((s, m) => s + (m.cuenta ? m.signo * m.monto : 0), 0);
      return h("section", { class: "dia" },
        h("div", { class: "dia-t" }, h("span", {}, fechaLarga(dia), h("b", { class: "num" }, (neto > 0 ? "+" : neto < 0 ? "−" : "") + pesos(Math.abs(neto)).replace("−", "")))),
        ms.map((m) => burbuja(m, enBanco)));
    }));
  };
  for (const [v, t] of FILTROS) chips.appendChild(h("button", { type: "button", "data-v": v, "aria-pressed": String(v === filtro), onclick: () => { filtro = v; pintar(); } }, t));

  root.replaceChildren(
    h("header", { class: "head" },
      h("div", {}, h("p", { class: "sub" }, nombreMes(state.mes)), h("h1", {}, "Movimientos")),
      h("div", { class: "head-der" }, cuenta, selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, state.cat!.hoy.slice(0, 7)))),
    chips, cuerpo);
  pintar();
}

function burbuja(m: any, enBanco: Set<number>) {
  const [ic, , nombre] = estiloTipo[m.tipo] ?? ["info", "sky", m.tipo];
  const titulo = m.descripcion || m.categoria || nombre;
  const valor = m.signo * m.monto;
  const quien = m.registrado_por || "?";
  const etiqueta = m.categoria && m.descripcion ? m.categoria : nombre;
  const pdf = /\.pdf$/i.test(m.comprobante || "");
  const foto = m.comprobante
    ? h("div", { class: "foto" }, pdf ? h("span", { class: "mini pdf" }, icon("doc")) : h("img", { class: "mini", src: `/api/comprobantes/${m.comprobante}`, alt: "", loading: "lazy" }),
        h("span", {}, pdf ? "Comprobante en PDF" : "Captura del pago"))
    : "";
  const estado = enBanco.has(m.id) ? h("span", { class: "ok" }, icon("check"), "En el banco")
    : sinFoto(m) ? h("span", { class: "falta" }, icon("camera"), "Sin foto")
    : esBanco(m) && m.signo < 0 ? h("span", { class: "pend" }, "Falta cruzar") : "";
  return h("button", { class: "msg", onclick: () => detalle(m) },
    h("span", { class: `av ${tonoDe(quien)}`, title: quien }, quien[0]),
    h("div", { class: "burb" },
      h("div", { class: "f1" }, h("b", {}, titulo), h("span", { class: "m num" + (valor > 0 ? " entra" : "") }, (valor > 0 ? "+" : "−") + pesos(Math.abs(valor)).replace("−", ""))),
      foto,
      h("div", { class: "f2" },
        h("span", { class: "tag" }, h("i", {}, icon(ic)), etiqueta),
        m.cuenta_clave ? h("span", { class: "cta" }, marca(m.cuenta_clave, 16), m.cuenta) : m.bolsillo ? h("span", { class: "cta" }, m.bolsillo) : "",
        estado, h("time", {}, `${quien.split(" ")[0]} · ${hora(m.creado_en)}`))));
}

function detalle(m: any) {
  const [ic, col, nombre] = estiloTipo[m.tipo] ?? ["info", "sky", m.tipo];
  const linea = (k: string, v: any) => v ? h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "s" }, k)), h("div", { class: "v", style: "font-weight:600;font-size:15px" }, v)) : "";
  const creado = new Date(m.creado_en).toLocaleString("es-CO", { dateStyle: "medium", timeStyle: "short" });
  sheet(nombre, h("div", { class: "stack-gap" },
    h("div", { class: "group amount detalle-top" }, h("div", { style: "display:flex;justify-content:center;margin-bottom:10px" }, m.cuenta_clave ? marca(m.cuenta_clave, 52) : tile(ic, col, true)),
      h("div", { class: "grande-n num" }, pesos(m.monto)),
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
