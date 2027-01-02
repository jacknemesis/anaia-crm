// Conciliar: lo que vio el banco frente a lo registrado. Entra por tres lados
// (capturas y extractos, alertas del Gmail, grupo de WhatsApp) y se resuelve en
// un solo sitio. Cruzar no crea ni cambia movimientos.
import { h, api, pesos, cifra, tile, selectorMes, toast, sheet, empty, fechaLarga, seg, inputPesos, leerPesos, plural, diaCorto } from "./lib";
import { icon, estiloCuenta } from "./icons";
import { state, refrescar } from "./state";
import { seccionGrupo } from "./whatsapp";
import { aJPEG } from "./registrar";
import { cargarFresha, filaFresha, porAprobar, vistaFresha } from "./fresha";

const cuentasBanco: [string, string][] = [["bancolombia", "Bancolombia"], ["bold", "Bold"], ["bold_datafono", "Datáfono"]];

/** Todo lo que espera una decisión: banco, correos y grupo. */
export async function contarPendientes(): Promise<number> {
  const [r, grupo, buzon, fresha] = await Promise.all([api("GET", `/api/conciliacion?mes=${state.mes}`), seccionGrupo(), api("GET", "/api/buzon").catch(() => null), cargarFresha()]);
  return r.lineas.filter((l: any) => l.estado === "por_revisar").length + (buzon?.pendientes?.length ?? 0) + grupo.pendientes + porAprobar(fresha);
}

export async function vistaConciliar(root: HTMLElement) {
  const sub = location.hash.split("/")[2] ?? "";
  const [r, grupo, buzon, fresha] = await Promise.all([
    api("GET", `/api/conciliacion?mes=${state.mes}`), seccionGrupo(),
    api("GET", "/api/buzon").catch(() => null), cargarFresha()]);
  const lineas: any[] = r.lineas, cuentas: any[] = cuentasBanco.flatMap(([k]) => r.cuentas.filter((c: any) => c.clave === k)), sinBanco: any[] = r.sin_banco;
  const pendientes = lineas.filter((l) => l.estado === "por_revisar");
  const cuadradas = lineas.filter((l) => l.estado !== "por_revisar");
  const correos: any[] = buzon?.pendientes ?? [];
  const meses = selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, state.cat!.hoy.slice(0, 7));

  const dentro: Record<string, [string, () => Node[]]> = {
    fresha: ["Fresha", () => vistaFresha(fresha)],
    faltan: ["Registrado y no está en el banco", () => faltan(sinBanco, lineas.length)],
    cuadrados: ["Ya cuadrados", () => cuadrados(cuadradas)],
    analisis: ["Análisis del mes", () => [h("div", { class: "bancos" }, cuentas.map(anillo)), ...analisis(cuentas, lineas, r.dias)]],
  };
  if (dentro[sub]) {
    const [titulo, cuerpo] = dentro[sub];
    root.replaceChildren(h("button", { class: "volver sola", onclick: () => (location.hash = "#/conciliar") }, icon("left"), "Conciliar"),
      h("header", { class: "head" }, h("div", {}, h("h1", {}, titulo)), meses), ...cuerpo());
    return;
  }

  const ir = (id: string, ic: string, col: string, t: string, n: string) => h("button", { class: "row", onclick: () => (location.hash = `#/conciliar/${id}`) },
    tile(ic, col), h("div", { class: "txt t larga" }, t), h("div", { class: "v" }, n), icon("right"));
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Conciliar")), meses),
    h("div", { class: "conciliar" },
      h("div", {}, subir(pendientes.length + correos.length + grupo.pendientes, cuadradas.length, lineas.length)),
      h("div", {}, ...porResolver(pendientes, correos),
        grupo.nodo || "",
        filaFresha(fresha),
        h("h2", { class: "sec" }, "Para revisar con calma"),
        h("div", { class: "group" },
          sinBanco.length ? ir("faltan", "alert", "butter", "Registrado y no está en el banco", String(sinBanco.length)) : "",
          ir("cuadrados", "check", "mint", "Ya cuadrados", String(cuadradas.length)),
          ir("analisis", "scale", "lav", "Análisis del mes", ""),
          h("button", { class: "row", onclick: () => otrasFormas(buzon) }, tile(buzon?.error ? "alert" : "download", buzon?.error ? "peach" : "sky"), h("div", { class: "txt t larga" }, "Otras formas de traer lo del banco"), icon("right"))))));
}

