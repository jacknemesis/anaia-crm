// Bolsillos (utilidades por socia) y Ajustes (porcentajes, saldos de arranque,
// categorías, usuarios). Solo socias.
import { h, api, pesos, cifra, tile, toast, inputPesos, leerPesos, sheet, inputPIN, pinNuevo, plural, diaCorto, fechaLarga, moverMes, conCuentaGoogle } from "./lib";
import { icon, estiloBolsillo, estiloCuenta } from "./icons";
import { state, refrescar, cargarCatalogo, Categoria } from "./state";
import { seccionWhatsApp, seccionCorreo } from "./whatsapp";
import { seccionCalendario } from "./agenda";

export async function vistaBolsillos(root: HTMLElement) {
  const r = await api("GET", `/api/resumen?mes=${state.cat!.hoy.slice(0, 7)}`);
  const bols: any[] = r.bolsillos ?? [];
  const socias = bols.filter((b) => b.socio_id);
  const fondos = bols.filter((b) => !b.socio_id);
  const estilo = (b: any) => estiloBolsillo[b.clave] ?? ["pocket", "lav"];
  const conPlata = fondos.filter((b) => b.saldo), vacios = fondos.filter((b) => !b.saldo);
  const nota = (b: any) => b.saldo < 0 ? "Anticipo: se cubre con el próximo reparto" : b.clave === "por_pagar" ? "Arriendo y sueldos por pagar" : b.clave === "sobrante" ? "Solo lo ven las socias" : "";
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Bolsillos"), h("p", {}, "La plata que ya tiene dueño"))),
    h("div", { class: "bols" }, socias.map((b) => h("section", { class: `bol ${estilo(b)[1]}` }, h("span", { class: "k" }, b.nombre.replace("Utilidades ", "")),
      h("b", { class: b.saldo < 0 ? "neg" : "" }, cifra(b.saldo, `bol-${b.id}`)), h("small", {}, b.saldo < 0 ? "Anticipo del próximo reparto" : "Disponible")))),
    h("h2", { class: "sec" }, "Fondos"),
    h("div", { class: "group" }, conPlata.map((b) => h("div", { class: "row" }, tile(...(estilo(b) as [string, string])),
      h("div", { class: "txt" }, h("div", { class: "t" }, b.nombre), nota(b) ? h("div", { class: "s" }, nota(b)) : ""), h("div", { class: "v" + (b.saldo < 0 ? " neg" : "") }, cifra(b.saldo, `bol-${b.id}`)))),
      vacios.length ? h("div", { class: "row plain" }, h("div", { class: "txt s larga" }, `En cero: ${vacios.map((b) => b.nombre).join(", ")}.`)) : ""),
    h("p", { class: "foot" }, "Para usar esta plata: Registrar, De un bolsillo."));
}

// ---------- Ajustes: un menú y una sola cosa a la vez ----------

type Seccion = { id: string; nombre: string; ico: string; color: string; estado: string; mal?: boolean; explica: string; cuerpo: () => Node };
let subPintada = "";

