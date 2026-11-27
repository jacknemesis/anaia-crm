// Cierre del día del turno. Reemplaza el mensaje diario al grupo
// Administrativo: ventas por método (como las da Fresha), canjes de tarjeta
// regalo aparte (no es plata que entra) y conteo de la caja.
import { h, api, pesos, tile, inputPesos, leerPesos, toast, fechaLarga, empty } from "./lib";
import { abrirRegistro } from "./registrar";
import { refrescar } from "./state";

export async function vistaDia(root: HTMLElement) {
  const r = await api("GET", "/api/dia");
  const d = r.dia;
  const head = h("header", { class: "head" }, h("div", {}, h("h1", {}, "Cierre del día"), h("p", {}, fechaLarga(d.fecha))));

  const historial = h("div", {}, h("h2", { class: "sec" }, "Últimos cierres"),
    r.ultimos.length ? h("div", { class: "group" }, r.ultimos.map((c: any) => h("div", { class: "row" },
      tile(c.diferencia === 0 ? "check" : "alert", c.diferencia === 0 ? "mint" : "rose"),
      h("div", { class: "txt" }, h("div", { class: "t" }, fechaLarga(c.fecha)),
        h("div", { class: "s" }, c.nota || `Cerró ${c.usuario} · ${c.citas} citas`)),
      h("div", { class: "v" }, pesos(c.ventas_efectivo + c.ventas_bancolombia + c.ventas_datafono),
        h("small", {}, c.diferencia === 0 ? "caja cuadra" : `caja ${pesos(c.diferencia)}`)))))
      : h("div", { class: "group" }, empty("cash", "mint", "Todavía no hay cierres", "El primero aparece aquí cuando el turno cierre el día.")));

  if (d.cerrado) {
    const c = d.cerrado;
    root.replaceChildren(head,
      h("div", { class: "lock" }, tile("check", "mint"), `El día ya se cerró (${c.usuario}). Si algo quedó mal, avísale a una socia para registrar un ajuste.`),
      resumen(c.ventas_efectivo, c.ventas_bancolombia, c.ventas_datafono, c.canjes_regalo),
      historial);
    return;
  }

  const ef = inputPesos({ id: "d-ef" });
  const bc = inputPesos({ id: "d-bc" });
  const bd = inputPesos({ id: "d-bd" });
  const cj = inputPesos({ id: "d-cj" });
  const citas = h("input", { id: "d-ci", inputmode: "numeric", placeholder: "0", maxlength: 3 });
  const contado = inputPesos({ id: "d-co", placeholder: "Cuenta los billetes" });
  const nota = h("textarea", { id: "d-no", maxlength: 300, placeholder: "Si la caja no cuadra, cuenta qué pasó" });
  const total = h("span", { class: "n num" });
  const esperado = h("span", { class: "n num" });
  const dif = h("span", { class: "n num" });
  const difLbl = h("span", {});
  const calc = () => {
    total.textContent = pesos(leerPesos(ef.value) + leerPesos(bc.value) + leerPesos(bd.value));
    const e = d.saldo_inicial + leerPesos(ef.value) + d.entradas - d.total_salidas;
    esperado.textContent = pesos(e);
    if (!contado.value) { dif.textContent = "—"; dif.className = "n num"; difLbl.textContent = "Diferencia"; return; }
    const x = leerPesos(contado.value) - e;
    dif.textContent = x === 0 ? "Cuadra" : pesos(Math.abs(x));
    dif.className = "n num " + (x === 0 ? "pos" : "neg");
    difLbl.textContent = x === 0 ? "Diferencia" : x > 0 ? "Sobra" : "Falta";
  };
  [ef, bc, bd, contado].forEach((i) => i.addEventListener("input", calc));
  calc();

  const enviar = h("button", { class: "pill primary big", type: "submit" }, "Enviar cierre");
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!contado.value) return toast("Cuenta el efectivo y escribe cuánto quedó en caja.", true);
    enviar.disabled = true;
    try {
      const c = await api("POST", "/api/dia", {
        fecha: d.fecha, ventas_efectivo: leerPesos(ef.value), ventas_bancolombia: leerPesos(bc.value),
        ventas_datafono: leerPesos(bd.value), canjes_regalo: leerPesos(cj.value), citas: parseInt(citas.value || "0", 10) || 0,
        contado: leerPesos(contado.value), nota: nota.value,
      });
      toast(c.diferencia === 0 ? "Cierre enviado: la caja cuadra" : `Cierre enviado con diferencia de ${pesos(c.diferencia)}`);
      refrescar();
    } catch (err: any) { toast(err.message, true); enviar.disabled = false; }
  } },
    h("h2", { class: "sec", style: "margin-top:0" }, "Ventas del día", h("small", {}, "Copia los pagos de Fresha")),
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "d-ef" }, "Efectivo"), ef),
      h("div", { class: "field" }, h("label", { for: "d-bc" }, "Bancolombia"), bc),
      h("div", { class: "field" }, h("label", { for: "d-bd" }, "Datáfono Bold"), bd),
      h("div", { class: "result" }, "Total que entró", total)),
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "d-cj" }, "Canjes de tarjeta regalo"), cj),
      h("div", { class: "field" }, h("label", { for: "d-ci" }, "Citas agendadas"), citas)),
    h("p", { class: "foot" }, "Los canjes no suman: la plata entró el día que se vendió la tarjeta."),

    h("h2", { class: "sec" }, "Caja", h("button", { type: "button", class: "pill sm", onclick: () => abrirRegistro("gasto") }, "+ Gasto de caja")),
    h("div", { class: "group" },
      h("div", { class: "row plain" }, h("div", { class: "txt t" }, "Había al abrir"), h("div", { class: "v" }, pesos(d.saldo_inicial))),
      d.salidas.map((x: any) => h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, x.descripcion), h("div", { class: "s" }, "Salió de caja")), h("div", { class: "v neg" }, "−" + pesos(x.monto)))),
      d.entradas ? h("div", { class: "row plain" }, h("div", { class: "txt t" }, "Entró a caja (traslados)"), h("div", { class: "v pos" }, "+" + pesos(d.entradas))) : "",
      h("div", { class: "result" }, "Debería haber", esperado)),
    h("div", { class: "group amount" }, contado, h("div", { class: "lbl" }, "Contado en caja")),
    h("div", { class: "trio", style: "grid-template-columns:1fr" }, h("div", { class: "metric" }, h("div", { class: "k" }, difLbl), dif)),
    h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "d-no" }, "Nota"), nota)),
    enviar);

  root.replaceChildren(head, h("div", { class: "split two" }, form, historial));
}

function resumen(ef: number, bc: number, bd: number, cj: number) {
  const fila = (k: string, v: number) => h("div", { class: "row plain" }, h("div", { class: "txt t" }, k), h("div", { class: "v" }, pesos(v)));
  return h("div", { class: "group", style: "margin-top:14px" }, fila("Efectivo", ef), fila("Bancolombia", bc), fila("Datáfono Bold", bd),
    h("div", { class: "result" }, "Total que entró", h("span", { class: "n num" }, pesos(ef + bc + bd))),
    h("div", { class: "row plain" }, h("div", { class: "txt s" }, "Canjes de tarjeta regalo (no suman)"), h("div", { class: "v" }, pesos(cj))));
}

