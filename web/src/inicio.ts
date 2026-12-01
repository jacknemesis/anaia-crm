// Inicio: saldo vivo de las tres cuentas, cuadre con los bolsillos, el mes y las alertas.
import { h, api, pesos, tile, selectorMes, nombreMes, sheet, inputPesos, leerPesos, toast, fechaLarga, pestanasMes, fechaCorta } from "./lib";
import { icon, marca, iconoCategoria } from "./icons";
import { state, esSocia, refrescar, Cuenta } from "./state";

export async function vistaInicio(root: HTMLElement) {
  const r = await api("GET", `/api/resumen?mes=${state.mes}`);
  const u = state.user!;
  const hoy = state.cat!.hoy;
  const nom = nombreMes(state.mes).split(" ")[0];
  root.replaceChildren(
    h("header", { class: "head" },
      h("div", {}, h("p", { class: "sub" }, u.rol === "turno" ? `Hola, ${u.nombre}` : fechaLarga(hoy)), h("h1", {}, u.rol === "turno" ? "Caja" : nom)),
      u.rol === "socia" ? h("div", { class: "head-der" }, selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, hoy.slice(0, 7))) : ""),
    u.rol === "socia" ? pestanasMes("resumen") : "",
    u.rol === "turno" ? vistaTurno(r) : frag(r, esSocia()),
  );
}

function vistaTurno(r: any) {
  const caja = r.cuentas?.[0];
  return h("div", {},
    h("div", { class: "group" }, caja ? filaCuenta(caja, false) : ""),
    h("p", { class: "foot" }, "Registra los gastos de caja con el botón + y haz el arqueo al cerrar el turno."));
}

// Las seis categorías de Jessica. Todo lo demás se acomoda en una de ellas.
const SEIS = ["Nómina", "Administrativo", "Servicios", "Publicitario", "Arriendo", "Insumos"];
const A_SEIS: Record<string, string> = {
  "Nómina": "Nómina", "Turnos": "Nómina", "Vales Jessica": "Nómina", "Vales Julieth": "Nómina", "Seguridad social": "Nómina",
  "Publicidad Meta": "Publicitario", "Publicidad TikTok": "Publicitario", "Honorarios community": "Publicitario",
  "Luz": "Servicios", "TV e internet": "Servicios", "Servicios": "Servicios",
  "Arriendo": "Arriendo", "Insumos y productos": "Insumos",
};
const seisGrupos = (gastos: { categoria: string; total: number }[]) => {
  const t: Record<string, number> = Object.fromEntries(SEIS.map((c) => [c, 0]));
  for (const g of gastos) if (g.categoria !== "Redondeos") t[A_SEIS[g.categoria] ?? "Administrativo"] += g.total;
  return t;
};

function dato(k: string, n: number) {
  return h("div", {}, h("span", {}, k), h("b", {}, pesos(n)));
}

/** Lo primero que se ve: la utilidad del mes, cuánto entró y salió, y lo que hay en cuentas. */
function tarjetaMes(r: any) {
  const res = r.resultado;
  const entro = res.ventas + (res.otros_ingresos ?? 0);
  const mes = nombreMes(r.mes).split(" ")[0].toLowerCase();
  const tot = entro + res.gastos || 1;
  return h("section", { class: "oscura", "aria-label": `Resumen de ${mes}` },
    h("div", { class: "et" }, r.cerrado ? `Utilidad de ${mes}, cerrado` : `Utilidad de ${mes}, hasta hoy`),
    h("div", { class: "grande" + (res.utilidad < 0 ? " neg" : "") }, pesos(res.utilidad)),
    h("div", { class: "flujo", role: "img", "aria-label": `Entró ${pesos(entro)}, salió ${pesos(res.gastos)}` },
      h("i", { class: "entra", style: `flex:${entro / tot}` }), h("i", { class: "sale", style: `flex:${res.gastos / tot}` })),
    h("div", { class: "tres" }, dato("Entró", entro), dato("Salió", res.gastos), dato("En cuentas", r.invariante?.total_cuentas ?? 0)));
}

