// Cierre mensual en cuatro pasos: ventas → gastos → reparto → cerrar.
import { h, api, pesos, tile, selectorMes, nombreMes, inputPesos, leerPesos, toast, moverMes } from "./lib";
import { icon } from "./icons";
import { state } from "./state";

let mesCierre = "";
let paso = 0;
let foco = ""; // input que se estaba editando, para devolverle el foco al recalcular
const manuales = { reinversion: 0, ahorro_empleada: 0, abono_deuda: 0, nota: "" };

export async function vistaCierre(root: HTMLElement) {
  const actual = state.cat!.hoy.slice(0, 7);
  if (!mesCierre) mesCierre = moverMes(actual, -1);
  const q = `reinversion=${manuales.reinversion}&ahorro_empleada=${manuales.ahorro_empleada}&abono_deuda=${manuales.abono_deuda}`;
  const v = await api("GET", `/api/cierres/${mesCierre}?${q}`);
  const pasos = ["Ventas", "Gastos", "Reparto", "Cerrar"];
  const ir = (n: number) => { paso = n; vistaCierre(root); };

  const head = h("header", { class: "head" },
    h("div", {}, h("h1", {}, "Cierre del mes"), h("p", {}, "Utilidad y reparto en bolsillos")),
    selectorMes(mesCierre, (m) => { mesCierre = m; paso = 0; vistaCierre(root); }, moverMes(actual, -1)));

  if (v.cerrado) {
    root.replaceChildren(head,
      h("div", { class: "lock" }, icon("lock"), `${nombreMes(mesCierre)} está cerrado desde el ${new Date(v.cerrado_en).toLocaleDateString("es-CO")}. Las correcciones van como ajuste en un mes abierto.`),
      h("h2", { class: "sec" }, "Distribución"), cascada(v, false));
    return;
  }

  const nav = h("nav", { class: "steps", "aria-label": "Pasos del cierre" }, pasos.map((p, i) =>
    h("button", { class: i < paso ? "done" : "", "aria-current": i === paso ? "step" : null, onclick: () => ir(i) },
      h("b", {}, i < paso ? icon("check") : String(i + 1)), p)));

  const res = v.resultado;
  let cuerpo: Node;
  if (paso === 0) {
    const porCuenta = Object.entries(res.ventas_por_cuenta ?? {}) as [string, number][];
    const nombre = (id: string) => state.cat!.cuentas.find((c) => String(c.id) === id)?.nombre ?? "Sin cuenta";
    cuerpo = h("div", {},
      h("div", { class: "group" },
        porCuenta.length ? porCuenta.map(([id, n]) => h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, nombre(id))), h("div", { class: "v" }, pesos(n))))
          : h("div", { class: "row plain" }, h("div", { class: "txt s" }, "No hay ventas registradas en este mes.")),
        h("div", { class: "result" }, "Ventas del mes", h("span", { class: "n num" }, pesos(res.ventas)))),
      h("p", { class: "foot" }, "Compara estos totales con el resumen financiero de Fresha. Si falta algo, regístralo antes de seguir."));
  } else if (paso === 1) {
    cuerpo = h("div", {},
      h("div", { class: "group" },
        v.gastos.length ? v.gastos.map((g: any) => h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, g.categoria), h("div", { class: "s" }, `${g.veces} ${g.veces === 1 ? "registro" : "registros"}`)), h("div", { class: "v" }, pesos(g.total))))
          : h("div", { class: "row plain" }, h("div", { class: "txt s" }, "No hay gastos registrados en este mes.")),
        h("div", { class: "result" }, "Gastos del mes", h("span", { class: "n num" }, pesos(res.gastos)))),
      res.otros_ingresos ? h("div", { class: "group", style: "margin-top:14px" }, h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, "Otros ingresos"), h("div", { class: "s" }, "Pasados desde un bolsillo, por ejemplo un sobrante de arqueo")), h("div", { class: "v pos" }, "+" + pesos(res.otros_ingresos)))) : "",
      h("div", { class: "group", style: "margin-top:14px" }, h("div", { class: "result" }, "Utilidad", h("span", { class: "n num " + (res.utilidad < 0 ? "neg" : "pos") }, pesos(res.utilidad)))));
  } else if (paso === 2) {
    cuerpo = h("div", {}, cascada(v, true, () => vistaCierre(root)),
      v.error ? h("p", { class: "foot neg", role: "alert" }, v.error === "los porcentajes de las socias deben sumar 100 %" ? "Falta configurar el porcentaje de cada socia en Ajustes (deben sumar 100 %)." : v.error) : "",
      h("p", { class: "foot" }, `Diezmo automático del ${(v.diezmo_pct_bp / 100).toLocaleString("es-CO")} %. Reinversión, ahorro de la empleada y deuda se escriben a mano.`));
  } else {
    const nota = h("textarea", { id: "c-nota", maxlength: 500, placeholder: "Opcional" });
    nota.value = manuales.nota;
    nota.addEventListener("input", () => (manuales.nota = nota.value));
    const btn = h("button", { class: "pill dark big", disabled: !!v.error, onclick: async () => {
      if (!confirm(`¿Cerrar ${nombreMes(mesCierre)}? Después no se podrán registrar más movimientos en ese mes.`)) return;
      btn.disabled = true;
      try {
        await api("POST", `/api/cierres/${mesCierre}`, manuales);
        toast(`${nombreMes(mesCierre)} cerrado y repartido en los bolsillos`);
        paso = 0;
        vistaCierre(root);
      } catch (err: any) { toast(err.message, true); btn.disabled = false; }
    } }, icon("lock"), `Cerrar ${nombreMes(mesCierre).toLowerCase()}`);
    cuerpo = h("div", { class: "stack-gap" },
      h("div", { class: "lock" }, icon("info"), "Al cerrar, cada valor del reparto se asigna a su bolsillo y el mes queda bloqueado."),
      cascada(v, false),
      h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "c-nota" }, "Nota del cierre"), nota)),
      btn);
  }

  const footer = h("div", { style: "display:flex;justify-content:space-between;gap:10px;margin-top:18px" },
    paso > 0 ? h("button", { class: "pill", onclick: () => ir(paso - 1) }, icon("left"), "Atrás") : h("span"),
    paso < 3 ? h("button", { class: "pill primary", onclick: () => ir(paso + 1) }, "Siguiente", icon("right")) : "");
  root.replaceChildren(head, nav, cuerpo, footer);
  if (foco) {
    const el = root.querySelector<HTMLInputElement>(`input[aria-label="${foco}"]`);
    foco = "";
    if (el) { el.focus(); el.setSelectionRange(el.value.length, el.value.length); }
  }
}