export async function vistaAjustes(root: HTMLElement) {
  const nada = () => null;
  const hoy = state.cat!.hoy;
  const [a, wa, correo, buzon, agenda] = await Promise.all([api("GET", "/api/ajustes"),
    api("GET", "/api/whatsapp/estado").catch(nada), api("GET", "/api/correo").catch(nada), api("GET", "/api/buzon").catch(nada), api("GET", `/api/agenda?desde=${hoy}&hasta=${moverMes(hoy.slice(0, 7), 1)}-02`).catch(nada)]);
  const sub = location.hash.split("/")[2] ?? "";
  const activos = a.usuarios.filter((u: any) => u.activo).length;
  const cats = a.categorias.filter((c: Categoria) => c.activa).length;
  const grupo = wa?.grupos?.find((g: any) => g.activo)?.nombre;
  const conPin = a.config.requiere_pin === "true";

  const grupos: [string, Seccion[]][] = [
    ["El spa", [
      { id: "equipo", nombre: "Equipo y entrada", ico: "user", color: "rose", estado: `${plural(activos, "persona", "personas")}, ${conPin ? "con PIN" : "sin PIN"}`, mal: !conPin, explica: "Quién entra y qué puede ver.", cuerpo: () => equipo(a) },
      { id: "reparto", nombre: "Reparto y diezmo", ico: "heart", color: "lav", estado: `Diezmo ${pct(Number(a.config.diezmo_pct_bp))} %`, explica: "Cómo se parte lo que queda al cerrar el mes.", cuerpo: () => reparto(a) },
      { id: "categorias", nombre: "Categorías de gasto", ico: "tag", color: "peach", estado: plural(cats, "en uso", "en uso"), explica: "En qué se clasifica cada gasto al registrarlo.", cuerpo: () => categorias(a) },
      { id: "arranque", nombre: "Saldos de arranque", ico: "scale", color: "butter", estado: `Desde el ${diaCorto(a.config.fecha_corte)}`, explica: "Con cuánto empezó cada cuenta. Todo lo demás se calcula desde aquí.", cuerpo: () => arranque(a) },
    ]],
    ["Lo que llega solo", [
      { id: "banco", nombre: "Alertas del banco", ico: "bank", color: "sky", estado: buzon?.error ? "Hay que revisarlo" : buzon?.conectado ? "Conectado" : "Sin conectar", mal: !!buzon?.error, explica: "Los avisos de Bancolombia y Bold que llegan al Gmail del spa.", cuerpo: () => seccionBuzon(buzon) },
      { id: "calendario", nombre: "Google Calendar", ico: "google", color: "rose", estado: agenda?.google.error ? "Hay que revisarlo" : agenda?.google.conectado ? plural(agenda.google.calendarios.length, "calendario", "calendarios") : "Sin conectar", mal: !!agenda?.google.error, explica: "Las citas del calendario de Google, dentro de la Agenda.", cuerpo: () => seccionCalendario(agenda?.google ?? null) },
      { id: "whatsapp", nombre: "Grupo de WhatsApp", ico: "list", color: "mint", estado: wa?.estado === "conectado" ? grupo ?? "Falta elegir el grupo" : "Sin conectar", explica: "Los gastos y fotos que reportan en el grupo.", cuerpo: seccionWhatsApp },
      { id: "correo", nombre: "Correo de avisos", ico: "share", color: "lav", estado: correo?.conectado ? (correo.aviso ? "Aviso diario encendido" : "Conectado") : "Sin conectar", explica: "Un recordatorio por correo si quedan gastos por revisar.", cuerpo: seccionCorreo },
      { id: "ia", nombre: "Lectura con IA", ico: "eye", color: "butter", estado: state.cat!.lectura ? "Encendida" : "Apagada", explica: "Lee las capturas, los PDF y las fotos de recibos.", cuerpo: lecturaIA },
    ]],
  ];
  const todas = grupos.flatMap(([, xs]) => xs);
  // En el computador siempre hay algo abierto; en el celular primero se ve la lista.
  const actual = todas.find((x) => x.id === sub) ?? todas[0];
  const cambio = subPintada !== actual.id;
  subPintada = actual.id;

  root.classList.toggle("con-sub", !!sub);
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Ajustes"))),
    h("div", { class: "ajustes", "data-sub": sub },
      h("nav", { class: "menu", "aria-label": "Ajustes" }, grupos.map(([t, xs]) => [h("h2", {}, t),
        h("div", { class: "group" }, xs.map((x) => h("button", { class: "row", "aria-current": x === actual ? "true" : null, onclick: () => (location.hash = `#/ajustes/${x.id}`) },
          tile(x.ico, x.color), h("div", { class: "txt" }, h("div", { class: "t" }, x.nombre), h("div", { class: "s" + (x.mal ? " neg" : "") }, x.estado)), icon("right"))))])),
      h("section", { class: "panel-aj" + (cambio ? " entra" : ""), "aria-label": actual.nombre },
        h("button", { class: "volver", onclick: () => (location.hash = "#/ajustes") }, icon("left"), "Ajustes"),
        h("header", {}, h("h2", {}, actual.nombre), h("p", {}, actual.explica)),
        actual.cuerpo())));
  if (cambio && sub) window.scrollTo(0, 0);
}

const pct = (bp: number) => String(bp / 100).replace(".", ",");
const leerPct = (v: string) => parseFloat(v.replace(",", "."));

