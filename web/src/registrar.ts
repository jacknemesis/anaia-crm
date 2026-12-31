// Registro de movimientos. abrirRegistro es el registro rápido (gasto del spa
// o vale de una socia), pensado para ser tan corto como un mensaje al grupo.
// abrirOtros guarda los registros poco frecuentes (traslados, devoluciones,
// ajustes) y solo lo ven las socias.
import { h, api, sheet, toast, tile, seg, inputPesos, leerPesos, nombreMes, moverMes, mesDe, pesos } from "./lib";
import { icon, estiloCuenta, iconoCategoria } from "./icons";
import { state, esSocia, refrescar, cargarCatalogo, Cuenta } from "./state";

type Modo = "gasto" | "traslado" | "otro";

export function abrirOtros(inicial: Modo = "otro") {
  const cat = state.cat!;
  const rol = state.user!.rol;
  const cuerpo = h("div", { class: "stack-gap" });
  let close = () => {};

  // Las ventas entran por el cierre del día del turno, no aquí.
  const modos: [Modo, string][] = [["otro", "Devolución o ajuste"], ["traslado", "Traslado entre cuentas"]];
  let modo: Modo = inicial;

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
  close = sheet("Otros registros", cuerpo);
  setTimeout(() => (document.getElementById("monto") as HTMLInputElement | null)?.focus(), 80);
}

// ---------- Registro rápido ----------
//
// Tan corto como un mensaje al grupo: foto del comprobante (si hay lectura
// automática, llena el valor y por dónde salió), qué fue, por dónde salió y
// la categoría. La fecha es la del día y el mes contable lo decide la regla
// de cada categoría (el arriendo del 3 de diciembre es de noviembre).

const CATEGORIAS = ["Nómina", "Administrativo", "Servicios", "Publicitario", "Arriendo", "Insumos"];

// Sugerencia de categoría por palabras de la descripción. Solo preselecciona:
// la persona puede cambiarla.
const PISTAS: [RegExp, string][] = [
  [/arriendo|luzmila/i, "Arriendo"],
  [/turno|n[oó]mina|sueldo|quincena|seguridad social|pila/i, "Nómina"],
  [/tiktok|facebook|meta|instagram|publicidad|recarga|pauta|community|dise[nñ]o/i, "Publicitario"],
  [/enel|luz\b|agua|acueducto|eaab|gas\b|vanti|etb|internet|claro|movistar|tigo|servicio/i, "Servicios"],
  [/fresha|papeler|impresi|contador|tr[aá]mite|admin|c[aá]mara de comercio|software/i, "Administrativo"],
  [/insumo|shampoo|champ[uú]|crema|toalla|desechable|lavander|dollarcity|ara\b|d1\b|caf[eé]|agua en botella|producto|bordado/i, "Insumos"],
];
const sugerir = (txt: string) => PISTAS.find(([re]) => re.test(txt))?.[1] ?? "";

type Que = "spa" | "vale_jessica" | "vale_julieth" | "bolsillo";

function opciones<T extends string>(lista: [T, string][], actual: () => T | "", onChange: (v: T) => void, label: string) {
  const box = h("div", { class: "opciones", role: "group", "aria-label": label });
  const pintar = () => box.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", String((b as HTMLElement).dataset.v === actual())));
  for (const [v, txt] of lista) {
    box.appendChild(h("button", { type: "button", class: "opcion", "data-v": v, "aria-pressed": "false", onclick: () => { onChange(v); pintar(); } }, txt));
  }
  pintar();
  return Object.assign(box, { pintar });
}

/** Reduce la foto a JPEG de hasta 1800 px: sube rápido y la IA la puede leer. */
export async function aJPEG(f: File): Promise<File> {
  if (!f.type.startsWith("image/") || f.type === "image/gif") return f;
  try {
    const bmp = await createImageBitmap(f);
    const k = Math.min(1, 1800 / Math.max(bmp.width, bmp.height));
    const c = document.createElement("canvas");
    c.width = Math.round(bmp.width * k); c.height = Math.round(bmp.height * k);
    c.getContext("2d")!.drawImage(bmp, 0, 0, c.width, c.height);
    const blob = await new Promise<Blob | null>((ok) => c.toBlob(ok, "image/jpeg", 0.86));
    return blob ? new File([blob], f.name.replace(/\.\w+$/, "") + ".jpg", { type: "image/jpeg" }) : f;
  } catch { return f; }
}

