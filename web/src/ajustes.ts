// Bolsillos (utilidades por socia) y Ajustes (porcentajes, saldos de arranque,
// categorías, usuarios). Solo socias.
import { h, api, pesos, tile, toast, inputPesos, leerPesos, sheet } from "./lib";
import { icon, estiloBolsillo, estiloCuenta } from "./icons";
import { state, refrescar, cargarCatalogo, Categoria } from "./state";
import { seccionWhatsApp, seccionCorreo } from "./whatsapp";

export async function vistaBolsillos(root: HTMLElement) {
  const r = await api("GET", `/api/resumen?mes=${state.cat!.hoy.slice(0, 7)}`);
  const bols: any[] = r.bolsillos ?? [];
  const socias = bols.filter((b) => b.socio_id);
  const fondos = bols.filter((b) => !b.socio_id);
  const fila = (b: any) => {
    const [ic, col] = estiloBolsillo[b.clave] ?? ["pocket", "lav"];
    return h("div", { class: "row" }, tile(ic, col), h("div", { class: "txt" }, h("div", { class: "t" }, b.nombre),
      h("div", { class: "s" }, b.saldo < 0 ? "Anticipo: se cubre con el próximo reparto" : b.clave === "por_pagar" ? "Arriendo y sueldos causados en el cierre, sin pagar todavía" : b.clave === "sobrante" ? "Solo lo ves tú" : "Disponible")), h("div", { class: "v" + (b.saldo < 0 ? " neg" : "") }, pesos(b.saldo)));
  };
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Bolsillos"), h("p", {}, "La plata asignada que sigue en las cuentas de Anaia"))),
    h("h2", { class: "sec" }, "Utilidades de las socias", h("small", {}, "Disponible")),
    h("div", { class: "group" }, socias.map(fila)),
    h("p", { class: "foot" }, "Cada cierre suma el reparto del mes. Lo que se paga con Registrar → De un bolsillo lo resta."),
    h("h2", { class: "sec" }, "Fondos"),
    h("div", { class: "group" }, fondos.map(fila)),
    h("p", { class: "foot" }, "Para pagar el diezmo, la deuda o usar la reinversión: Registrar → De un bolsillo."));
}