function equipo(a: any) {
  const roles: Record<string, string> = { socia: "Socia", staff: "Planta", turno: "Turno" };
  return h("div", {},
    h("div", { class: "group" }, a.usuarios.map((u: any) => h("button", { class: "row", onclick: () => editarUsuario(u) },
      h("span", { class: `avatar sm ${u.rol === "socia" ? "rose" : u.rol === "staff" ? "sky" : "mint"}` }, u.nombre[0]),
      h("div", { class: "txt" }, h("div", { class: "t" }, u.nombre), h("div", { class: "s" }, [roles[u.rol], u.activo ? "" : "no puede entrar", u.pin_definido ? "" : "sin PIN"].filter(Boolean).join(", "))),
      icon("right")))),
    h("div", { class: "botonera" }, h("button", { class: "pill sm", onclick: () => editarUsuario() }, icon("plus"), "Agregar persona")),
    h("h2", { class: "sec" }, "Entrada"),
    seccionPIN(a));
}

function reparto(a: any) {
  const campo = (valor: string, attrs: any) => h("input", { inputmode: "decimal", placeholder: "0", value: valor, ...attrs });
  const diezmo = campo(pct(Number(a.config.diezmo_pct_bp)), { id: "cfg-diezmo" });
  const socias = a.socios.map((s: any) => ({ s, inp: campo(s.pct_bp != null ? pct(s.pct_bp) : "", { id: `so-${s.id}` }) }));
  const partes = h("div", { class: "partes", "aria-hidden": "true" });
  const suma = h("p", { class: "foot", "aria-live": "polite" });
  const guardar = h("button", { class: "pill primary guardar" }, "Guardar reparto");
  const leer = () => ({ d: leerPct(diezmo.value), ps: socias.map((x: any) => leerPct(x.inp.value) || 0) as number[] });
  const pintar = () => {
    const { d, ps } = leer();
    const total = ps.reduce((x, y) => x + y, 0);
    const resto = 100 - (d || 0);
    partes.replaceChildren(...[["Diezmo", d || 0, "mint"], ...socias.map((x: any, i: number) => [x.s.nombre, resto * ps[i] / 100, ["rose", "lav"][i % 2]])]
      .filter(([, v]) => (v as number) > 0).map(([n, v, c]) => h("i", { class: c as string, style: `flex:${v}` }, n as string)));
    const bien = Math.abs(total - 100) < 0.001;
    suma.textContent = bien ? "Las partes de las socias suman 100 %." : `Las partes de las socias suman ${total.toLocaleString("es-CO")} %. Deben sumar 100 %.`;
    suma.className = "foot" + (bien ? "" : " neg");
  };
  [diezmo, ...socias.map((x: any) => x.inp)].forEach((i: HTMLInputElement) => i.addEventListener("input", pintar));
  pintar();
  guardar.addEventListener("click", async () => {
    const { d, ps } = leer();
    if (isNaN(d) || d < 0 || d > 100) return toast("El diezmo va entre 0 y 100 %.", true);
    if (Math.abs(ps.reduce((x, y) => x + y, 0) - 100) >= 0.001) return toast("Las partes de las socias deben sumar 100 %.", true);
    guardar.disabled = true;
    try {
      const bp = String(Math.round(d * 100));
      if (bp !== a.config.diezmo_pct_bp) await api("PUT", "/api/ajustes/config", { diezmo_pct_bp: bp });
      for (const [i, x] of socias.entries()) {
        const v = Math.round(ps[i] * 100);
        if (v !== x.s.pct_bp) await api("PUT", `/api/ajustes/socios/${x.s.id}`, { pct_bp: v, sueldo_mensual: x.s.sueldo_mensual });
      }
      toast("Reparto guardado");
      refrescar();
    } catch (e: any) { toast(e.message, true); guardar.disabled = false; }
  });
  const fila = (id: string, n: string, i: Node) => h("div", { class: "field" }, h("label", { for: id }, n), h("span", { class: "campo-pct" }, i, "%"));
  return h("div", {}, partes,
    h("h2", { class: "sec" }, "Primero se aparta"),
    h("div", { class: "group" }, fila("cfg-diezmo", "Diezmo", diezmo)),
    h("h2", { class: "sec" }, "Lo que queda se reparte"),
    h("div", { class: "group" }, socias.map((x: any) => fila(`so-${x.s.id}`, x.s.nombre, x.inp))), suma,
    guardar,
    h("p", { class: "foot" }, "Vale para los próximos cierres. Los meses ya cerrados no cambian."));
}

