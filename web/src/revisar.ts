// Por revisar: lo que el banco avisó frente a lo registrado. Las entradas por
// ventas se comparan por día con el cierre del turno; las salidas se emparejan
// una a una con los gastos. Lo que no tiene pareja se resuelve aquí.
import { h, api, pesos, tile, selectorMes, toast, sheet, empty, fechaLarga } from "./lib";
import { estiloCuenta } from "./icons";
import { state, refrescar } from "./state";

export async function vistaRevisar(root: HTMLElement) {
  const r = await api("GET", `/api/conciliacion?mes=${state.mes}`);
  const lineas: any[] = r.lineas;
  const pendientes = lineas.filter((l) => l.estado === "por_revisar");
  const emparejadas = lineas.filter((l) => l.estado === "emparejada").length;
  const difDias = r.dias.filter((d: any) => d.diferencia !== 0);

  const texto = h("textarea", { id: "al-tx", placeholder: "Pega aquí el texto de una alerta de Bancolombia o Bold", maxlength: 2000 });
  const cargar = h("button", { class: "pill sm", type: "submit" }, "Agregar alerta");
  const form = h("form", { onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!texto.value.trim()) return;
    cargar.disabled = true;
    try {
      const x = await api("POST", "/api/alertas", { texto: texto.value });
      toast(`${x.linea.sentido > 0 ? "Entrada" : "Salida"} de ${pesos(x.linea.monto)} agregada`);
      refrescar();
    } catch (err: any) { toast(err.message, true); cargar.disabled = false; }
  } }, h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "al-tx" }, "Alerta del banco"), texto)),
    h("div", { style: "display:flex;justify-content:flex-end;margin-top:8px" }, cargar));

  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Por revisar"), h("p", {}, "Lo que avisó el banco frente a lo registrado")),
      selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, state.cat!.hoy.slice(0, 7))),
    h("div", { class: "trio" },
      metrica("Sin pareja", String(pendientes.length), pendientes.length ? "neg" : "pos"),
      metrica("Días con diferencia", String(difDias.length), difDias.length ? "neg" : "pos"),
      metrica("Emparejadas", String(emparejadas), "")),

    h("h2", { class: "sec" }, "Salidas que nadie registró"),
    pendientes.length ? h("div", { class: "group" }, pendientes.map(filaPendiente))
      : h("div", { class: "group" }, empty("check", "mint", "Todo emparejado", "Cada salida del banco tiene su gasto registrado.")),

    h("h2", { class: "sec" }, "Ventas del día frente al banco", h("small", {}, "Bancolombia y datáfono")),
    r.dias.length ? h("div", { class: "group" }, r.dias.map((d: any) => h("div", { class: "row" },
      tile(d.diferencia === 0 ? "check" : "alert", d.diferencia === 0 ? "mint" : "rose"),
      h("div", { class: "txt" }, h("div", { class: "t" }, `${fechaLarga(d.fecha)} · ${d.cuenta}`),
        h("div", { class: "s" }, `Turno reportó ${pesos(d.reportado)} · banco avisó ${pesos(d.banco)}`)),
      h("div", { class: "v" + (d.diferencia ? " neg" : "") }, d.diferencia === 0 ? "Cuadra" : pesos(d.diferencia)))))
      : h("div", { class: "group" }, empty("bank", "sky", "Sin datos este mes", "Aparecen cuando haya cierres del día y alertas del banco.")),
    h("p", { class: "foot" }, "Si el turno reportó una venta por Bancolombia y el banco no avisó la entrada, revisa: puede ser una alerta perdida o un pago que no llegó (por ejemplo, un QR cambiado)."),

    h("h2", { class: "sec" }, "Cargar una alerta a mano"),
    form,
    h("p", { class: "foot" }, "Cuando el buzón de alertas esté conectado, esto llega solo."));
}

function metrica(k: string, n: string, cls: string) {
  return h("div", { class: "metric" }, h("div", { class: "k" }, k), h("div", { class: "n " + cls }, n));
}

function filaPendiente(l: any) {
  const [ic, col] = estiloCuenta[l.cuenta_clave] ?? ["bank", "sky"];
  const hora = new Date(l.fecha_hora).toLocaleString("es-CO", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
  return h("button", { class: "row", onclick: () => resolver(l) }, tile(ic, col),
    h("div", { class: "txt" }, h("div", { class: "t" }, l.contraparte || (l.tipo === "pse" ? "Pago por PSE" : "Movimiento")), h("div", { class: "s" }, `${l.cuenta} · ${hora}`)),
    h("div", { class: "v neg" }, "−" + pesos(l.monto)));
}

function resolver(l: any) {
  const cats = state.cat!.categorias.filter((c) => c.activa && c.regla_mes !== "cupo");
  const catSel = h("select", { id: "rv-cat" }, h("option", { value: "" }, "Elige…"), cats.map((c) => h("option", { value: c.id, selected: l.categoria_sugerida === c.id }, c.nombre)));
  const bols = state.cat!.bolsillos;
  const bolSel = h("select", { id: "rv-bol" }, bols.map((b) => h("option", { value: b.id }, b.nombre)));
  const desc = h("input", { id: "rv-de", value: l.contraparte, maxlength: 300 });
  let close = () => {};
  const hacer = async (body: any) => {
    try {
      await api("POST", `/api/conciliacion/${l.id}`, body);
      toast(body.accion === "ignorar" ? "Marcada como revisada" : "Registrado y emparejado");
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); }
  };
  close = sheet(`${pesos(l.monto)} sin registrar`, h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `Salió de ${l.cuenta}${l.contraparte ? " hacia " + l.contraparte : ""}. ¿Qué fue?`),
    h("h2", { class: "sec" }, "Un gasto de Anaia"),
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "rv-cat" }, "Categoría"), catSel),
      h("div", { class: "field" }, h("label", { for: "rv-de" }, "Descripción"), desc)),
    h("button", { class: "pill primary big", onclick: () => {
      const c = cats.find((x) => String(x.id) === catSel.value);
      if (!c) return toast("Elige la categoría.", true);
      hacer({ accion: "registrar", tipo: c.tipo_mov, categoria_id: c.id, descripcion: desc.value });
    } }, "Registrar como gasto"),
    bols.length ? h("div", {},
      h("h2", { class: "sec" }, "Un gasto personal o de un fondo"),
      h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "rv-bol" }, "Con cargo a"), bolSel)),
      h("button", { class: "pill big", style: "margin-top:10px", onclick: () => hacer({ accion: "registrar", tipo: "retiro_utilidad", bolsillo_id: Number(bolSel.value), descripcion: desc.value }) }, "Registrar con cargo al bolsillo")) : "",
    h("button", { class: "pill sm", style: "margin-top:6px", onclick: () => hacer({ accion: "ignorar" }) }, "Ya está registrado de otra forma")));
}