/** Cuánto de cada cuenta ya tiene pareja. */
function anillo(c: any) {
  const [ic, col] = estiloCuenta[c.clave] ?? ["bank", "sky"];
  const pct = c.lineas ? Math.floor((c.resueltas / c.lineas) * 100) : 0;
  const aro = h("div", { class: `aro ${pct === 100 ? "" : col}`, role: "img", "aria-label": c.lineas ? `${pct} % cuadrado` : "Sin datos del banco" });
  aro.innerHTML = `<svg viewBox="0 0 74 74"><circle cx="37" cy="37" r="32"/>${pct ? `<circle cx="37" cy="37" r="32" pathLength="100" style="--p:${pct}"/>` : ""}</svg>`;
  aro.append(!c.lineas ? tile(ic, col) : pct === 100 ? tile("check", "mint") : h("span", {}, `${pct} %`));
  return h("div", { class: "banco" }, aro, h("b", {}, cuentasBanco.find(([k]) => k === c.clave)?.[1] ?? c.nombre),
    h("small", {}, c.lineas ? `${c.resueltas} de ${c.lineas} cuadrados` : "Sin datos del banco"));
}

// ---------- pantallas ----------

const PRIMEROS = 5;

function porResolver(pendientes: any[], correos: any[]): Node[] {
  const filas = [...correos.map(filaCorreo), ...pendientes.map(filaPendiente)];
  if (!filas.length) return [];
  const grupo = h("div", { class: "group" }, filas.slice(0, PRIMEROS));
  if (filas.length > PRIMEROS) {
    const ver = h("button", { class: "row plain ver-todos", onclick: () => { ver.remove(); grupo.append(...filas.slice(PRIMEROS)); } }, h("span", { class: "si" }, `Ver los ${filas.length}`));
    grupo.append(ver);
  }
  return [h("h2", { class: "sec" }, "¿Qué fue cada uno?"), grupo];
}

function otrasFormas(buzon: any) {
  const close = sheet("Otras formas", h("div", { class: "group" },
    h("button", { class: "row", onclick: () => { close(); location.hash = "#/ajustes/banco"; } }, tile(buzon?.conectado && !buzon.error ? "check" : "bank", buzon?.error ? "rose" : buzon?.conectado ? "mint" : "sky"),
      h("div", { class: "txt" }, h("div", { class: "t" }, buzon?.conectado ? "Alertas del Gmail" : "Conectar las alertas del Gmail"),
        h("div", { class: "s" + (buzon?.error ? " neg" : "") }, buzon?.error || (buzon?.conectado ? "Llegan solas a Conciliar" : "Bancolombia y Bold, sin copiar nada"))), icon("right")),
    buzon?.vistos?.length ? h("button", { class: "row", onclick: () => { close(); verVistos(buzon.vistos); } }, tile("eye", "lav"),
      h("div", { class: "txt" }, h("div", { class: "t" }, "Correos descartados"), h("div", { class: "s" }, "Por si alguno sí era un pago")), icon("right")) : "",
    h("button", { class: "row", onclick: () => { close(); pegarAlerta(); } }, tile("list", "butter"),
      h("div", { class: "txt" }, h("div", { class: "t" }, "Pegar una alerta"), h("div", { class: "s" }, "El texto del mensaje del banco")), icon("right"))));
}

function faltan(xs: any[], total: number): Node[] {
  if (!xs.length) return [h("div", { class: "group" }, total
    ? empty("check", "mint", "Nada por fuera del banco", "Lo registrado en los días del extracto también está en el banco.")
    : empty("bank", "sky", "Falta el extracto", "Al subirlo se ve qué está registrado y el banco no muestra."))];
  return [h("div", { class: "group" }, xs.map((x) => h("div", { class: "row" }, tile(...(estiloCuenta[x.cuenta_clave] ?? ["bank", "sky"])),
    h("div", { class: "txt" }, h("div", { class: "t" }, x.descripcion || "Movimiento"), h("div", { class: "s" }, `${x.cuenta}, ${diaCorto(x.fecha)}`)),
    h("div", { class: "v" }, (x.signo > 0 ? "+" : "−") + pesos(x.monto))))),
    h("p", { class: "foot" }, "Están registrados, pero no aparecen en los días que cubre lo que subiste. Puede ser otra fecha, otro valor, otra cuenta o una captura que falta.")];
}