function categorias(a: any) {
  const detalle = (c: Categoria) => [c.monto_fijo ? `${pesos(c.monto_fijo)} cada mes` : c.es_fijo_mensual ? "Una vez al mes" : "",
    c.regla_mes === "anterior" ? "cuenta en el mes anterior" : "", c.regla_mes === "cupo" ? `vale de sueldo${c.tope_mensual ? ` hasta ${pesos(c.tope_mensual)}` : ""}` : c.tope_mensual ? `tope ${pesos(c.tope_mensual)}` : ""].filter(Boolean).join(", ") || "Variable";
  const fila = (c: Categoria) => h("button", { class: "row", onclick: () => editarCategoria(c) },
    tile(c.tipo_mov === "gasto" ? "tag" : c.tipo_mov === "comision_bold" ? "card" : "bank", c.activa ? "peach" : "butter"),
    h("div", { class: "txt" }, h("div", { class: "t" }, c.nombre), h("div", { class: "s" }, detalle(c))), icon("right"));
  const porGrupo = new Map<string, Categoria[]>();
  for (const c of a.categorias as Categoria[]) if (c.activa) { const g = c.grupo || c.nombre; porGrupo.set(g, [...(porGrupo.get(g) ?? []), c]); }
  const varias = [...porGrupo].filter(([, xs]) => xs.length > 1), solas = [...porGrupo].filter(([, xs]) => xs.length === 1).flatMap(([, xs]) => xs);
  const quietas = (a.categorias as Categoria[]).filter((c) => !c.activa);
  return h("div", {},
    h("button", { class: "pill sm", onclick: () => editarCategoria() }, icon("plus"), "Nueva categoría"),
    varias.map(([g, xs]) => [h("h2", { class: "sec" }, g), h("div", { class: "group" }, xs.map(fila))]),
    solas.length ? [h("h2", { class: "sec" }, varias.length ? "Otras" : "En uso"), h("div", { class: "group" }, solas.map(fila))] : "",
    quietas.length ? h("details", { class: "grupo-gasto", style: "margin-top:20px" }, h("summary", { class: "row plain" }, h("div", { class: "txt t" }, `${plural(quietas.length, "categoría que ya no se usa", "categorías que ya no se usan")}`)),
      h("div", { class: "group" }, quietas.map(fila))) : "");
}

