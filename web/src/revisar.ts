// Por revisar: lo que el banco avisó frente a lo registrado. Las entradas por
// ventas se comparan por día con el cierre del turno; las salidas se emparejan
// una a una con los gastos. Lo que no tiene pareja se resuelve aquí.
import { h, api, pesos, tile, selectorMes, toast, sheet, empty, fechaLarga, seg } from "./lib";
import { estiloCuenta } from "./icons";
import { state, refrescar } from "./state";
import { seccionGrupo } from "./whatsapp";

export async function vistaRevisar(root: HTMLElement) {
  const r = await api("GET", `/api/conciliacion?mes=${state.mes}`);
  const grupo = await seccionGrupo();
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
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Por revisar"), h("p", {}, "Lo que llegó del grupo y del banco, frente a lo registrado")),
      selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, state.cat!.hoy.slice(0, 7))),
    h("div", { class: "trio" },
      metrica("Sin pareja", String(pendientes.length), pendientes.length ? "neg" : "pos"),
      metrica("Días con diferencia", String(difDias.length), difDias.length ? "neg" : "pos"),
      metrica("Emparejadas", String(emparejadas), "")),

    grupo,

    h("h2", { class: "sec" }, "Subir extracto", h("small", {}, "Bancolombia, Bold o datáfono")),
    subirExtracto(),
    h("p", { class: "foot" }, state.cat!.lectura
      ? "CSV o Excel del banco, el reporte mensual de Bold, el PDF del extracto o capturas de la app. Antes de guardar ves lo que se leyó."
      : "CSV o Excel del banco, o el reporte mensual de Bold. Antes de guardar ves lo que se leyó."),

    h("h2", { class: "sec" }, "Movimientos que nadie registró"),
    pendientes.length ? h("div", { class: "group" }, pendientes.map(filaPendiente))
      : h("div", { class: "group" }, empty("check", "mint", "Todo emparejado", "Cada movimiento del banco tiene su registro.")),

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
  const [y, m, d] = String(l.fecha).split("-").map(Number);
  const hora = l.con_hora
    ? new Date(l.fecha_hora).toLocaleString("es-CO", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" })
    : new Date(y, m - 1, d).toLocaleDateString("es-CO", { day: "numeric", month: "short" }) + " · extracto";
  const entra = l.sentido > 0;
  return h("button", { class: "row", onclick: () => resolver(l) }, tile(ic, col),
    h("div", { class: "txt" }, h("div", { class: "t" }, l.contraparte || (l.tipo === "pse" ? "Pago por PSE" : "Movimiento")), h("div", { class: "s" }, `${l.cuenta} · ${hora}`)),
    h("div", { class: "v " + (entra ? "pos" : "neg") }, (entra ? "+" : "−") + pesos(l.monto)));
}

function resolver(l: any) {
  if (l.sentido > 0) return resolverEntrada(l);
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

function resolverEntrada(l: any) {
  let close = () => {};
  const ignorar = async () => {
    try {
      await api("POST", `/api/conciliacion/${l.id}`, { accion: "ignorar" });
      toast("Marcada como revisada");
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); }
  };
  close = sheet(`${pesos(l.monto)} que entró`, h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `Entró a ${l.cuenta}${l.contraparte ? ": " + l.contraparte : ""}. No encontré un registro con el mismo valor cerca de esa fecha.`),
    h("p", { class: "foot" }, "Si es un traslado entre cuentas o un reintegro, regístralo en Registrar y se empareja solo. Si ya está registrado con otro valor o fecha, márcalo como revisado."),
    h("button", { class: "pill big", onclick: ignorar }, "Ya está registrado de otra forma")));
}

// ---------- Subir extracto ----------

const cuentasExtracto: [string, string][] = [["bancolombia", "Bancolombia"], ["bold", "Bold"], ["bold_datafono", "Datáfono"]];