function cascada(v: any, editable: boolean, onChange?: () => void) {
  const c = v.cascada ?? { repartos: [] };
  let t: number | undefined;
  const editar = (k: "reinversion" | "ahorro_empleada" | "abono_deuda", label: string, ico: string, col: string, hint: string) => {
    const inp = inputPesos({ "aria-label": label }, manuales[k] || undefined);
    inp.addEventListener("input", () => {
      manuales[k] = leerPesos(inp.value);
      clearTimeout(t);
      t = window.setTimeout(() => { foco = label; onChange?.(); }, 600);
    });
    return h("div", { class: "row" }, tile(ico, col), h("div", { class: "txt" }, h("div", { class: "t" }, label), h("div", { class: "s" }, hint)), inp);
  };
  const fija = (label: string, n: number, ico: string, col: string, sub = "") =>
    h("div", { class: "row" }, tile(ico, col), h("div", { class: "txt" }, h("div", { class: "t" }, label), sub ? h("div", { class: "s" }, sub) : ""), h("div", { class: "v" }, pesos(n)));
  return h("div", { class: "group cascade" },
    fija("Utilidad del mes", c.utilidad ?? v.resultado.utilidad, "scale", "butter"),
    fija("Diezmo", c.diezmo, "leaf", "mint", "Automático"),
    editable ? editar("reinversion", "Reinversión", "arrowUp", "sky", "Manual") : fija("Reinversión", c.reinversion, "arrowUp", "sky"),
    editable ? editar("ahorro_empleada", "Ahorro empleada", "user", "butter", "Seguridad social y liquidación") : fija("Ahorro empleada", c.ahorro_empleada, "user", "butter"),
    editable ? editar("abono_deuda", "Abono a deuda", "receipt", "peach", "Manual") : fija("Abono a deuda", c.abono_deuda, "receipt", "peach"),
    fija("Saldo a repartir", c.saldo_a_repartir, "pocket", "lav"),
    (c.repartos ?? []).map((r: any) => fija(`Utilidades ${r.socia.nombre}`, r.monto, "heart", "rose", r.socia.pct_bp ? `${(r.socia.pct_bp / 100).toLocaleString("es-CO")} %` : "Porcentaje sin configurar")));
}