export async function vistaAjustes(root: HTMLElement) {
  const a = await api("GET", "/api/ajustes");
  const guardarCfg = async (body: any, msg: string) => {
    try { await api("PUT", "/api/ajustes/config", body); toast(msg); } catch (e: any) { toast(e.message, true); }
  };

  // Socias y porcentajes
  const pcts = a.socios.map((s: any) => {
    const inp = h("input", { inputmode: "decimal", "aria-label": `Porcentaje de ${s.nombre}`, placeholder: "Sin definir", value: s.pct_bp != null ? String(s.pct_bp / 100).replace(".", ",") : "" });
    return { s, inp };
  });
  const sumaTxt = h("span", { class: "num" });
  const sumar = () => {
    const t = pcts.reduce((x: number, p: any) => x + (parseFloat(p.inp.value.replace(",", ".")) || 0), 0);
    sumaTxt.textContent = `Suman ${t.toLocaleString("es-CO")} %`;
    sumaTxt.className = "num " + (Math.abs(t - 100) < 0.001 ? "pos" : "neg");
  };
  pcts.forEach((p: any) => p.inp.addEventListener("input", sumar));
  sumar();
  const guardarPcts = async () => {
    try {
      for (const p of pcts) {
        const v = parseFloat(p.inp.value.replace(",", "."));
        await api("PUT", `/api/ajustes/socios/${p.s.id}`, { pct_bp: isNaN(v) ? null : Math.round(v * 100), sueldo_mensual: p.s.sueldo_mensual });
      }
      toast("Porcentajes guardados");
    } catch (e: any) { toast(e.message, true); }
  };
  const diezmo = h("input", { inputmode: "decimal", id: "cfg-diezmo", value: String(Number(a.config.diezmo_pct_bp) / 100).replace(".", ",") });
  const corte = h("input", { type: "date", id: "cfg-corte", value: a.config.fecha_corte });

  // Saldos de arranque
  const iniC = a.cuentas.map((c: any) => ({ c, inp: inputPesos({ "aria-label": `Saldo inicial ${c.nombre}` }, c.saldo_inicial) }));
  const iniB = a.bolsillos.map((b: any) => ({ b, inp: inputPesos({ "aria-label": `Saldo inicial ${b.nombre}` }, b.saldo_inicial) }));
  const guardarIni = async () => {
    const cuentas: any = {}, bolsillos: any = {};
    iniC.forEach((x: any) => (cuentas[x.c.id] = leerPesos(x.inp.value)));
    iniB.forEach((x: any) => (bolsillos[x.b.id] = leerPesos(x.inp.value)));
    try { await api("PUT", "/api/ajustes/saldos-iniciales", { cuentas, bolsillos }); toast("Saldos de arranque guardados"); await cargarCatalogo(); }
    catch (e: any) { toast(e.message, true); }
  };

  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Ajustes"), h("p", {}, "Reglas del reparto, arranque y equipo"))),
    h("div", { class: "split two" },
      h("div", {},
        h("h2", { class: "sec", style: "margin-top:0" }, "Reparto entre socias", sumaTxt),
        h("div", { class: "group" }, pcts.map((p: any) => h("div", { class: "field" }, h("span", { class: "l" }, p.s.nombre), p.inp, "%"))),
        h("p", { class: "foot" }, "Pendiente confirmar los porcentajes exactos con el Excel actual."),
        h("button", { class: "pill sm", style: "margin:8px 4px 0", onclick: guardarPcts }, "Guardar porcentajes"),

        h("h2", { class: "sec" }, "Reglas"),
        h("div", { class: "group" },
          h("div", { class: "field" }, h("label", { for: "cfg-diezmo" }, "Diezmo"), diezmo, "%"),
          h("div", { class: "field" }, h("label", { for: "cfg-corte" }, "Fecha de corte"), corte)),
        h("button", { class: "pill sm", style: "margin:8px 4px 0", onclick: () => {
          const d = parseFloat(diezmo.value.replace(",", "."));
          if (isNaN(d) || d < 0 || d > 100) return toast("El diezmo va entre 0 y 100 %.", true);
          guardarCfg({ diezmo_pct_bp: String(Math.round(d * 100)), fecha_corte: corte.value }, "Reglas guardadas");
        } }, "Guardar reglas"),

        h("h2", { class: "sec" }, "Saldos de arranque", h("small", {}, "Al día de corte")),
        h("div", { class: "group" }, iniC.map((x: any) => { const [ic, col] = estiloCuenta[x.c.clave] ?? ["wallet", "sky"]; return h("div", { class: "row" }, tile(ic, col), h("div", { class: "txt t" }, x.c.nombre), x.inp); })),
        h("div", { class: "group", style: "margin-top:10px" }, iniB.map((x: any) => { const [ic, col] = estiloBolsillo[x.b.clave] ?? ["pocket", "lav"]; return h("div", { class: "row" }, tile(ic, col), h("div", { class: "txt t" }, x.b.nombre), x.inp); })),
        h("button", { class: "pill sm", style: "margin:8px 4px 0", onclick: guardarIni }, "Guardar saldos de arranque")),

      h("div", {},
        h("h2", { class: "sec", style: "margin-top:0" }, "Categorías de gasto", h("button", { class: "pill sm", onclick: () => editarCategoria() }, icon("plus"), "Nueva")),
        h("div", { class: "group" }, a.categorias.map((c: Categoria) => h("button", { class: "row", onclick: () => editarCategoria(c) },
          tile(c.tipo_mov === "gasto" ? "tag" : c.tipo_mov === "comision_bold" ? "card" : "bank", c.activa ? "peach" : "butter"),
          h("div", { class: "txt" }, h("div", { class: "t" }, c.nombre),
            h("div", { class: "s" }, [c.activa ? "" : "Inactiva", c.es_fijo_mensual ? "Fijo mensual" : "", c.regla_mes === "anterior" ? "Va al mes anterior" : "", c.regla_mes === "cupo" ? "Vale de sueldo" : "", c.tope_mensual ? `Sueldo ${pesos(c.tope_mensual)}` : "", c.monto_fijo ? `Fijo ${pesos(c.monto_fijo)} al mes` : ""].filter(Boolean).join(", ") || "Variable")),
          icon("right")))),
        h("h2", { class: "sec" }, "Grupo de WhatsApp"),
        seccionWhatsApp(),
        h("h2", { class: "sec" }, "Correo de avisos"),
        seccionCorreo(),
        h("h2", { class: "sec" }, "Entrada con PIN"),
        seccionPIN(a),
        h("h2", { class: "sec" }, "Equipo", h("button", { class: "pill sm", onclick: () => editarUsuario() }, icon("plus"), "Persona")),
        h("div", { class: "group" }, a.usuarios.map((u: any) => h("button", { class: "row", onclick: () => editarUsuario(u) },
          h("span", { class: `avatar sm ${u.rol === "socia" ? "rose" : u.rol === "staff" ? "sky" : "mint"}` }, u.nombre[0]),
          h("div", { class: "txt" }, h("div", { class: "t" }, u.nombre), h("div", { class: "s" }, ({ socia: "Socia", staff: "Planta", turno: "Turno" } as any)[u.rol] + (u.activo ? "" : " · Inactiva") + (u.pin_definido ? "" : " · Sin PIN propio"))),
          icon("right")))))));
  root.querySelectorAll(".row > svg:last-child").forEach((s) => s.classList.add("chev"));
}