function cuadrados(xs: any[]): Node[] {
  if (!xs.length) return [h("div", { class: "group" }, empty("scale", "lav", "Nada cuadrado todavía", "Aquí queda cada movimiento del banco que ya tiene su registro."))];
  const como: Record<string, string> = { emparejada: "Con su registro", venta_dia: "Venta, se compara por día", ignorada: "Revisado por ustedes" };
  return [h("div", { class: "group" }, xs.map((l) => {
    const dentro = [tile("check", l.estado === "ignorada" ? "butter" : "mint"),
      h("div", { class: "txt" }, h("div", { class: "t" }, l.contraparte || "Movimiento"), h("div", { class: "s" }, `${l.cuenta}, ${diaCorto(l.fecha)}. ${como[l.estado] ?? ""}`)), valorDe(l)];
    if (l.estado === "venta_dia") return h("div", { class: "row" }, dentro);
    const fila: HTMLElement = h("button", { class: "row", onclick: () => separar(l, fila) }, dentro, icon("right"));
    return fila;
  }))];
}

function separar(l: any, fila: HTMLElement) {
  const pareja = l.estado === "emparejada";
  const close = sheet(pesos(l.monto), h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `${l.contraparte || "Movimiento"}, ${l.cuenta}, ${diaCorto(l.fecha)}.`),
    h("p", { class: "foot" }, pareja
      ? "Sepáralos si no eran el mismo pago o si vas a anular el registro. Si no corriges el registro, se vuelven a juntar en el próximo cruce."
      : "Lo marcaron como revisado sin un registro que coincida."),
    h("button", { class: "pill big", onclick: async () => {
      try { await api("POST", `/api/conciliacion/${l.id}`, { accion: "soltar" }); toast("Quedó en Resolver"); close(); irse(fila); }
      catch (e: any) { toast(e.message, true); }
    } }, pareja ? "Separar del registro" : "Devolver a Resolver")));
}

function analisis(cuentas: any[], lineas: any[], dias: any[]): Node[] {
  if (!lineas.length && !dias.length) return [h("div", { class: "group" }, empty("scale", "lav", "Nada para analizar todavía", "Sube un extracto o unas capturas de este mes."))];
  const con = cuentas.filter((c) => c.lineas);
  const suma = (k: string) => con.reduce((a, c) => a + c[k], 0);
  const porQuien = new Map<string, number>();
  for (const l of lineas) if (l.sentido < 0) { const k = l.contraparte || "Sin nombre"; porQuien.set(k, (porQuien.get(k) ?? 0) + l.monto); }
  const top = [...porQuien].sort((a, b) => b[1] - a[1]).slice(0, 8);
  const plano = (k: string, v: string, cls = "") => h("div", { class: "row plain" }, h("div", { class: "txt t larga" }, k), h("div", { class: "v " + cls }, v));
  return [
    con.length ? h("div", { class: "trio" }, metrica("Entró", pesos(suma("entradas")), "pos"), metrica("Salió", pesos(suma("salidas"))), metrica("Diferencia", pesos(suma("entradas") - suma("salidas")))) : "",
    con.length ? h("p", { class: "foot" }, "Según el banco. Incluye traslados entre cuentas propias, así que no es lo mismo que la utilidad.") : "",
    top.length ? h("h2", { class: "sec" }, "A quién se le pagó más") : "",
    top.length ? h("div", { class: "group barras" }, top.map(([k, v]) => h("div", {}, h("span", {}, k), h("b", {}, pesos(v)), h("i", { style: `width:${(v / top[0][1]) * 100}%` })))) : "",
    ...con.flatMap((c) => {
      const dif = c.saldo_real === null ? null : c.saldo_real - c.saldo;
      return [h("h2", { class: "sec" }, c.nombre, h("small", {}, c.desde === c.hasta ? diaCorto(c.desde) : `${diaCorto(c.desde)} al ${diaCorto(c.hasta)}`)),
        h("div", { class: "group" }, plano("Entró", pesos(c.entradas), "pos"), plano("Salió", pesos(c.salidas)), plano("Saldo según lo registrado hoy", pesos(c.saldo)),
          c.saldo_real === null ? "" : plano(`Saldo del banco, ${diaCorto(c.fecha_saldo)}`, pesos(c.saldo_real)),
          dif === null ? "" : plano(dif > 0 ? "Sobra en el banco" : dif < 0 ? "Falta en el banco" : "Diferencia", dif ? pesos(Math.abs(dif)) : "Cuadra", dif ? "neg" : "pos"))];
    }),
    dias.length ? h("h2", { class: "sec" }, "Ventas de cada día") : "",
    dias.length ? h("div", { class: "group" }, dias.map((d: any) => h("div", { class: "row" },
      tile(d.diferencia === 0 ? "check" : "alert", d.diferencia === 0 ? "mint" : "rose"),
      h("div", { class: "txt" }, h("div", { class: "t larga" }, `${fechaLarga(d.fecha)}, ${d.cuenta}`), h("div", { class: "s larga" }, `El turno reportó ${pesos(d.reportado)}. El banco vio ${pesos(d.banco)}.`)),
      h("div", { class: "v" + (d.diferencia ? " neg" : "") }, d.diferencia === 0 ? "Cuadra" : pesos(d.diferencia))))) : "",
    dias.length ? h("p", { class: "foot" }, "Si el turno reportó una venta y el banco no la vio, puede faltar una captura o el pago no llegó.") : "",
  ].filter((x) => x !== "") as Node[];
}