/** Se ven quietos. Cambiarlos mueve todos los saldos, así que se confirma con el antes y el después. */
function arranque(a: any) {
  const caja = h("div", {});
  const filas = [
    ...a.cuentas.map((x: any) => ({ x, de: "cuentas", est: estiloCuenta[x.clave] ?? ["wallet", "sky"] })),
    ...a.bolsillos.map((x: any) => ({ x, de: "bolsillos", est: estiloBolsillo[x.clave] ?? ["pocket", "lav"] }))];
  const lista = (de: string, valor: (f: any) => Node) => h("div", { class: "group saldos" }, filas.filter((f) => f.de === de).map((f) =>
    h("div", { class: "row" }, tile(f.est[0], f.est[1]), h("div", { class: "txt t" }, f.x.nombre), valor(f))));
  const ver = () => {
    const v = (f: any) => h("div", { class: "v" }, pesos(f.x.saldo_inicial));
    caja.replaceChildren(
      h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, "Las cuentas empiezan el"), h("span", { class: "dato" }, fechaLarga(a.config.fecha_corte)))),
      h("h2", { class: "sec" }, "Cuentas"), lista("cuentas", v), h("h2", { class: "sec" }, "Bolsillos"), lista("bolsillos", v),
      h("div", { class: "botonera" }, h("button", { class: "pill", onclick: editar }, icon("lock"), "Cambiar saldos de arranque")),
      h("p", { class: "foot" }, "Están quietos a propósito: un cambio aquí mueve el saldo de hoy de esa cuenta."));
  };
  const editar = () => {
    const corte = h("input", { type: "date", id: "cfg-corte", value: a.config.fecha_corte });
    const inps = new Map<any, HTMLInputElement>(filas.map((f) => [f, inputPesos({ "aria-label": `Saldo de arranque de ${f.x.nombre}` }, f.x.saldo_inicial)]));
    caja.replaceChildren(
      h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "cfg-corte" }, "Las cuentas empiezan el"), corte)),
      h("h2", { class: "sec" }, "Cuentas"), lista("cuentas", (f) => inps.get(f)!), h("h2", { class: "sec" }, "Bolsillos"), lista("bolsillos", (f) => inps.get(f)!),
      h("div", { class: "botonera" }, h("button", { class: "pill primary", onclick: () => confirmar(corte.value, inps) }, "Revisar cambios"), h("button", { class: "pill", onclick: ver }, "Cancelar")));
  };
  const confirmar = (corte: string, inps: Map<any, HTMLInputElement>) => {
    if (!corte) return toast("Escribe desde qué día empiezan las cuentas.", true);
    const cambios = filas.map((f) => ({ f, nuevo: leerPesos(inps.get(f)!.value) })).filter((c) => c.nuevo !== c.f.x.saldo_inicial);
    const otraFecha = corte !== a.config.fecha_corte;
    if (!cambios.length && !otraFecha) { toast("No cambiaste nada"); return ver(); }
    const ok = h("button", { class: "pill primary big", onclick: async () => {
      ok.disabled = true;
      try {
        const cuerpo: any = { cuentas: {}, bolsillos: {} };
        cambios.forEach((c) => (cuerpo[c.f.de][c.f.x.id] = c.nuevo));
        if (cambios.length) await api("PUT", "/api/ajustes/saldos-iniciales", cuerpo);
        if (otraFecha) await api("PUT", "/api/ajustes/config", { fecha_corte: corte });
        toast("Saldos de arranque guardados"); close(); await cargarCatalogo(); refrescar();
      } catch (e: any) { toast(e.message, true); ok.disabled = false; }
    } }, "Sí, cambiar");
    const close = sheet("¿Cambiar el arranque?", h("div", { class: "stack-gap" },
      h("div", { class: "group" },
        otraFecha ? h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, "Fecha en que empiezan"), h("div", { class: "s" }, `Antes, ${diaCorto(a.config.fecha_corte)}`)), h("div", { class: "v" }, diaCorto(corte))) : "",
        cambios.map((c) => h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, c.f.x.nombre), h("div", { class: "s" }, `Antes, ${pesos(c.f.x.saldo_inicial)}`)), h("div", { class: "v" }, pesos(c.nuevo))))),
      h("p", { class: "foot" }, "El saldo de hoy de cada una se mueve en la misma diferencia. Los movimientos registrados no cambian."), ok));
  };
  ver();
  return caja;
}

