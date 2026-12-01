// Plata: dónde está la plata y de quién es. Las dos preguntas que Jessica se
// hace cuando cuadra. Solo lee el resumen; no cambia ningún cálculo.
import { h, api, pesos, fechaLarga } from "./lib";
import { icon, marca, tonoBolsillo } from "./icons";
import { state } from "./state";
import { anotarSaldo } from "./inicio";
import type { Cuenta } from "./state";

const NOTA: Record<string, string> = {
  por_pagar: "Arriendo y sueldos causados en el cierre, sin pagar todavía",
  sobrante: "Solo lo ves tú",
  diezmo: "Listo para enviar",
  reinversion: "Para volver a invertir en el spa",
  ahorro_empleada: "Seguridad social y liquidación",
  deuda: "Lo que se debe",
};

function filaCuenta(c: Cuenta) {
  const dif = c.saldo_real !== null ? c.saldo_real - c.saldo : 0;
  const sub = c.congelada ? "Congelada: no se mueve"
    : c.tipo === "datafono" ? "Por liquidar a Bold"
    : c.saldo_real === null ? "Sin saldo real anotado"
    : dif === 0 ? `Cuadra con el real (${c.fecha_real?.slice(5).replace("-", "/")})`
    : `${dif > 0 ? "Sobran" : "Faltan"} ${pesos(Math.abs(dif))} frente al real`;
  return h("button", { class: "r-cuenta", onclick: () => anotarSaldo(c) },
    marca(c.clave, 44),
    h("div", { class: "txt" }, h("div", { class: "t" }, c.nombre), h("div", { class: "s" + (dif ? " neg" : c.saldo_real !== null && !c.congelada ? " ok" : "") }, sub)),
    h("div", { class: "v" }, pesos(c.saldo)));
}

export async function vistaPlata(root: HTMLElement) {
  const r = await api("GET", `/api/resumen?mes=${state.cat!.hoy.slice(0, 7)}`);
  const inv = r.invariante;
  const cuentas: Cuenta[] = r.cuentas ?? [];
  const bolsillos: any[] = r.bolsillos ?? [];
  const partes: [string, string, number, string][] = [["operacion", "Para operar el spa", Math.max(0, inv.operacion), "Lo que queda para pagar el mes"]];
  for (const b of bolsillos) partes.push([b.clave, b.nombre, b.saldo, NOTA[b.clave] ?? "Disponible"]);
  const barra = partes.filter((p) => p[2] > 0);
  const total = barra.reduce((s, p) => s + p[2], 0) || 1;

  const dark = h("section", { class: "oscura plata-total", "aria-label": "Total en cuentas" },
    h("div", { class: "et" }, "Hay en total"),
    h("div", { class: "grande" }, pesos(inv.total_cuentas)),
    h("div", { class: "barra-total", role: "img", "aria-label": barra.map((p) => `${p[1]} ${pesos(p[2])}`).join(", ") },
      barra.map((p) => h("i", { style: `flex:${p[2] / total};background:${tonoBolsillo[p[0]] ?? "#A8A29E"}` }))),
    h("span", { class: "estado" + (inv.cuadra ? "" : " mal") }, h("i"), inv.cuadra ? "Las cuentas respaldan los bolsillos" : `Faltan ${pesos(-inv.operacion)} para respaldar los bolsillos`));

  const quien = (clave: string, nombre: string, valor: number, nota: string) => {
    return h("div", { class: "r-quien" },
      h("span", { class: "punto", style: `background:${tonoBolsillo[clave] ?? "#A8A29E"}` }),
      h("div", { class: "txt" }, h("div", { class: "t" }, nombre), h("div", { class: "s" + (valor < 0 ? " neg" : "") }, valor < 0 ? "Anticipo: se cubre con el próximo reparto" : nota)),
      h("div", { class: "v" + (valor < 0 ? " neg" : "") }, pesos(valor)));
  };

  // Una sola pregunta a la vez: dónde está, o de quién es.
  let vista: "donde" | "quien" = "donde";
  const lista = h("div", { class: "group" });
  const pintar = () => {
    lista.className = "group" + (vista === "donde" ? " lista-cuentas" : "");
    lista.replaceChildren(...(vista === "donde" ? cuentas.map(filaCuenta) : partes.map((p) => quien(p[0], p[1], p[2], p[3]))));
    tabs.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", String((b as HTMLElement).dataset.v === vista)));
    nota.textContent = vista === "donde" ? "Toca una cuenta para anotar el saldo que muestra el banco." : "Para pagar el diezmo, la deuda o usar la reinversión: Registrar → De un bolsillo.";
  };
  const tabs = h("div", { class: "seg2", role: "group", "aria-label": "Qué quieres ver" },
    h("button", { "data-v": "donde", onclick: () => { vista = "donde"; pintar(); } }, "¿Dónde está?"),
    h("button", { "data-v": "quien", onclick: () => { vista = "quien"; pintar(); } }, "¿De quién es?"));
  const nota = h("p", { class: "foot" });
  pintar();

  root.replaceChildren(
    h("header", { class: "head" },
      h("div", {}, h("p", { class: "sub" }, fechaLarga(state.cat!.hoy)), h("h1", {}, "Plata")),
      h("a", { class: "pildora", href: "#/revisar" }, icon("bank"), "Revisar banco")),
    h("div", { class: "stack-gap" }, dark, tabs, lista, nota));
}