const metrica = (k: string, n: string, cls = "") => h("div", { class: "metric" }, h("div", { class: "k" }, k), h("div", { class: "n " + cls }, n));
const valorDe = (l: any) => h("div", { class: "v " + (l.sentido > 0 ? "pos" : "") }, (l.sentido > 0 ? "+" : "−") + pesos(l.monto));

// ---------- resolver una línea ----------

function filaPendiente(l: any) {
  const [ic, col] = estiloCuenta[l.cuenta_clave] ?? ["bank", "sky"];
  const cuando = l.con_hora
    ? new Date(l.fecha_hora).toLocaleString("es-CO", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" })
    : diaCorto(l.fecha);
  const fila: HTMLElement = h("button", { class: "row", onclick: () => resolver(l, fila) }, tile(ic, col),
    h("div", { class: "txt" }, h("div", { class: "t dos" }, l.contraparte || (l.tipo === "pse" ? "Pago por PSE" : "Movimiento")), h("div", { class: "s" }, `${l.cuenta}, ${cuando}`)),
    valorDe(l), icon("right"));
  return fila;
}

/** La fila se recoge y después se traen los datos nuevos. */
function irse(fila: HTMLElement) {
  fila.classList.add("se-va");
  setTimeout(refrescar, 260);
}

function resolver(l: any, fila: HTMLElement) {
  let close = () => {};
  const hacer = async (body: any) => {
    try {
      await api("POST", `/api/conciliacion/${l.id}`, body);
      toast(body.accion === "ignorar" ? "Marcado como revisado" : "Registrado y cuadrado");
      close();
      irse(fila);
    } catch (err: any) { toast(err.message, true); }
  };
  if (l.sentido > 0) {
    close = sheet(`Entraron ${pesos(l.monto)}`, h("div", { class: "stack-gap" },
      h("p", { class: "foot" }, `A ${l.cuenta}, el ${diaCorto(l.fecha)}${l.contraparte ? ", de " + l.contraparte : ""}. No hay un registro con ese valor cerca de esa fecha.`),
      h("p", { class: "foot" }, "Si es un traslado o un reintegro, regístralo con el botón Registrar y se cuadra solo. Si ya está registrado con otro valor o fecha, márcalo como revisado."),
      h("button", { class: "pill big", onclick: () => hacer({ accion: "ignorar" }) }, "Ya está registrado de otra forma")));
    return;
  }
  const cats = state.cat!.categorias.filter((c) => c.activa && c.regla_mes !== "cupo");
  const catSel = h("select", { id: "rv-cat" }, h("option", { value: "" }, "Elige…"), cats.map((c) => h("option", { value: c.id, selected: l.categoria_sugerida === c.id }, c.nombre)));
  const bols = state.cat!.bolsillos;
  const bolSel = h("select", { id: "rv-bol" }, bols.map((b) => h("option", { value: b.id }, b.nombre)));
  const desc = h("input", { id: "rv-de", value: l.contraparte, maxlength: 300 });
  close = sheet(`Salieron ${pesos(l.monto)}`, h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, `De ${l.cuenta}, el ${diaCorto(l.fecha)}${l.contraparte ? ", hacia " + l.contraparte : ""}. ¿Qué fue?`),
    h("h2", { class: "sec" }, "Un gasto del spa"),
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "rv-cat" }, "Categoría"), catSel),
      h("div", { class: "field" }, h("label", { for: "rv-de" }, "Descripción"), desc)),
    h("button", { class: "pill primary big", onclick: () => {
      const c = cats.find((x) => String(x.id) === catSel.value);
      if (!c) return toast("Elige la categoría.", true);
      hacer({ accion: "registrar", tipo: c.tipo_mov, categoria_id: c.id, descripcion: desc.value });
    } }, "Registrar como gasto"),
    bols.length ? h("h2", { class: "sec" }, "Un gasto personal o de un fondo") : "",
    bols.length ? h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "rv-bol" }, "Con cargo a"), bolSel)) : "",
    bols.length ? h("button", { class: "pill big", onclick: () => hacer({ accion: "registrar", tipo: "retiro_utilidad", bolsillo_id: Number(bolSel.value), descripcion: desc.value }) }, "Registrar con cargo al bolsillo") : "",
    h("button", { class: "link-sutil", onclick: () => hacer({ accion: "ignorar" }) }, "Ya está registrado de otra forma")));
}