/** Gasto que llegó por el grupo de WhatsApp: abre el registro ya lleno, sin guardar nada. */
export interface Propuesta { whatsapp: number; monto: number; origen: string; descripcion: string; fecha: string; foto: string; imagen: boolean; deQuien: string }

export function abrirRegistro(prop?: Propuesta) {
  const cat = state.cat!;
  const rol = state.user!.rol;
  const turno = rol === "turno";
  let close = () => {};

  const porClave = (k: string) => cat.cuentas.find((c) => c.clave === k && !c.congelada);
  const salidas: [string, string][] = (turno ? ["caja"] : ["caja", "bancolombia", "bold"])
    .filter((k) => porClave(k)).map((k) => [k, k === "caja" ? "Efectivo" : k === "bold" ? "Bold" : "Bancolombia"]);
  const ques: [Que, string][] = esSocia()
    ? [["spa", "Gasto del spa"], ["vale_jessica", "Vale Jessica"], ["vale_julieth", "Vale Julieth"], ["bolsillo", "De un bolsillo"]]
    : [["spa", "Gasto del spa"]];
  // Bolsillos de los que se paga a mano: utilidades de cada socia, diezmo,
  // reinversión, deuda, ahorro. "Por pagar" se descuenta solo y el sobrante
  // se mueve desde Ajustes.
  const bolsillos = cat.bolsillos.filter((b) => b.clave !== "por_pagar" && b.clave !== "sobrante");
  let bolsilloID = 0;
  const catVale = (q: Que) => cat.categorias.find((x) => x.nombre === (q === "vale_jessica" ? "Vales Jessica" : "Vales Julieth"));

  let que: Que | "" = ques.length === 1 ? "spa" : "";
  let salida = salidas.length === 1 ? salidas[0][0] : "";
  let categoria = turno ? "Insumos" : "";
  let categoriaTocada = false;
  let excesoA: "siguiente" | "utilidades" | "" = "";
  let archivo: File | null = null;

  // Valor: la cifra grande es lo primero que se ve.
  const monto = inputPesos({ "aria-label": "Valor", id: "monto" });
  const leido = h("p", { class: "leido", hidden: true });
  const valor = h("div", { class: "valor" }, monto, leido);

  // Foto: primer paso. La banda del segundo paso muestra la miniatura y lo que se leyó.
  const fotoCam = h("input", { type: "file", accept: "image/*", capture: "environment", class: "sr", id: "f-cam" });
  const fotoGal = h("input", { type: "file", accept: "image/*,application/pdf", class: "sr", id: "f-gal" });
  const fotoImg = h("img", { alt: "", hidden: true });
  const fotoT = h("b", {}, "Comprobante");
  const fotoS = h("span", {}, "");
  const foto = h("div", { class: "leido-banda", hidden: true }, fotoImg, h("p", {}, fotoT, fotoS));

  const desc = h("input", { id: "f-desc", maxlength: 300, autocomplete: "off", enterkeyhint: "done" });

  const queBox = opciones(ques, () => que, (v) => { que = v; if (prop) desc.dispatchEvent(new Event("input")); actualizar(); }, "Qué fue");
  const salidaBox = opciones(salidas, () => salida, (v) => { salida = v; actualizar(); }, "Por dónde salió");
  let sugerida = "";
  const catBox = (() => {
    const box = h("div", { class: "cat6", role: "group", "aria-label": "Categoría" });
    const pintar = () => {
      box.replaceChildren(...CATEGORIAS.map((c) => h("button", { type: "button", class: "c6", "aria-pressed": String(c === categoria), onclick: () => { categoria = c; categoriaTocada = true; pintar(); } },
        !categoriaTocada && c === sugerida && c !== categoria ? h("span", { class: "suger" }, "Sugerida") : "", icon(iconoCategoria[c]), c)));
    };
    pintar();
    return Object.assign(box, { pintar });
  })();
  const excesoBox = opciones([["siguiente", "Sueldo del mes siguiente"], ["utilidades", "Adelanto de utilidades"]] as ["siguiente" | "utilidades", string][],
    () => excesoA, (v) => (excesoA = v), "A dónde va lo que pasa del sueldo");

  const pasoQue = h("div", { class: "paso" }, h("div", { class: "paso-t" }, "¿Qué fue?"), queBox);
  const pasoSalida = h("div", { class: "paso" }, h("div", { class: "paso-t" }, "¿Por dónde salió?"), salidaBox);
  const pasoCat = h("div", { class: "paso" }, h("div", { class: "paso-t" }, "Categoría"), catBox);
  const bolBox = opciones(bolsillos.map((b) => [String(b.id), b.nombre] as [string, string]), () => (bolsilloID ? String(bolsilloID) : ""),
    (v) => { bolsilloID = Number(v); actualizar(); }, "De qué bolsillo sale");
  const bolSaldo = h("p", { class: "cupo" });
  const pasoBol = h("div", { class: "paso" }, h("div", { class: "paso-t" }, "¿De qué bolsillo sale?"), bolBox, bolSaldo);
  const cupoTxt = h("p", { class: "cupo" });
  const excesoT = h("div", { class: "paso-t" });
  const pasoExceso = h("div", { class: "paso aviso-exceso", hidden: true }, excesoT, excesoBox);
  const pasoDesc = h("div", { class: "paso" }, h("label", { class: "paso-t", for: "f-desc" }, "Descripción"), desc);
  const fechaProp = h("input", { type: "date", id: "f-fecha", max: cat.hoy });
  const pasoFecha = prop ? h("div", { class: "paso" }, h("label", { class: "paso-t", for: "f-fecha" }, "Fecha del pago"), fechaProp) : "";

  const cupoDe = (q: Que) => { const c = catVale(q); return c ? cat.cupos.find((x) => x.categoria_id === c.id) : undefined; };

  function actualizar() {
    const esVale = que === "vale_jessica" || que === "vale_julieth";
    pasoCat.hidden = que !== "spa" || turno;
    pasoBol.hidden = que !== "bolsillo";
    const bol = bolsillos.find((b) => b.id === bolsilloID);
    bolSaldo.textContent = bol ? `Disponible: ${pesos(bol.saldo)}` + (leerPesos(monto.value) > bol.saldo ? `. Queda en ${pesos(bol.saldo - leerPesos(monto.value))} (anticipo).` : "") : "";
    desc.placeholder = esVale ? "Para qué fue (opcional)" : que === "bolsillo" ? "Ej.: diezmo a la iglesia, mueble, gasto personal" : turno ? "Qué se compró" : "Ej.: Turno Diana, recarga TikTok";
    const banco = salida === "bancolombia" || salida === "bold";
    void banco;
    // Vales: cuánto queda del sueldo y qué pasa si se pasa.
    cupoTxt.hidden = !esVale;
    pasoExceso.hidden = true;
    if (esVale) {
      const cu = cupoDe(que as Que);
      const quien = que === "vale_jessica" ? "Jessica" : "Julieth";
      const disp = (cu?.disponible ?? 0) + (cu?.por_pagar ?? 0);
      cupoTxt.textContent = cu
        ? (cu.por_pagar ? `A ${quien} le faltan ${pesos(cu.por_pagar)} de un sueldo ya cerrado; este vale lo cubre primero. ` : "") + `Del sueldo le quedan ${pesos(cu.disponible)}.`
        : "";
      const v = leerPesos(monto.value);
      if (cu && v > disp) {
        excesoT.textContent = `Pasa del sueldo por ${pesos(v - disp)}. ¿De dónde sale ese resto?`;
        pasoExceso.hidden = false;
      } else excesoA = "";
    }
    excesoBox.pintar();
  }

  monto.addEventListener("input", actualizar);
  desc.addEventListener("input", () => {
    if (categoriaTocada || que !== "spa" || turno) return;
    const s = sugerir(desc.value);
    if (s && s !== categoria) { categoria = s; sugerida = s; catBox.pintar(); }
  });

  let irPaso2 = () => {};
  async function recibir(f: File) {
    archivo = await aJPEG(f);
    if (archivo.type.startsWith("image/")) { fotoImg.src = URL.createObjectURL(archivo); fotoImg.hidden = false; }
    foto.hidden = false;
    foto.classList.add("lista");
    fotoT.textContent = "Comprobante listo";
    fotoS.textContent = archivo.name;
    irPaso2();
    if (!cat.lectura) return;
    foto.classList.add("leyendo");
    fotoT.textContent = "Leyendo el comprobante…";
    fotoS.textContent = "";
    try {
      const fd = new FormData();
      fd.set("comprobante", archivo);
      const l = await api<{ monto: number; origen: string; destinatario: string; concepto: string; confianza: number }>("POST", "/api/comprobantes/leer", fd);
      const llenado: string[] = [];
      if (l.monto > 0 && !leerPesos(monto.value)) { monto.value = pesos(l.monto); llenado.push("el valor"); }
      if ((l.origen === "bancolombia" || l.origen === "bold") && salidas.some(([k]) => k === l.origen) && !salida) {
        salida = l.origen; salidaBox.pintar(); llenado.push("el banco");
      }
      const d = [l.destinatario, l.concepto].filter(Boolean).join(" · ");
      if (d && !desc.value) { desc.value = d; desc.dispatchEvent(new Event("input")); llenado.push("la descripción"); }
      if (llenado.length) {
        fotoT.textContent = "Leí la captura";
        fotoS.textContent = `Leí ${llenado.join(", ").replace(/, ([^,]*)$/, " y $1")}. Revísalo antes de guardar.`;
      } else {
        fotoT.textContent = "No encontré datos claros";
        fotoS.textContent = "Escribe el valor a mano.";
      }
    } catch {
      fotoT.textContent = "No pude leerla";
      fotoS.textContent = "Escribe el valor a mano.";
    } finally {
      foto.classList.remove("leyendo");
      actualizar();
    }
  }
  for (const inp of [fotoCam, fotoGal]) inp.addEventListener("change", () => { const f = inp.files?.[0]; if (f) void recibir(f); });

  const guardar = h("button", { class: "pill dark big", type: "submit" }, "Guardar");
  const puntos = h("div", { class: "pasos-reg", "aria-hidden": "true" }, h("i", { class: "on" }), h("i"));

  // Paso 1: la captura. En efectivo se puede seguir sin foto.
  const visor = h("div", { class: "visor" },
    h("span", { class: "esq a" }), h("span", { class: "esq b" }), h("span", { class: "esq c" }), h("span", { class: "esq d" }),
    h("div", {}, h("b", {}, turno ? "Foto del comprobante" : "Sube la captura del pago"),
      h("small", {}, cat.lectura ? "Leo el valor y el banco por ti." : "Todo pago por banco lleva captura.")),
    h("span", { class: "linea" }));
  const filaGuia = (ico: string, t: string, sub: string) => h("div", { class: "row plain" }, tile(ico, "butter"), h("div", { class: "txt" }, h("div", { class: "t" }, t), h("div", { class: "s" }, sub)));
  const paso1 = h("div", { class: "paso1" },
    visor,
    h("div", { class: "botones2" },
      h("label", { class: "btn2 negro", for: "f-cam" }, icon("camera"), "Tomar foto"),
      h("label", { class: "btn2", for: "f-gal" }, icon("gallery"), "Galería")),
    fotoCam, fotoGal,
    h("div", { class: "group guia" },
      filaGuia("bank", "Bancolombia", "La pantalla de “Transferencia exitosa”"),
      filaGuia("wallet", "Bold", "El detalle del movimiento, no la lista"),
      filaGuia("eye", "Tapa la clave dinámica", "Antes de tomar la captura")),
    h("button", { type: "button", class: "link-sutil sin-foto", onclick: () => irPaso2() }, "Es en efectivo: sigo sin foto"));

  // Paso 2: revisar y guardar.
  const paso2 = h("div", { class: "registro paso2", hidden: true },
    foto,
    prop && !prop.foto ? h("label", { class: "btn2", for: "f-gal" }, icon("gallery"), "Adjuntar captura") : "",
    valor,
    ques.length > 1 ? pasoQue : "",
    cupoTxt,
    esSocia() ? pasoBol : "",
    salidas.length > 1 ? pasoSalida : "",
    pasoCat,
    pasoExceso,
    pasoFecha,
    pasoDesc,
    guardar,
    esSocia() ? h("button", { type: "button", class: "link-sutil", onclick: () => { close(); abrirOtros(); } }, "Otros registros: devoluciones, ajustes, traslados") : "");
  const form = h("form", { class: "registro-pasos", novalidate: true }, puntos, paso1, paso2);
  irPaso2 = () => {
    paso1.hidden = true;
    paso2.hidden = false;
    puntos.children[1].classList.add("on");
    if (!leerPesos(monto.value)) setTimeout(() => monto.focus(), 60);
  };
  if (prop) {
    if (prop.monto) monto.value = pesos(prop.monto);
    const clave = prop.origen === "efectivo" ? "" : prop.origen; // hay varias cajas: la elige la persona
    if (salidas.some(([k]) => k === clave)) { salida = clave; salidaBox.pintar(); }
    desc.value = prop.descripcion.slice(0, 300);
    fechaProp.value = prop.fecha > cat.hoy ? cat.hoy : prop.fecha;
    if (prop.foto) {
      if (prop.imagen) { fotoImg.src = prop.foto; fotoImg.hidden = false; }
      foto.hidden = false;
      foto.classList.add("lista");
      fotoT.textContent = "Comprobante del grupo";
      fotoS.textContent = `Lo envió ${prop.deQuien}. Revisa los datos antes de guardar.`;
    }
    irPaso2();
  }
  actualizar();

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const v = leerPesos(monto.value);
    if (!v) return toast("Escribe el valor.", true), monto.focus();
    if (!que) return toast("Elige qué fue.", true);
    if (!salida) return toast("Elige por dónde salió.", true);
    if (que === "spa" && !categoria) return toast("Elige la categoría.", true);
    if (prop && !fechaProp.value) return toast("Escribe la fecha del pago.", true);
    if (que === "bolsillo" && !bolsilloID) return toast("Elige de qué bolsillo sale.", true);
    if (!pasoExceso.hidden && !excesoA) return toast("Elige de dónde sale lo que pasa del sueldo.", true);
    if ((salida === "bancolombia" || salida === "bold") && !archivo && !prop?.foto) return toast("Adjunta la captura del pago.", true);
    const fd = new FormData();
    let nombreCat = "";
    if (que === "bolsillo") {
      const b = bolsillos.find((x) => x.id === bolsilloID)!;
      nombreCat = b.nombre;
      fd.set("tipo", "retiro_utilidad");
      fd.set("bolsillo_id", String(b.id));
    } else {
      nombreCat = que === "spa" ? categoria : que === "vale_jessica" ? "Vales Jessica" : "Vales Julieth";
      const c = cat.categorias.find((x) => x.nombre === nombreCat);
      if (!c) return toast(`Falta la categoría ${nombreCat} en Ajustes.`, true);
      fd.set("tipo", c.tipo_mov);
      fd.set("categoria_id", String(c.id));
    }
    fd.set("monto", String(v));
    fd.set("cuenta_id", String(porClave(salida)!.id));
    fd.set("fecha_pago", prop ? fechaProp.value : cat.hoy);
    if (prop) fd.set("whatsapp_id", String(prop.whatsapp));
    fd.set("descripcion", desc.value.trim() || nombreCat);
    if (excesoA) fd.set("exceso_a", excesoA);
    if (archivo) fd.set("comprobante", archivo);
    guardar.disabled = true;
    try {
      const r = await api<{ partes: { mes: string; monto: number; tipo: string }[] }>("POST", "/api/movimientos", fd);
      const partes = r.partes ?? [];
      const donde = (p: { mes: string; tipo: string }) => que === "bolsillo" ? "de " + nombreCat : p.tipo === "retiro_utilidad" ? "de utilidades" : p.tipo === "pago_pendiente" ? "de lo que estaba por pagar" : "en " + nombreMes(p.mes).split(" ")[0].toLowerCase();
      toast(partes.length > 1 ? "Guardado: " + partes.map((p) => `${pesos(p.monto)} ${donde(p)}`).join(", ") : `${pesos(v)} guardado ${partes[0] ? donde(partes[0]) : ""}`);
      close();
      await cargarCatalogo();
      refrescar();
    } catch (err: any) {
      toast(err.message, true);
      guardar.disabled = false;
    }
  });

  close = sheet(turno ? "Gasto de caja" : "Registrar", form);
}

export const iconoAgregar = () => icon("plus");