function subirExtracto() {
  let cuenta = "bancolombia";
  const input = h("input", { type: "file", accept: ".csv,.txt,.xlsx,.xls,.pdf,image/*", id: "ex-file" });
  const s = h("div", { class: "s" }, "CSV, Excel, PDF o captura");
  const caja = h("label", { class: "photo", for: "ex-file" }, tile("download", "sky"), h("div", { class: "txt" }, h("div", { class: "t" }, "Elegir archivo"), s), input);
  input.addEventListener("change", async () => {
    const archivo = input.files?.[0];
    if (!archivo) return;
    s.textContent = /\.(pdf|png|jpe?g|webp|heic)$/i.test(archivo.name) || archivo.type.startsWith("image/") ? "Leyendo con IA, puede tardar un minuto…" : "Leyendo…";
    caja.classList.add("leyendo");
    try {
      const fd = new FormData();
      fd.set("archivo", archivo);
      const lec = await api("POST", "/api/extractos/leer", fd);
      vistaPrevia(archivo.name, cuenta, lec);
    } catch (err: any) {
      toast(err.message, true);
    } finally {
      s.textContent = "CSV, Excel, PDF o captura";
      caja.classList.remove("leyendo");
      input.value = "";
    }
  });
  return h("div", { class: "stack-gap" },
    seg(cuentasExtracto as [string, string][], cuenta, (v) => { cuenta = v; }, "Cuenta del extracto"),
    h("div", { class: "group" }, caja));
}

function vistaPrevia(nombre: string, cuenta: string, lec: any) {
  const filas: any[] = lec.filas;
  const esBold = lec.formato === "bold";
  const nombreCuenta = esBold ? "Datáfono Bold (reporte de Bold)" : cuentasExtracto.find(([k]) => k === cuenta)![1];
  const entradas = filas.filter((f) => f.sentido > 0);
  const salidas = filas.filter((f) => f.sentido < 0);
  const suma = (xs: any[]) => xs.reduce((a, f) => a + f.monto, 0);
  const fechas = filas.map((f) => f.fecha).sort();
  const dudosas = filas.filter((f) => f.confianza < 80).length;
  const MAX = 60;
  let close = () => {};
  const guardar = h("button", { class: "pill primary big" }, filas.length === 1 ? "Guardar 1 movimiento" : `Guardar ${filas.length} movimientos`);
  guardar.addEventListener("click", async () => {
    guardar.disabled = true;
    try {
      const r = await api("POST", "/api/extractos", { cuenta, formato: lec.formato, filas });
      const partes = [`${r.nuevas} nuevos`];
      if (r.ya_por_alerta) partes.push(`${r.ya_por_alerta} ya estaban por alerta`);
      if (r.repetidas) partes.push(`${r.repetidas} ya se habían subido`);
      if (r.emparejadas) partes.push(`${r.emparejadas} emparejados con lo registrado`);
      toast(partes.join(" · "));
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); guardar.disabled = false; }
  });
  close = sheet("Revisa antes de guardar", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `${nombre} → ${nombreCuenta}. Del ${fechaLarga(fechas[0])} al ${fechaLarga(fechas[fechas.length - 1])}.`),
    h("div", { class: "trio" },
      h("div", { class: "metric" }, h("div", { class: "k" }, entradas.length === 1 ? "1 entrada" : `${entradas.length} entradas`), h("div", { class: "n pos" }, pesos(suma(entradas)))),
      h("div", { class: "metric" }, h("div", { class: "k" }, salidas.length === 1 ? "1 salida" : `${salidas.length} salidas`), h("div", { class: "n neg" }, pesos(suma(salidas)))),
      h("div", { class: "metric" }, h("div", { class: "k" }, "Con duda"), h("div", { class: "n" + (dudosas ? " neg" : "") }, String(dudosas)))),
    (lec.avisos ?? []).length ? h("div", { class: "group" }, (lec.avisos as string[]).map((a) => h("div", { class: "row" }, tile("info", "butter"), h("div", { class: "txt" }, h("div", { class: "s" }, a))))) : "",
    h("div", { class: "group" }, filas.slice(0, MAX).map((f) => h("div", { class: "row" },
      h("div", { class: "txt" }, h("div", { class: "t" }, f.descripcion || "Sin descripción"),
        h("div", { class: "s" }, fechaLarga(f.fecha) + (f.confianza < 80 ? " · leído con duda" : ""))),
      h("div", { class: "v " + (f.sentido > 0 ? "pos" : "neg") }, (f.sentido > 0 ? "+" : "−") + pesos(f.monto))))),
    filas.length > MAX ? h("p", { class: "foot" }, `y ${filas.length - MAX} movimientos más.`) : "",
    h("p", { class: "foot" }, "Guardar no registra gastos ni ventas: deja lo que vio el banco para cruzarlo con lo registrado. Lo que ya llegó por alerta o ya se subió no se duplica."),
    guardar));
}