// ---------- correos del banco ----------

function filaCorreo(c: any) {
  const l = c.lectura;
  const fila: HTMLElement = h("button", { class: "row", onclick: () => abrirCorreo(c, fila) },
    tile(l ? (estiloCuenta[l.cuenta] ?? ["bank"])[0] : "alert", l ? (estiloCuenta[l.cuenta] ?? ["", "sky"])[1] : "rose"),
    h("div", { class: "txt" }, h("div", { class: "t dos" }, l?.contraparte || c.asunto || c.remitente), h("div", { class: "s larga" }, c.motivo)),
    l?.monto ? valorDe(l) : "", icon("right"));
  return fila;
}

function verVistos(xs: any[]) {
  sheet("Correos descartados", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, "Los que no movían plata y los que descartaron. Si alguno sí era un pago, ábrelo y devuélvelo a la lista."),
    h("div", { class: "group" }, xs.map(filaCorreo))));
}

function abrirCorreo(c: any, fila: HTMLElement) {
  const l = c.lectura ?? {};
  let cuenta = l.cuenta ?? "", sentido = l.sentido ? String(l.sentido) : "";
  const monto = inputPesos({ id: "ac-m" }, l.monto || undefined);
  const fecha = h("input", { type: "date", id: "ac-f", max: state.cat!.hoy, value: l.fecha || new Date(c.recibido).toLocaleDateString("en-CA", { timeZone: "America/Bogota" }) });
  const quien = h("input", { id: "ac-q", value: l.contraparte ?? "", maxlength: 160, placeholder: "Opcional" });
  let close = () => {};
  const hacer = async (body: any, msg: string) => {
    try { await api("POST", `/api/buzon/correos/${c.id}`, body); toast(msg); document.querySelectorAll(".scrim").forEach((s) => s.remove()); close(); irse(fila); }
    catch (e: any) { toast(e.message, true); }
  };
  const pendiente = c.estado === "por_ver";
  close = sheet(c.asunto || "Correo del banco", h("div", { class: "stack-gap" },
    c.motivo ? h("div", { class: "lock" }, icon("info"), c.motivo) : "",
    h("div", { class: "group" }, h("p", { class: "correo-texto" }, c.texto)),
    h("p", { class: "foot" }, `De ${c.remitente}, ${new Date(c.recibido).toLocaleString("es-CO", { timeZone: "America/Bogota", day: "numeric", month: "short", hour: "numeric", minute: "2-digit" })}`),
    pendiente ? [h("h2", { class: "sec" }, "Lo que vio el banco"),
      seg(cuentasBanco, cuenta, (v) => { cuenta = v; }, "Cuenta"),
      seg([["-1", "Salió"], ["1", "Entró"]], sentido as any, (v: string) => { sentido = v; }, "Entró o salió"),
      h("div", { class: "group" },
        h("div", { class: "field" }, h("label", { for: "ac-m" }, "Valor"), monto),
        h("div", { class: "field" }, h("label", { for: "ac-f" }, "Fecha"), fecha),
        h("div", { class: "field" }, h("label", { for: "ac-q" }, "A quién o de quién"), quien)),
      h("button", { class: "pill primary big", onclick: () => hacer({ accion: "agregar", cuenta, sentido: Number(sentido), monto: leerPesos(monto.value), fecha: fecha.value, contraparte: quien.value }, "Agregado a la conciliación") }, "Agregar a la conciliación"),
      h("button", { class: "pill big", onclick: () => hacer({ accion: "descartar" }, "Correo descartado") }, "Descartar")]
      : h("button", { class: "pill big", onclick: () => hacer({ accion: "reabrir" }, "Devuelto a la lista") }, "Devolver a la lista")));
}