function frag(r: any, socia: boolean) {
  const out = h("div", { class: "stack-gap" });
  out.append(tarjetaMes(r));

  // Avisos: una sola línea; se abren si hay algo que mirar.
  const al: any[] = socia ? r.alertas ?? [] : [];
  if (al.length) {
    out.append(h("button", { class: "aviso-banda", onclick: () => sheet("Necesita tu ojo", h("div", { class: "group lista-ojo" },
      al.map((a: any) => h("div", { class: "alert" }, tile(a.nivel === "problema" ? "alert" : "info", a.nivel === "problema" ? "rose" : "butter"), h("div", { class: "t" }, a.mensaje))))) },
      tile("alert", "butter"), h("span", { class: "txt" }, al[0].mensaje), al.length > 1 ? h("b", {}, `+${al.length - 1}`) : ""));
  }

  const gastos = r.gastos ?? [];
  const tot = seisGrupos(gastos);
  const suma = Object.values(tot).reduce((a, b) => a + b, 0);
  const mayor = Math.max(...Object.values(tot), 1);
  out.append(h("h2", { class: "sec" }, "En qué se fue", h("small", {}, suma ? pesos(suma) : "")));
  out.append(h("div", { class: "group seis" }, SEIS.map((c) => {
    const v = tot[c];
    const pct = suma ? Math.round((v / suma) * 100) : 0;
    return h("div", { class: "cat-fila" + (v ? "" : " vacia") },
      h("span", { class: "ico noche", "aria-hidden": "true" }, icon(iconoCategoria[c])),
      h("div", { class: "txt" }, h("div", { class: "t" }, c, v ? h("small", {}, `${pct} %`) : ""), h("span", { class: "barra" }, h("i", { style: `width:${(v / mayor) * 100}%` }))),
      h("div", { class: "v num" }, v ? pesos(v) : "Sin gastos"));
  })));
  // Redondeos: lo que se pagó de más al redondear sueldos, diezmo u otros pagos. Va aparte.
  const redondeo = gastos.filter((g: any) => g.categoria === "Redondeos").reduce((a: number, g: any) => a + g.total, 0);
  if (redondeo) out.append(h("p", { class: "foot" }, `Redondeos del mes: ${pesos(redondeo)}. Es lo que se pagó de más al redondear pagos; se descuenta de la utilidad.`));
  return out;
}

function filaCuenta(c: Cuenta, editable: boolean) {
  const dif = c.saldo_real !== null ? c.saldo_real - c.saldo : 0;
  const sub = c.congelada ? "Congelada: no se mueve" : c.tipo === "datafono" ? "Ventas por liquidar a la cuenta Bold" : c.saldo_real === null ? "Sin saldo real anotado" : dif === 0 ? `Cuadra con el saldo real del ${fechaCorta(c.fecha_real)}` : `${dif > 0 ? "Sobran" : "Faltan"} ${pesos(Math.abs(dif))} frente al real`;
  const kids = [marca(c.clave, 44), h("div", { class: "txt" }, h("div", { class: "t" }, c.nombre), h("div", { class: "s" + (dif ? " neg" : "") }, sub)),
    h("div", { class: "v" }, pesos(c.saldo)), editable ? chev() : ""];
  if (!editable) return h("div", { class: "row" }, kids);
  return h("button", { class: "row", onclick: () => anotarSaldo(c) }, kids);
}

export function anotarSaldo(c: Cuenta) {
  const monto = inputPesos({ "aria-label": "Saldo real", id: "saldo-real" }, c.saldo_real ?? undefined);
  const fecha = h("input", { type: "date", value: state.cat!.hoy, max: state.cat!.hoy, id: "f-sr" });
  let close = () => {};
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try {
      await api("POST", "/api/saldos-reales", { cuenta_id: c.id, monto: leerPesos(monto.value), fecha: fecha.value });
      toast("Saldo anotado");
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); }
  } },
    h("p", { class: "foot" }, `Escribe el saldo que muestra ${c.nombre} hoy. El sistema lo compara con lo registrado (${pesos(c.saldo)}) y te dice si falta o sobra.`),
    h("div", { class: "group amount" }, monto, h("div", { class: "lbl" }, "Saldo real")),
    h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "f-sr" }, "Fecha"), fecha)),
    h("button", { class: "pill primary big", type: "submit" }, "Guardar saldo"));
  close = sheet(`Saldo real de ${c.nombre}`, form);
}
