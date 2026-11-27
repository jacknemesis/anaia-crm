// Arqueo de caja diario: reemplaza el cierre que se mandaba al grupo Administrativo.
import { h, api, pesos, tile, inputPesos, leerPesos, toast, fechaLarga } from "./lib";
import { state, refrescar } from "./state";

export async function vistaCaja(root: HTMLElement) {
  const hoy = state.cat!.hoy;
  const [prep, resumen] = await Promise.all([api("GET", `/api/arqueo?fecha=${hoy}`), api("GET", `/api/resumen?mes=${hoy.slice(0, 7)}`)]);
  const a = prep.arqueo;
  const ini = inputPesos({ id: "a-ini" }, a.saldo_inicial);
  const ven = inputPesos({ id: "a-ven" }, a.ventas_efectivo);
  const val = inputPesos({ id: "a-val" }, a.vales);
  const con = inputPesos({ id: "a-con", placeholder: "Cuenta los billetes" });
  const nota = h("textarea", { id: "a-nota", placeholder: "Si no cuadra, cuenta qué pasó", maxlength: 300 });
  const esperado = h("div", { class: "n num" });
  const dif = h("div", { class: "n num" });
  const difTxt = h("span", {});

  const calc = () => {
    const e = leerPesos(ini.value) + leerPesos(ven.value) - leerPesos(val.value);
    esperado.textContent = pesos(e);
    if (!con.value) { dif.textContent = "—"; dif.className = "n num"; difTxt.textContent = "Diferencia"; return; }
    const d = leerPesos(con.value) - e;
    dif.textContent = d === 0 ? "Cuadra" : pesos(Math.abs(d));
    dif.className = "n num " + (d === 0 ? "pos" : "neg");
    difTxt.textContent = d === 0 ? "Diferencia" : d > 0 ? "Sobra" : "Falta";
  };
  [ini, ven, val, con].forEach((i) => i.addEventListener("input", calc));
  calc();

  const guardar = h("button", { class: "pill primary big", type: "submit" }, "Guardar arqueo");
  const form = h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!con.value) return toast("Escribe cuánto contaste en la caja.", true);
    guardar.disabled = true;
    try {
      const r = await api("POST", "/api/arqueo", { fecha: hoy, nota: nota.value, arqueo: {
        saldo_inicial: leerPesos(ini.value), ventas_efectivo: leerPesos(ven.value), vales: leerPesos(val.value), contado: leerPesos(con.value) } });
      toast(r.diferencia === 0 ? "Arqueo guardado: la caja cuadra" : `Arqueo guardado con diferencia de ${pesos(r.diferencia)}`);
      refrescar();
    } catch (err: any) { toast(err.message, true); guardar.disabled = false; }
  } },
    h("div", { class: "group" },
      h("div", { class: "field" }, h("label", { for: "a-ini" }, "Saldo inicial"), ini),
      h("div", { class: "field" }, h("label", { for: "a-ven" }, "Ventas en efectivo"), ven),
      h("div", { class: "field" }, h("label", { for: "a-val" }, "Vales y salidas"), val)),
    h("p", { class: "foot" }, "Ventas y vales vienen de lo registrado hoy en Caja. Corrígelos solo si falta registrar algo."),
    h("div", { class: "trio", style: "grid-template-columns:1fr 1fr" },
      h("div", { class: "metric" }, h("div", { class: "k" }, "Debería haber"), esperado),
      h("div", { class: "metric" }, h("div", { class: "k" }, difTxt), dif)),
    h("div", { class: "group amount" }, con, h("div", { class: "lbl" }, "Contado en caja")),
    h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "a-nota" }, "Nota"), nota)),
    guardar);

  const arqueos: any[] = resumen.arqueos ?? [];
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Arqueo de caja"), h("p", {}, fechaLarga(hoy)))),
    h("div", { class: "split two" }, form,
      h("div", {}, h("h2", { class: "sec", style: "margin-top:0" }, "Últimos arqueos"),
        arqueos.length ? h("div", { class: "group" }, arqueos.map((x) => h("div", { class: "row" },
          tile(x.diferencia === 0 ? "check" : "alert", x.diferencia === 0 ? "mint" : "rose"),
          h("div", { class: "txt" }, h("div", { class: "t" }, fechaLarga(x.fecha)), h("div", { class: "s" }, x.nota || `Contó ${x.usuario}`)),
          h("div", { class: "v" + (x.diferencia ? " neg" : "") }, x.diferencia ? pesos(x.diferencia) : "Cuadra", h("small", {}, pesos(x.contado))))))
          : h("div", { class: "group" }, h("div", { class: "empty" }, "Todavía no hay arqueos.")))));
}