function pegarAlerta() {
  const texto = h("textarea", { id: "al-tx", placeholder: "Pega aquí el mensaje de Bancolombia o Bold", maxlength: 2000 });
  const cargar = h("button", { class: "pill primary big", type: "submit" }, "Agregar alerta");
  const close = sheet("Pegar una alerta", h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!texto.value.trim()) return toast("Pega el texto de la alerta.", true);
    cargar.disabled = true;
    try {
      const x = await api("POST", "/api/alertas", { texto: texto.value });
      toast(`${x.linea.sentido > 0 ? "Entrada" : "Salida"} de ${pesos(x.linea.monto)} agregada`);
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); cargar.disabled = false; }
  } }, h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "al-tx" }, "Texto de la alerta"), texto)), cargar));
}

// ---------- subir capturas y extractos ----------

interface Fila { fecha: string; descripcion: string; monto: number; sentido: number; confianza: number; cuenta?: string; forzar?: boolean }
interface Leida { f: Fila; formato: string; archivo: number; dudosa: boolean; sw: HTMLInputElement }

/** La pieza central: cómo va el mes y un solo botón para subir lo del banco. */
function subir(faltan: number, listos: number, total: number) {
  const elegir = (accept: string) => h("input", { type: "file", accept, multiple: true, hidden: true, onchange: (e: Event) => {
    const i = e.target as HTMLInputElement;
    const fs = [...(i.files ?? [])];
    i.value = "";
    leer(fs);
  } });
  const ia = state.cat!.lectura;
  const archivos = elegir((ia ? "image/*,.pdf," : "") + ".csv,.txt,.xlsx,.xls");
  const pct = total ? Math.floor((listos / total) * 100) : 0;
  const aro = h("div", { class: "aro gran" + (pct === 100 ? "" : " sky"), role: "img", "aria-label": total ? `${pct} % cuadrado` : "Sin datos del banco" });
  aro.innerHTML = `<svg viewBox="0 0 74 74"><circle cx="37" cy="37" r="32"/>${pct ? `<circle cx="37" cy="37" r="32" pathLength="100" style="--p:${pct}"/>` : ""}</svg>`;
  aro.append(!total ? tile("bank", "sky") : pct === 100 ? tile("check", "mint") : h("span", {}, cifra(pct, "conciliar-pct", (n) => `${n} %`)));
  const reposo = total ? `${listos} de ${total} movimientos del banco ya cuadran.` : ia ? "Sube las capturas o el extracto y aquí aparece lo que falte registrar." : "Sube el extracto en CSV o Excel. La lectura de imágenes está apagada.";
  const estado = h("p", { "aria-live": "polite" }, reposo);
  const b1 = h("button", { class: "pill primary big", onclick: () => archivos.click() }, icon("gallery"), ia ? "Subir capturas o extracto" : "Subir extracto");
  const caja = h("section", { class: "subir" }, h("div", { class: "estado-mes" }, aro, h("div", {},
    h("h2", {}, faltan ? [cifra(faltan, "conciliar-faltan", String), " por resolver"] : total ? "Todo cuadrado" : "Empieza por el banco"), estado)), b1,
    h("p", { class: "pega" }, "También puedes arrastrar los archivos aquí o pegar una captura."), archivos);

  let leyendo = false;
  const leer = async (lista: File[]) => {
    if (!lista.length || leyendo) return;
    if (lista.length > 20) return toast("Sube hasta 20 archivos por vez.", true);
    leyendo = b1.disabled = true;
    caja.classList.add("leyendo");
    const filas: Leida[] = [], avisos: string[] = [], nombres: string[] = [];
    for (const [n, original] of lista.entries()) {
      estado.textContent = lista.length > 1 ? `Leyendo ${n + 1} de ${lista.length}…` : "Leyendo, puede tardar un minuto…";
      try {
        const fd = new FormData();
        fd.set("archivo", await aJPEG(original));
        const lec = await api("POST", "/api/extractos/leer", fd);
        nombres.push(original.name);
        avisos.push(...(lec.avisos ?? []));
        juntar(filas, lec.filas ?? [], lec.formato, n);
      } catch (err: any) { avisos.push(`No se pudo leer ${original.name}: ${err.message}`); }
    }
    leyendo = false;
    b1.disabled = false;
    caja.classList.remove("leyendo");
    estado.textContent = reposo;
    if (filas.length) vistaPrevia(nombres, filas, [...new Set(avisos)]);
    else toast(avisos[0] ?? "No se encontraron movimientos.", true);
  };
  caja.addEventListener("dragover", (e) => { e.preventDefault(); caja.classList.add("encima"); });
  caja.addEventListener("dragleave", (e) => { if (!caja.contains(e.relatedTarget as Node)) caja.classList.remove("encima"); });
  caja.addEventListener("drop", (e) => { e.preventDefault(); caja.classList.remove("encima"); leer([...(e.dataTransfer?.files ?? [])]); });
  const pegar = (e: ClipboardEvent) => {
    if (!caja.isConnected) return document.removeEventListener("paste", pegar);
    const fs = [...(e.clipboardData?.files ?? [])];
    if (fs.length && !document.querySelector(".scrim")) { e.preventDefault(); leer(fs); }
  };
  document.addEventListener("paste", pegar);
  return caja;
}