function seccionBuzon(inicial: any) {
  const caja = h("div", {});
  const con = async (b: HTMLButtonElement, f: () => Promise<void>) => { b.disabled = true; try { await f(); } catch (e: any) { toast(e.message, true); } finally { b.disabled = false; } };
  const formulario = (b: any) => {
    const correo = h("input", { id: "bz-c", inputmode: "email", autocapitalize: "none", autocomplete: "off", placeholder: "correo@gmail.com", value: b?.correo ?? "" });
    const clave = h("input", { id: "bz-k", type: "password", autocomplete: "off", placeholder: "16 letras" });
    const desde = h("input", { id: "bz-d", type: "date", value: b?.desde ?? state.cat!.hoy, max: state.cat!.hoy });
    const cuatro = (id: string, v?: string) => h("input", { id, inputmode: "numeric", maxlength: 4, placeholder: "Últimos 4 números", value: v ?? "" });
    const tb = cuatro("bz-b", b?.term_bancolombia), to = cuatro("bz-o", b?.term_bold);
    const ok = h("button", { class: "pill primary guardar", onclick: () => con(ok, async () => {
      ok.textContent = "Probando con Google…";
      try {
        pintar(await api("PUT", "/api/buzon", { correo: correo.value.trim(), clave: clave.value, desde: desde.value, term_bancolombia: tb.value.trim(), term_bold: to.value.trim() }));
        toast("Gmail conectado");
        api("POST", "/api/buzon/leer").then(refrescar).catch((e: any) => toast(e.message, true));
      } finally { ok.textContent = "Conectar Gmail"; }
    }) }, "Conectar Gmail");
    caja.replaceChildren(
      h("h2", { class: "sec" }, "1. Activa la verificación en dos pasos"),
      h("p", { class: "foot" }, "Elige la cuenta del spa. Si ya está activa, sigue con el paso 2."),
      h("div", { class: "botonera" }, h("a", { class: "pill sm", href: conCuentaGoogle("https://myaccount.google.com/signinoptions/twosv"), target: "_blank", rel: "noopener" }, "Abrir verificación")),
      h("h2", { class: "sec" }, "2. Crea una contraseña de aplicación"),
      h("p", { class: "foot" }, "Gmail no deja usar la contraseña normal. Elige otra vez la cuenta del spa, ponle el nombre Anaia y copia las 16 letras. Si Google dice que la opción no está disponible, falta el paso 1 o abriste otra cuenta."),
      h("div", { class: "botonera" }, h("a", { class: "pill sm", href: conCuentaGoogle("https://myaccount.google.com/apppasswords"), target: "_blank", rel: "noopener" }, "Crear contraseña")),
      h("h2", { class: "sec" }, "3. Conéctala aquí"),
      h("div", { class: "group" },
        h("div", { class: "field" }, h("label", { for: "bz-c" }, "Gmail"), correo),
        h("div", { class: "field" }, h("label", { for: "bz-k" }, "Contraseña de aplicación"), clave),
        h("div", { class: "field" }, h("label", { for: "bz-b" }, "Cuenta Bancolombia"), tb),
        h("div", { class: "field" }, h("label", { for: "bz-o" }, "Cuenta Bold"), to),
        h("div", { class: "field" }, h("label", { for: "bz-d" }, "Leer alertas desde"), desde)),
      ok,
      h("p", { class: "foot" }, "El CRM solo pide los correos de Bancolombia y Bold, y no borra ni marca nada como leído. Pero esa contraseña, por sí sola, sirve para abrir todo el buzón: se guarda cifrada, no se vuelve a mostrar y puedes quitarla desde Google cuando quieras."));
  };
  const pintar = (b: any) => {
    if (!b?.conectado) return formulario(b);
    const leer = h("button", { class: "pill sm", onclick: () => con(leer, async () => { const n = await api("POST", "/api/buzon/leer"); toast(n.nuevos ? plural(n.nuevos, "alerta nueva", "alertas nuevas") : "No hay alertas nuevas"); refrescar(); }) }, "Leer ahora");
    const quitar = h("button", { class: "pill sm riesgo", onclick: () => con(quitar, async () => { pintar(await api("DELETE", "/api/buzon")); toast("Gmail desconectado"); refrescar(); }) }, "Desconectar");
    const dato = (k: string, v: string) => h("div", { class: "field" }, h("span", { class: "l" }, k), h("span", { class: "dato" }, v));
    caja.replaceChildren(
      b.error ? h("div", { class: "lock", style: "margin-bottom:14px" }, icon("alert"), b.error) : "",
      h("div", { class: "group" }, dato("Gmail", b.correo),
        dato("Última lectura", b.leido ? new Date(b.leido).toLocaleString("es-CO", { timeZone: "America/Bogota", day: "numeric", month: "short", hour: "numeric", minute: "2-digit" }) : "Todavía no"),
        dato("Lee desde", diaCorto(b.desde)), dato("Cuentas del spa", `Bancolombia ${b.term_bancolombia}, Bold ${b.term_bold}`)),
      h("div", { class: "botonera" }, leer, h("button", { class: "pill sm", onclick: () => formulario(b) }, "Cambiar datos"), quitar),
      h("p", { class: "foot" }, "Lee cada dos minutos. Cada alerta aparece en Conciliar y se cruza con lo registrado; ninguna crea gastos ni ventas. Al desconectarlo se borra la contraseña y se conserva lo que ya llegó."));
  };
  pintar(inicial);
  return caja;
}

function lecturaIA() {
  const si = state.cat!.lectura;
  const fila = (ic: string, col: string, t: string, s: string) => h("div", { class: "row" }, tile(ic, col), h("div", { class: "txt" }, h("div", { class: "t" }, t), h("div", { class: "s larga" }, s)));
  return h("div", {},
    h("div", { class: "group" }, h("div", { class: "alert" }, tile(si ? "check" : "alert", si ? "mint" : "rose"), h("div", { class: "t" }, si ? "Encendida: el servidor tiene su llave de IA." : "Apagada: el servidor no tiene llave de IA. Se registra a mano y se suben CSV o Excel."))),
    h("h2", { class: "sec" }, "Para qué se usa"),
    h("div", { class: "group" },
      fila("receipt", "peach", "Recibos y comprobantes", "Propone el valor, la fecha y a quién se pagó"),
      fila("gallery", "sky", "Capturas y extractos en PDF", "Saca cada movimiento para cruzarlo en Conciliar"),
      fila("list", "mint", "Mensajes del grupo", "Distingue un gasto de una conversación"),
      fila("bank", "lav", "Alertas con formato nuevo", "Solo cuando el banco cambia el texto del correo")),
    h("p", { class: "foot" }, "La IA propone y una socia decide. Nada de lo que lee entra a las cuentas sin revisarlo."));
}

