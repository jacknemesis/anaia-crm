// Inicio: saldo vivo de las tres cuentas, cuadre con los bolsillos, el mes y las alertas.
import { h, api, pesos, tile, selectorMes, nombreMes, sheet, inputPesos, leerPesos, toast, empty, fechaLarga } from "./lib";
import { icon, estiloCuenta, estiloBolsillo } from "./icons";
import { state, esSocia, refrescar, Cuenta, Bolsillo } from "./state";

const colorVar: Record<string, string> = { mint: "#B9D6C3", sky: "#BCD0E6", lav: "#CBC0E6", butter: "#E9D49C", peach: "#EEC3AF", rose: "#E9BCC9" };

export async function vistaInicio(root: HTMLElement) {
  const r = await api("GET", `/api/resumen?mes=${state.mes}`);
  const u = state.user!;
  const hoy = state.cat!.hoy;
  root.replaceChildren(
    h("header", { class: "head" },
      h("div", {}, h("h1", {}, `Hola, ${u.nombre}`), h("p", {}, fechaLarga(hoy))),
      selectorMes(state.mes, (m) => { state.mes = m; refrescar(); }, hoy.slice(0, 7))),
    u.rol === "turno" ? vistaTurno(r) : frag(r, esSocia()),
  );
}

function vistaTurno(r: any) {
  const caja = r.cuentas?.[0];
  return h("div", {},
    h("div", { class: "group" }, caja ? filaCuenta(caja, false) : ""),
    h("p", { class: "foot" }, "Registra los gastos de caja con el botón + y haz el arqueo al cerrar el turno."));
}

function frag(r: any, socia: boolean) {
  const cuentas: Cuenta[] = r.cuentas ?? [];
  const bolsillos: Bolsillo[] = r.bolsillos ?? [];
  const res = r.resultado;
  const out = h("div", {});

  if (socia && r.invariante) out.append(tarjetaCuadre(r.invariante, bolsillos));

  out.append(h("h2", { class: "sec" }, "Cuentas", h("small", {}, socia ? "Toca una para anotar el saldo del banco" : "")),
    h("div", { class: "group" }, cuentas.map((c) => filaCuenta(c, socia))));

  out.append(h("h2", { class: "sec" }, nombreMes(r.mes), h("small", {}, r.cerrado ? "Cerrado" : "En curso")),
    h("div", { class: "trio" },
      metrica("Ventas", res.ventas),
      metrica("Gastos", res.gastos),
      metrica("Utilidad", res.utilidad, res.utilidad < 0 ? "neg" : "")));

  if (socia && r.alertas) {
    out.append(h("h2", { class: "sec" }, "Para revisar", h("small", {}, r.alertas.length ? `${r.alertas.length}` : "")));
    out.append(r.alertas.length
      ? h("div", { class: "group" }, r.alertas.map((a: any) => h("div", { class: "alert" }, tile(a.nivel === "problema" ? "alert" : "info", a.nivel === "problema" ? "rose" : "butter"), h("div", { class: "t" }, a.mensaje))))
      : h("div", { class: "group" }, h("div", { class: "alert" }, tile("check", "mint"), h("div", { class: "t" }, "Todo en orden este mes."))));
  }

  const gastos = r.gastos ?? [];
  out.append(h("h2", { class: "sec" }, "Gastos por categoría"));
  if (!gastos.length) out.append(h("div", { class: "group" }, empty("receipt", "peach", "Sin gastos en este mes", "Cuando registres uno aparece aquí.")));
  else {
    const max = Math.max(...gastos.map((g: any) => g.total));
    out.append(h("div", { class: "group" }, gastos.map((g: any) =>
      h("div", { class: "row plain" }, h("div", { class: "txt" },
        h("div", { class: "t" }, g.categoria),
        h("div", { class: "hbar" }, h("i", { style: `width:${Math.max(2, (g.total / max) * 100)}%` }))),
        h("div", { class: "v" }, pesos(g.total), h("small", {}, g.veces === 1 ? "1 registro" : `${g.veces} registros`))))));
  }
  return out;
}

function chev() {
  const s = icon("right");
  s.classList.add("chev");
  return s;
}

function metrica(k: string, n: number, cls = "") {
  return h("div", { class: "metric" }, h("div", { class: "k" }, k), h("div", { class: "n " + cls }, pesos(n)));
}

/** La pieza central: lo que hay en las cuentas, partido en operación y bolsillos. */
function tarjetaCuadre(inv: any, bolsillos: Bolsillo[]) {
  const partes: [string, number, string][] = [["Operación", Math.max(0, inv.operacion), "#D9C9A8"]];
  for (const b of bolsillos) partes.push([b.nombre, Math.max(0, b.saldo), colorVar[(estiloBolsillo[b.clave] ?? ["", "lav"])[1]]]);
  const total = partes.reduce((s, p) => s + p[1], 0) || 1;
  return h("section", { class: "cuadre", "aria-label": "Cuadre de cuentas y bolsillos" },
    h("div", { class: "top" },
      tile(inv.cuadra ? "check" : "alert", inv.cuadra ? "mint" : "rose"),
      h("div", { class: "estado" }, inv.cuadra ? "Las cuentas respaldan los bolsillos" : `Faltan ${pesos(-inv.operacion)} para respaldar los bolsillos`)),
    h("div", { class: "total" }, pesos(inv.total_cuentas)),
    h("div", { class: "lbl" }, "Total en Bancolombia, Bold y caja según lo registrado"),
    h("div", { class: "bar", role: "img", "aria-label": partes.map((p) => `${p[0]} ${pesos(p[1])}`).join(", ") },
      partes.filter((p) => p[1] > 0).map((p) => h("i", { style: `flex:${p[1] / total};background:${p[2]}` }))),
    h("div", { class: "legend" }, partes.map((p) => h("span", {}, h("b", { style: `background:${p[2]}` }), `${p[0]} `, h("strong", { class: "num" }, pesos(p[1]))))),
  );
}

function filaCuenta(c: Cuenta, editable: boolean) {
  const [ic, col] = estiloCuenta[c.clave] ?? ["wallet", "sky"];
  const dif = c.saldo_real !== null ? c.saldo_real - c.saldo : 0;
  const sub = c.congelada ? "Congelada: no se mueve" : c.tipo === "datafono" ? "Ventas por liquidar a la cuenta Bold" : c.saldo_real === null ? "Sin saldo real anotado" : dif === 0 ? `Cuadra con el saldo real del ${c.fecha_real}` : `${dif > 0 ? "Sobran" : "Faltan"} ${pesos(Math.abs(dif))} frente al real`;
  const kids = [tile(ic, col), h("div", { class: "txt" }, h("div", { class: "t" }, c.nombre), h("div", { class: "s" + (dif ? " neg" : "") }, sub)),
    h("div", { class: "v" }, pesos(c.saldo)), editable ? chev() : ""];
  if (!editable) return h("div", { class: "row" }, kids);
  return h("button", { class: "row", onclick: () => anotarSaldo(c) }, kids);
}

function anotarSaldo(c: Cuenta) {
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