const igualA = (f: Fila) => `${f.fecha}|${f.sentido}|${f.monto}|${f.cuenta ?? ""}`;
const identica = (f: Fila) => `${igualA(f)}|${f.descripcion.toLowerCase().normalize("NFD").replace(/[^a-z0-9]/g, "")}`;

/** Las capturas suelen traslaparse: lo idéntico cuenta una vez y lo parecido se pregunta. */
function juntar(todas: Leida[], nuevas: Fila[], formato: string, archivo: number) {
  const usadas = new Set<Leida>();
  const previas = todas.slice();
  const resto: Fila[] = [];
  for (const f of nuevas) {
    const x = previas.find((p) => !usadas.has(p) && identica(p.f) === identica(f));
    if (x) usadas.add(x); else resto.push(f);
  }
  for (const f of resto) {
    const x = previas.find((p) => !usadas.has(p) && igualA(p.f) === igualA(f));
    if (x) usadas.add(x);
    todas.push({ f, formato, archivo, dudosa: !!x, sw: h("input", { type: "checkbox", checked: !x, "aria-label": `Incluir ${f.descripcion || "movimiento"} de ${pesos(f.monto)}` }) });
  }
}

function filaLeida(x: Leida, nota: string) {
  return h("label", { class: "row plain fila-extracto" }, x.sw,
    h("div", { class: "txt" }, h("div", { class: "t" }, x.f.descripcion || "Sin descripción"), h("div", { class: "s" + (nota ? " larga" : "") }, diaCorto(x.f.fecha) + nota)),
    valorDe(x.f));
}