function editarCategoria(c?: Categoria) {
  const nombre = h("input", { id: "cat-n", value: c?.nombre ?? "", placeholder: "Ej. Aseo" });
  const fijo = h("input", { type: "checkbox", class: "toggle", id: "cat-f", role: "switch", checked: !!c?.es_fijo_mensual });
  const anterior = h("input", { type: "checkbox", class: "toggle", id: "cat-a", role: "switch", checked: c?.regla_mes === "anterior" });
  const activa = h("input", { type: "checkbox", class: "toggle", id: "cat-on", role: "switch", checked: c ? c.activa : true });
  const tope = inputPesos({ id: "cat-t", placeholder: "Sin tope" }, c?.tope_mensual ?? undefined);
  const montoFijo = inputPesos({ id: "cat-mf", placeholder: "No es fijo" }, c?.monto_fijo ?? undefined);
  const grupos = [...new Set(state.cat!.categorias.map((x) => x.grupo).filter(Boolean))] as string[];
  const dentro = h("select", { id: "cat-g" }, h("option", { value: "" }, "Ninguna"), grupos.map((g) => h("option", { value: g }, g)));
  const tipo = h("select", { id: "cat-tipo" }, [["gasto", "Gasto"], ["comision_bold", "Comisión Bold"], ["cargo_bancario", "Cargo bancario"]].map(([v, t]) => h("option", { value: v, selected: c?.tipo_mov === v }, t)));
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      await api("POST", "/api/ajustes/categorias", { id: c?.id ?? 0, nombre: nombre.value.trim(), es_fijo_mensual: fijo.checked,
        regla_mes: c?.regla_mes === "cupo" ? "cupo" : anterior.checked ? "anterior" : "mismo", tope_mensual: leerPesos(tope.value) || null, tipo_mov: tipo.value, activa: activa.checked, ...(c ? {} : { grupo: dentro.value }) });
      if (c && c.regla_mes !== "cupo" && leerPesos(montoFijo.value) !== (c.monto_fijo ?? 0))
        await api("PUT", `/api/ajustes/fijos/${c.id}`, { monto: leerPesos(montoFijo.value) });
      toast("Categoría guardada"); close(); await cargarCatalogo(); refrescar();
    } catch (err: any) { toast(err.message, true); }
  } },
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "cat-n" }, "Nombre"), nombre),
      c ? "" : h("div", { class: "field" }, h("label", { for: "cat-g" }, "Dentro de"), dentro),
      h("div", { class: "field" }, h("label", { for: "cat-tipo" }, "Se registra como"), tipo),
      c?.regla_mes === "cupo" ? h("div", { class: "field" }, h("label", { for: "cat-t" }, "Sueldo mensual"), tope)
        : h("div", { class: "field" }, h("label", { for: "cat-t" }, "Tope mensual"), tope),
      c && c.regla_mes !== "cupo" ? h("div", { class: "field" }, h("label", { for: "cat-mf" }, "Valor fijo cada mes"), montoFijo) : ""),
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "cat-f" }, "Se paga una vez al mes"), fijo),
      c?.regla_mes === "cupo" ? h("div", { class: "field" }, h("span", { class: "l" }, "Vale de sueldo"), h("span", { class: "hint", style: "margin-left:auto;text-align:right" }, "Llena el mes abierto más antiguo hasta el tope"))
        : h("div", { class: "field" }, h("label", { for: "cat-a" }, "Va al mes anterior"), anterior),
      c ? h("div", { class: "field" }, h("label", { for: "cat-on" }, "Activa"), activa) : ""),
    h("p", { class: "foot" }, "Valor fijo cada mes: el cierre lo cuenta como gasto aunque no se haya pagado y lo deja en Por pagar hasta que llegue el comprobante. Mes anterior: el arriendo pagado el 3 de diciembre cuenta en noviembre."),
    h("button", { class: "pill primary big", type: "submit" }, "Guardar categoría"));
  close = sheet(c ? c.nombre : "Nueva categoría", form);
}

