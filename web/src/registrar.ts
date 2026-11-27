// Hoja "Registrar": el único lugar donde entra un movimiento. Reemplaza los
// mensajes en los grupos de WhatsApp (brief 4.1).
import { h, api, sheet, toast, tile, seg, inputPesos, leerPesos, nombreMes, moverMes, mesDe, pesos } from "./lib";
import { icon, estiloCuenta } from "./icons";
import { state, esSocia, refrescar, cargarCatalogo, Cuenta } from "./state";

type Modo = "gasto" | "traslado" | "otro";

export function abrirRegistro(inicial: Modo = "gasto") {
  const cat = state.cat!;
  const rol = state.user!.rol;
  const cuerpo = h("div", { class: "stack-gap" });
  let close = () => {};

  // Las ventas entran por el cierre del día del turno, no aquí.
  const modos: [Modo, string][] = rol === "turno" ? [["gasto", "Gasto de caja"]]
    : rol === "staff" ? [["gasto", "Gasto"]]
    : [["gasto", "Gasto"], ["traslado", "Traslado"], ["otro", "Otro"]];
  let modo: Modo = rol === "socia" ? inicial : "gasto";

  const pintar = () => {
    cuerpo.replaceChildren(modos.length > 1 ? seg(modos, modo, (m) => { modo = m; pintar(); }, "Tipo de registro") : "", formulario(modo));
  };

  function selectorCuenta(cuentas: Cuenta[], elegida: { id: number }, onChange?: () => void, label = "Cuenta") {
    const box = h("div", { class: "accounts", role: "group", "aria-label": label });
    for (const c of cuentas) {
      const [ic, col] = estiloCuenta[c.clave] ?? ["wallet", "sky"];
      box.appendChild(h("button", { type: "button", class: "acc", "aria-pressed": String(c.id === elegida.id), onclick: () => {
        elegida.id = c.id;
        box.querySelectorAll(".acc").forEach((b) => b.setAttribute("aria-pressed", String(b === btn(c.id))));
        onChange?.();
      }, "data-id": c.id }, tile(ic, col), c.nombre.replace(" efectivo", "")));
    }
    const btn = (id: number) => box.querySelector(`[data-id="${id}"]`);
    return box;
  }

  function formulario(m: Modo): HTMLElement {
    const hoy = cat.hoy;
    // Caja Social está congelada; el datáfono no paga gastos (solo traslados).
    const activas = cat.cuentas.filter((c) => !c.congelada);
    const cuentas = rol === "turno" ? activas.filter((c) => c.clave === "caja")
      : m === "gasto" ? activas.filter((c) => c.tipo !== "datafono") : activas;
    const cuenta = { id: cuentas.length === 1 ? cuentas[0].id : (cuentas.find((c) => c.clave === "caja")?.id ?? 0) };
    const destino = { id: 0 };
    const monto = inputPesos({ "aria-label": "Monto", id: "monto" });
    const fecha = h("input", { type: "date", value: hoy, max: hoy, id: "f-fecha" });
    const desc = h("input", { id: "f-desc", placeholder: "Qué fue", maxlength: 300 });
    const mesSel = h("select", { id: "f-mes" });
    const mesHint = h("div", { class: "hint" });
    let tipoOtro = "devolucion";
    let excesoA = "siguiente";
    let signo = "1";
    let archivo: File | null = null;

    // Categorías de gasto activas; la categoría decide el tipo (Descuentos Bold → comisión).
    const cats = cat.categorias.filter((c) => c.activa);
    const catSel = h("select", { id: "f-cat" }, h("option", { value: "" }, "Elige…"), cats.map((c) => h("option", { value: c.id }, c.nombre)));
    // Primero los bolsillos de utilidades de las socias; después los fondos.
    const bolsillos = [...cat.bolsillos].sort((a, b) => Number(!a.socio_id) - Number(!b.socio_id));
    const usarBolsillo = h("input", { type: "checkbox", class: "toggle", id: "f-vale", role: "switch" });
    const bolSel = h("select", { id: "f-bol" }, bolsillos.map((b) => h("option", { value: b.id }, b.nombre)));
    const filaCat = h("div", { class: "field" }, h("label", { for: "f-cat" }, "Categoría"), catSel);
    const filaBol = h("div", { class: "field", hidden: true }, h("label", { for: "f-bol" }, "Con cargo a"), bolSel);
    const filaMes = h("div", { class: "field" }, h("label", { for: "f-mes" }, "Mes contable"), mesSel);
    // Vales de sueldo: el mes lo decide el cupo; aquí solo se elige qué hacer si se pasa del tope.
    const filaExceso = h("div", { class: "field", hidden: true }, h("span", { class: "l" }, "Si pasa del sueldo"),
      seg([["siguiente", "Mes siguiente"], ["utilidades", "Utilidades"]], "siguiente", (v) => (excesoA = v), "Qué hacer con el excedente"));

    const actualizarMes = () => {
      const f = fecha.value || hoy;
      const c = cats.find((x) => String(x.id) === catSel.value);
      const anterior = m === "gasto" && !usarBolsillo.checked && c?.regla_mes === "anterior";
      const cupo = m === "gasto" && !usarBolsillo.checked && c?.regla_mes === "cupo";
      filaMes.hidden = cupo;
      filaExceso.hidden = !cupo;
      const propio = mesDe(f);
      const prev = moverMes(propio, -1);
      mesSel.replaceChildren(h("option", { value: propio }, nombreMes(propio)), h("option", { value: prev }, nombreMes(prev)));
      mesSel.value = anterior ? prev : propio;
      mesHint.textContent = cupo
        ? `Cuenta para el sueldo del mes abierto más antiguo, hasta ${pesos(c!.tope_mensual ?? 0)}.`
        : anterior ? `${c!.nombre} se paga a inicios de mes y va en ${nombreMes(prev).toLowerCase()}.` : "";
    };
    catSel.addEventListener("change", actualizarMes);
    fecha.addEventListener("change", actualizarMes);
    usarBolsillo.addEventListener("change", () => {
      filaBol.hidden = !usarBolsillo.checked;
      filaCat.hidden = usarBolsillo.checked;
      actualizarMes();
    });
    actualizarMes();

    const foto = h("input", { type: "file", accept: "image/*,application/pdf", capture: "environment" });
    const fotoTxt = h("div", { class: "txt" }, h("div", { class: "t" }, "Foto del comprobante"), h("div", { class: "s" }, "Toca para tomarla o elegirla"));
    const fotoBox = h("label", { class: "photo" }, tile("camera", "butter"), fotoTxt, foto);
    foto.addEventListener("change", () => {
      archivo = foto.files?.[0] ?? null;
      if (!archivo) return;
      fotoTxt.querySelector(".s")!.textContent = archivo.name;
      if (archivo.type.startsWith("image/")) {
        const img = h("img", { alt: "Vista previa del comprobante", src: URL.createObjectURL(archivo) });
        fotoBox.querySelector("img")?.remove();
        fotoBox.appendChild(img);
      }
    });

    const guardar = h("button", { class: "pill primary big", type: "submit" }, "Guardar");
    const form = h("form", { class: "stack-gap", novalidate: true });

    const grupoMonto = h("div", { class: "group amount" }, monto, h("div", { class: "lbl" }, m === "traslado" ? "Valor que se mueve" : "Valor"));

    if (m === "gasto") {
      form.append(grupoMonto,
        h("div", { class: "group" }, selectorCuenta(cuentas, cuenta, undefined, "Pagado desde")),
        h("div", { class: "group" },
          filaCat,
          esSocia() ? h("div", { class: "field" }, h("label", { for: "f-vale" }, "Gasto personal de una socia"), usarBolsillo) : "",
          filaBol,
          h("div", { class: "field" }, h("label", { for: "f-desc" }, "Descripción"), desc),
          h("div", { class: "field" }, h("label", { for: "f-fecha" }, "Fecha de pago"), fecha),
          filaMes,
          filaExceso,
        ),
        h("p", { class: "foot" }, mesHint),
        h("div", { class: "group" }, fotoBox));
    } else if (m === "traslado") {
      form.append(grupoMonto,
        h("h2", { class: "sec" }, "Sale de"), h("div", { class: "group" }, selectorCuenta(cuentas, cuenta, undefined, "Sale de")),
        h("h2", { class: "sec" }, "Entra a"), h("div", { class: "group" }, selectorCuenta(cuentas, destino, undefined, "Entra a")),
        h("div", { class: "group" },
          h("div", { class: "field" }, h("label", { for: "f-desc" }, "Motivo"), desc),
          h("div", { class: "field" }, h("label", { for: "f-fecha" }, "Fecha"), fecha)),
        h("p", { class: "foot" }, "Ejemplo: el vuelto de un pago en efectivo que se devolvió por transferencia sale de Bancolombia y entra a Caja."));
    } else {
      const tipos: [string, string][] = [["devolucion", "Devolución a clienta"], ["anulacion", "Venta anulada"], ["reintegro", "Reintegro del banco"]];
      if (esSocia()) tipos.push(["reintegro_util", "Reintegro a utilidades"], ["ajuste", "Ajuste"]);
      const tipoSel = h("select", { id: "f-tipo" }, tipos.map(([v, t]) => h("option", { value: v }, t)));
      const filaSigno = h("div", { class: "field", hidden: true }, h("span", { class: "l" }, "Efecto"),
        seg([["1", "Suma"], ["-1", "Resta"]], "1", (v) => (signo = v), "Efecto del ajuste"));
      const filaBolOtro = h("div", { class: "field", hidden: true }, h("label", { for: "f-bol2" }, "Suma a"),
        h("select", { id: "f-bol2", onchange: (e: Event) => bolSel.value = (e.target as HTMLSelectElement).value }, bolsillos.map((b) => h("option", { value: b.id }, b.nombre))));
      tipoSel.addEventListener("change", () => {
        tipoOtro = tipoSel.value;
        filaSigno.hidden = tipoOtro !== "ajuste";
        filaBolOtro.hidden = tipoOtro !== "reintegro_util";
      });
      form.append(grupoMonto,
        h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "f-tipo" }, "Qué pasó"), tipoSel), filaSigno, filaBolOtro),
        h("div", { class: "group" }, selectorCuenta(cuentas, cuenta, undefined, "Cuenta")),
        h("div", { class: "group" },
          h("div", { class: "field" }, h("label", { for: "f-desc" }, "Detalle"), desc),
          h("div", { class: "field" }, h("label", { for: "f-fecha" }, "Fecha"), fecha)),
        h("p", { class: "foot" }, "Las devoluciones y anulaciones restan de las ventas del mes. Los reintegros del banco restan de los cargos bancarios. Un reintegro a utilidades entra a la cuenta y suma al bolsillo elegido."));
    }
    form.append(guardar);

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      const valor = leerPesos(monto.value);
      if (!valor) return toast("Escribe el valor.", true), monto.focus();
      if (!cuenta.id) return toast(m === "traslado" ? "Elige de qué cuenta sale." : "Elige la cuenta.", true);
      guardar.disabled = true;
      try {
        if (m === "traslado") {
          if (!destino.id) throw new Error("Elige a qué cuenta entra.");
          await api("POST", "/api/traslados", { origen: cuenta.id, destino: destino.id, monto: valor, fecha: fecha.value, descripcion: desc.value });
        } else {
          const fd = new FormData();
          let tipo = m === "otro" ? tipoOtro : "gasto";
          if (tipo === "reintegro_util") {
            tipo = "ajuste";
            signo = "1";
            fd.set("bolsillo_id", bolSel.value);
          }
          if (m === "gasto") {
            if (usarBolsillo.checked) {
              tipo = "retiro_utilidad";
              fd.set("bolsillo_id", bolSel.value);
            } else {
              const c = cats.find((x) => String(x.id) === catSel.value);
              if (!c) throw new Error("Elige la categoría del gasto.");
              tipo = c.tipo_mov;
              fd.set("categoria_id", String(c.id));
              if (c.regla_mes === "cupo") fd.set("exceso_a", excesoA);
            }
            if (!filaMes.hidden) fd.set("mes_contable", mesSel.value);
          }
          if (tipo === "ajuste") fd.set("signo", signo);
          fd.set("tipo", tipo);
          fd.set("monto", String(valor));
          fd.set("cuenta_id", String(cuenta.id));
          fd.set("fecha_pago", fecha.value);
          fd.set("descripcion", desc.value);
          if (archivo) fd.set("comprobante", archivo);
          const r = await api<{ partes: { mes: string; monto: number; tipo: string }[] }>("POST", "/api/movimientos", fd);
          const partes = r.partes ?? [];
          if (partes.length > 1) {
            toast("Vale repartido: " + partes.map((p) => `${pesos(p.monto)} ${p.tipo === "retiro_utilidad" ? "a utilidades" : "a " + nombreMes(p.mes).split(" ")[0].toLowerCase()}`).join(", "));
          } else if (partes.length === 1) {
            toast(`${pesos(valor)} guardado en ${nombreMes(partes[0].mes).toLowerCase()}`);
          }
        }
        if (m === "traslado") toast(`Traslado de ${pesos(valor)} guardado`);
        close();
        await cargarCatalogo();
        refrescar();
      } catch (err: any) {
        toast(err.message, true);
        guardar.disabled = false;
      }
    });
    return form;
  }

  pintar();
  close = sheet("Registrar", cuerpo);
  setTimeout(() => (document.getElementById("monto") as HTMLInputElement | null)?.focus(), 80);
}

export const iconoAgregar = () => icon("plus");