function vistaPrevia(nombres: string[], filas: Leida[], avisos: string[]) {
  // El reporte de Bold ya dice su cuenta; para lo demás se pregunta.
  const falta = filas.some((x) => !x.f.cuenta);
  let cuenta = "", close = () => {};
  const resumen = h("div", { class: "trio" });
  const guardar = h("button", { class: "pill primary big" });
  const elegidas = () => filas.filter((x) => x.sw.checked);
  const pintar = () => {
    const xs = elegidas();
    const suma = (s: number) => xs.filter((x) => x.f.sentido === s).reduce((a, x) => a + x.f.monto, 0);
    resumen.replaceChildren(metrica("Entró", pesos(suma(1)), "pos"), metrica("Salió", pesos(suma(-1))), metrica("Movimientos", String(xs.length)));
    guardar.textContent = xs.length ? `Cruzar ${plural(xs.length, "movimiento", "movimientos")}` : "Elige al menos un movimiento";
    guardar.disabled = !xs.length;
  };
  filas.sort((a, b) => b.f.fecha.localeCompare(a.f.fecha));
  filas.forEach((x) => x.sw.addEventListener("change", pintar));
  guardar.addEventListener("click", async () => {
    if (falta && !cuenta) return toast("Elige de qué cuenta es.", true);
    guardar.disabled = true;
    guardar.textContent = "Cruzando…";
    try {
      const r = await guardarFilas(elegidas(), cuenta);
      close();
      contarResultado(r, cuenta);
    } catch (err: any) { toast(err.message, true); pintar(); }
  });
  pintar();
  close = sheet("Revisa lo que se leyó", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, nombres.length === 1 ? nombres[0] : `${nombres.length} archivos`),
    falta ? h("h2", { class: "sec" }, "¿De qué cuenta es?") : "",
    falta ? seg(cuentasBanco, "", (v) => { cuenta = v; }, "Cuenta") : "",
    resumen,
    avisos.length ? h("div", { class: "group" }, avisos.map((a) => h("div", { class: "alert" }, tile("info", "butter"), h("div", { class: "t" }, a)))) : "",
    h("div", { class: "group" }, filas.map((x) => filaLeida(x, x.dudosa ? ". Puede estar repetido en otra captura: márcalo si fue otro pago" : x.f.confianza < 80 ? ". Leído con duda, compáralo con la captura" : ""))),
    h("p", { class: "foot" }, "Quita lo que no corresponda. Esto no registra gastos ni ventas: solo guarda lo que vio el banco para cruzarlo."),
    guardar));
}

interface Resultado { nuevas: number; repetidas: number; ya: number; emparejadas: number; posibles: Leida[] }

async function guardarFilas(xs: Leida[], cuenta: string): Promise<Resultado> {
  const out: Resultado = { nuevas: 0, repetidas: 0, ya: 0, emparejadas: 0, posibles: [] };
  for (const formato of new Set(xs.map((x) => x.formato))) {
    const r = await api("POST", "/api/extractos", { cuenta: cuenta || "bold_datafono", formato, filas: xs.filter((x) => x.formato === formato).map((x) => x.f) });
    out.nuevas += r.nuevas; out.repetidas += r.repetidas; out.ya += r.ya_por_alerta; out.emparejadas += r.emparejadas;
    out.posibles.push(...(r.posibles as Fila[]).map((f) => ({ f, formato, archivo: 0, dudosa: true, sw: h("input", { type: "checkbox", "aria-label": `Incluir ${pesos(f.monto)}` }) })));
  }
  return out;
}

function contarResultado(r: Resultado, cuenta: string) {
  const final = () => { if (location.hash !== "#/conciliar") location.hash = "#/conciliar"; else refrescar(); };
  const fila = (ic: string, col: string, t: string, n: number) => n ? h("div", { class: "row" }, tile(ic, col), h("div", { class: "txt t" }, t), h("div", { class: "v" }, String(n))) : "";
  let close = () => {};
  const agregar = h("button", { class: "pill big", onclick: async () => {
    const xs = r.posibles.filter((x) => x.sw.checked);
    if (!xs.length) return toast("Marca los que sí fueron otro pago.", true);
    xs.forEach((x) => (x.f.forzar = true));
    agregar.disabled = true;
    try { const n = await guardarFilas(xs, cuenta); toast(`${plural(n.nuevas, "agregado", "agregados")}`); close(); }
    catch (e: any) { toast(e.message, true); agregar.disabled = false; }
  } }, "Agregar los marcados");
  close = sheet("Listo", h("div", { class: "stack-gap" },
    h("div", { class: "group" },
      fila("download", "sky", "Nuevos del banco", r.nuevas),
      fila("check", "mint", "Cuadraron con lo registrado", r.emparejadas),
      fila("undo", "lav", "Ya habían llegado por otro lado", r.ya),
      fila("undo", "lav", "Ya se habían subido", r.repetidas)),
    r.posibles.length ? [h("h2", { class: "sec" }, "¿Son otros pagos?"),
      h("p", { class: "foot" }, "Ya hay uno del mismo día y valor con otra descripción. No se guardaron: márcalos solo si fueron pagos distintos."),
      h("div", { class: "group" }, r.posibles.map((x) => filaLeida(x, ""))), agregar] : "",
    h("button", { class: "pill primary big", onclick: () => close() }, "Ver qué falta")), final);
}