function editarUsuario(u?: any) {
  const nombre = h("input", { id: "u-n", placeholder: "Nombre", value: u?.nombre ?? "", disabled: !!u });
  const rol = h("select", { id: "u-r", disabled: !!u }, [["turno", "Turno"], ["staff", "Planta"], ["socia", "Socia"]].map(([v, t]) => h("option", { value: v, selected: u?.rol === v }, t)));
  const pin = pinNuevo(!!u);
  const activo = h("input", { type: "checkbox", class: "toggle", id: "u-a", role: "switch", checked: u ? u.activo : true });
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      if (u) await api("PUT", `/api/ajustes/usuarios/${u.id}`, { pin: pin.leer(), activo: activo.checked });
      else await api("POST", "/api/ajustes/usuarios", { nombre: nombre.value.trim(), rol: rol.value, pin: pin.leer() });
      toast(u ? "Cambios guardados" : "Persona agregada"); close(); refrescar();
    } catch (err: any) { toast(err.message, true); }
  } },
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "u-n" }, "Nombre"), nombre),
      h("div", { class: "field" }, h("label", { for: "u-r" }, "Rol"), rol),
      pin.campos,
      u ? h("div", { class: "field" }, h("label", { for: "u-a" }, "Puede entrar"), activo) : ""),
    h("p", { class: "foot" }, "Turno: gastos de caja y arqueo. Planta: además ventas y traslados. Socia: todo, incluidas utilidades y cierre."),
    h("button", { class: "pill primary big", type: "submit" }, u ? "Guardar cambios" : "Agregar persona"));
  close = sheet(u ? u.nombre : "Nueva persona", form);
}

function seccionPIN(a: any) {
  const activo = a.config.requiere_pin === "true";
  const sinPin = a.usuarios.filter((u: any) => u.activo && !u.pin_definido).map((u: any) => u.nombre);
  const sw = h("input", { type: "checkbox", class: "toggle", id: "pin-on", role: "switch", checked: activo });
  sw.addEventListener("change", () => {
    const encender = sw.checked;
    sw.checked = activo; // cambia solo cuando el servidor lo confirma
    if (encender && sinPin.length) return toast(`Primero ponle PIN a: ${sinPin.join(", ")}`, true);
    confirmarPIN(encender);
  });
  return h("div", {},
    h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "pin-on" }, "Pedir PIN al entrar"), sw)),
    h("p", { class: activo ? "foot" : "foot neg" }, activo
      ? "Cada persona entra con su PIN de 6 a 8 números. Tras 5 intentos fallidos, su entrada se bloquea 15 minutos."
      : sinPin.length
        ? `Sin PIN, cualquiera con el enlace entra como socia. Primero ponle un PIN de 6 a 8 números a: ${sinPin.join(", ")} (toca cada nombre).`
        : "Sin PIN, cualquiera con el enlace entra como socia. Enciéndelo antes de cargar datos reales."));
}

// Encender o apagar el PIN se confirma con el PIN propio.
function confirmarPIN(encender: boolean) {
  const { el: pin, ver } = inputPIN("pin-c", "6 a 8 números");
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      await api("PUT", "/api/ajustes/pin", { activo: encender, pin: pin.value.trim() });
      close();
      if (encender) return location.reload(); // todas las sesiones quedaron cerradas
      toast("PIN apagado: se entra tocando el nombre");
      refrescar();
    } catch (err: any) { pin.value = ""; toast(err.message, true); }
  } },
    h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "pin-c" }, "Tu PIN"), pin, ver)),
    h("p", { class: "foot" }, encender
      ? "Se cerrarán todas las sesiones abiertas, también la tuya. Cada persona vuelve a entrar con su PIN."
      : "Sin PIN, cualquiera con el enlace entra como socia y ve toda la contabilidad."),
    h("button", { class: "pill primary big", type: "submit" }, encender ? "Encender el PIN" : "Apagar el PIN"));
  close = sheet(encender ? "Pedir PIN al entrar" : "Apagar el PIN", form);
}