function editarCategoria(c?: Categoria) {
  const nombre = h("input", { id: "cat-n", value: c?.nombre ?? "", placeholder: "Ej. Aseo" });
  const fijo = h("input", { type: "checkbox", class: "toggle", id: "cat-f", role: "switch", checked: !!c?.es_fijo_mensual });
  const anterior = h("input", { type: "checkbox", class: "toggle", id: "cat-a", role: "switch", checked: c?.regla_mes === "anterior" });
  const activa = h("input", { type: "checkbox", class: "toggle", id: "cat-on", role: "switch", checked: c ? c.activa : true });
  const tope = inputPesos({ id: "cat-t", placeholder: "Sin tope" }, c?.tope_mensual ?? undefined);
  const montoFijo = inputPesos({ id: "cat-mf", placeholder: "No es fijo" }, c?.monto_fijo ?? undefined);
  const tipo = h("select", { id: "cat-tipo" }, [["gasto", "Gasto"], ["comision_bold", "Comisión Bold"], ["cargo_bancario", "Cargo bancario"]].map(([v, t]) => h("option", { value: v, selected: c?.tipo_mov === v }, t)));
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      await api("POST", "/api/ajustes/categorias", { id: c?.id ?? 0, nombre: nombre.value.trim(), es_fijo_mensual: fijo.checked,
        regla_mes: c?.regla_mes === "cupo" ? "cupo" : anterior.checked ? "anterior" : "mismo", tope_mensual: leerPesos(tope.value) || null, tipo_mov: tipo.value, activa: activa.checked });
      if (c && c.regla_mes !== "cupo" && leerPesos(montoFijo.value) !== (c.monto_fijo ?? 0))
        await api("PUT", `/api/ajustes/fijos/${c.id}`, { monto: leerPesos(montoFijo.value) });
      toast("Categoría guardada"); close(); await cargarCatalogo(); refrescar();
    } catch (err: any) { toast(err.message, true); }
  } },
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "cat-n" }, "Nombre"), nombre),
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
  const pin = h("input", { id: "u-p", inputmode: "numeric", type: "password", autocomplete: "new-password", maxlength: 8, placeholder: u ? "Sin cambio" : "6 a 8 números" });
  const activo = h("input", { type: "checkbox", class: "toggle", id: "u-a", role: "switch", checked: u ? u.activo : true });
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      if (u) await api("PUT", `/api/ajustes/usuarios/${u.id}`, { pin: pin.value, activo: activo.checked });
      else await api("POST", "/api/ajustes/usuarios", { nombre: nombre.value.trim(), rol: rol.value, pin: pin.value });
      toast(u ? "Cambios guardados" : "Persona agregada"); close(); refrescar();
    } catch (err: any) { toast(err.message, true); }
  } },
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "u-n" }, "Nombre"), nombre),
      h("div", { class: "field" }, h("label", { for: "u-r" }, "Rol"), rol),
      h("div", { class: "field" }, h("label", { for: "u-p" }, u ? "Nuevo PIN" : "PIN"), pin),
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
        ? `Sin PIN, cualquiera con el enlace entra como socia. Primero ponle un PIN de 6 a 8 números a: ${sinPin.join(", ")} (toca cada nombre en Equipo).`
        : "Sin PIN, cualquiera con el enlace entra como socia. Enciéndelo antes de cargar datos reales."));
}

// Encender o apagar el PIN se confirma con el PIN propio.
function confirmarPIN(encender: boolean) {
  const pin = h("input", { id: "pin-c", inputmode: "numeric", type: "password", autocomplete: "off", maxlength: 8, placeholder: "6 a 8 números" });
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      await api("PUT", "/api/ajustes/pin", { activo: encender, pin: pin.value });
      close();
      if (encender) return location.reload(); // todas las sesiones quedaron cerradas
      toast("PIN apagado: se entra tocando el nombre");
      refrescar();
    } catch (err: any) { pin.value = ""; toast(err.message, true); }
  } },
    h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "pin-c" }, "Tu PIN"), pin)),
    h("p", { class: "foot" }, encender
      ? "Se cerrarán todas las sesiones abiertas, también la tuya. Cada persona vuelve a entrar con su PIN."
      : "Sin PIN, cualquiera con el enlace entra como socia y ve toda la contabilidad."),
    h("button", { class: "pill primary big", type: "submit" }, encender ? "Encender el PIN" : "Apagar el PIN"));
  close = sheet(encender ? "Pedir PIN al entrar" : "Apagar el PIN", form);
}
