// Cierre del mes, en el orden en que Jessica lo hace en "Control de
// utilidades": ventas → gastos (con los fijos por pagar) → reparto (deuda,
// diezmo, reinversión, ahorro, saldo a distribuir y porcentajes) → cerrar.
// Al final genera la imagen del reparto para mandarla al grupo de Utilidades.
import { h, api, pesos, selectorMes, nombreMes, inputPesos, leerPesos, toast, moverMes, tile } from "./lib";
import { icon, marca } from "./icons";
import { state, cargarCatalogo } from "./state";

let mesCierre = "";
let paso = 0;
let foco = ""; // input que se estaba editando, para devolverle el foco al recalcular
const manuales = { reinversion: 0, ahorro_empleada: 0, abono_deuda: 0, nota: "" };
let conDisponible = false;

const pct = (bp: number) => (bp / 100).toLocaleString("es-CO", { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + " %";

export async function vistaCierre(root: HTMLElement) {
  const actual = state.cat!.hoy.slice(0, 7);
  if (!mesCierre) mesCierre = state.cat!.mes_abierto || moverMes(actual, -1);
  const q = `reinversion=${manuales.reinversion}&ahorro_empleada=${manuales.ahorro_empleada}&abono_deuda=${manuales.abono_deuda}`;
  const v = await api("GET", `/api/cierres/${mesCierre}?${q}`);
  const pasos = ["Ventas", "Gastos", "Reparto", "Cerrar"];
  const ir = (n: number) => { paso = n; vistaCierre(root); window.scrollTo({ top: 0 }); };

  const head = h("header", { class: "head" },
    h("div", {}, h("p", { class: "sub" }, v.cerrado ? "Cerrado y repartido" : `Borrador de ${nombreMes(mesCierre).split(" ")[0].toLowerCase()}`), h("h1", {}, "Utilidades")),
    selectorMes(mesCierre, (m) => { mesCierre = m; paso = 0; vistaCierre(root); }, actual));

  if (v.cerrado) {
    root.replaceChildren(head,
      h("div", { class: "lock" }, icon("lock"), `${nombreMes(mesCierre)} se cerró el ${new Date(v.cerrado_en).toLocaleDateString("es-CO")}. Las correcciones van como ajuste en un mes abierto.`),
      cascada(v, false),
      imagenReparto(v));
    return;
  }

  const nav = h("nav", { class: "steps", "aria-label": "Pasos del cierre" }, pasos.map((p, i) =>
    h("button", { class: i < paso ? "done" : "", "aria-current": i === paso ? "step" : null, onclick: () => ir(i) },
      h("b", {}, i < paso ? icon("check") : String(i + 1)), p)));

  const res = v.resultado;
  const totalGastos = res.gastos + (v.por_pagar ?? 0);
  const utilidad = res.ventas + res.otros_ingresos - totalGastos;
  let cuerpo: Node;
  if (paso === 0) {
    const porCuenta = Object.entries(res.ventas_por_cuenta ?? {}) as [string, number][];
    const cuentaDe = (id: string) => state.cat!.cuentas.find((c) => String(c.id) === id);
    const nombre = (id: string) => cuentaDe(id)?.nombre ?? "Sin cuenta";
    cuerpo = h("div", {},
      h("div", { class: "group" },
        porCuenta.length ? porCuenta.filter(([, n]) => n).map(([id, n]) => h("div", { class: "row" }, marca(cuentaDe(id)?.clave ?? "", 38), h("div", { class: "txt" }, h("div", { class: "t" }, nombre(id))), h("div", { class: "v" }, pesos(n))))
          : h("div", { class: "row plain" }, h("div", { class: "txt s" }, "No hay ventas registradas en este mes.")),
        h("div", { class: "result" }, "Ventas del mes", h("span", { class: "n num" }, pesos(res.ventas)))),
      h("p", { class: "foot" }, "Compáralo con los pagos del resumen financiero de Fresha. Si falta algo, regístralo antes de seguir."));
  } else if (paso === 1) {
    // Gastos agrupados como en el Excel; cada grupo se abre para ver el detalle.
    const grupos = new Map<string, { total: number; items: any[] }>();
    for (const g of v.gastos as any[]) {
      const k = g.grupo || g.categoria;
      const x = grupos.get(k) ?? { total: 0, items: [] };
      x.total += g.total; x.items.push(g); grupos.set(k, x);
    }
    const fijos: any[] = v.fijos ?? [];
    cuerpo = h("div", {},
      fijos.length ? h("div", {},
        h("h2", { class: "sec", style: "margin-top:4px" }, "Pagos fijos", h("small", {}, "Cuentan aunque no estén pagados")),
        h("div", { class: "group" }, fijos.map((f) => h("div", { class: "row" },
          tile(f.sueldo ? "user" : "home", f.pendiente ? "butter" : "mint"),
          h("div", { class: "txt" }, h("div", { class: "t" }, f.nombre),
            h("div", { class: "s" }, f.pendiente ? `Pagado ${pesos(f.pagado)} de ${pesos(f.monto)}` : "Pagado completo")),
          h("div", { class: "v" + (f.pendiente ? " neg" : "") }, f.pendiente ? pesos(f.pendiente) : icon("check"), f.pendiente ? h("small", {}, "por pagar") : "")))),
        v.por_pagar ? h("p", { class: "foot" }, `Al cerrar, ${pesos(v.por_pagar)} quedan como gasto de ${nombreMes(mesCierre).split(" ")[0].toLowerCase()} y apartados en Por pagar. Cuando subas el comprobante del pago se descuentan de ahí.`) : "") : "",
      h("h2", { class: "sec" }, "Gastos registrados"),
      h("div", { class: "group" },
        grupos.size ? [...grupos.entries()].sort((a, b) => b[1].total - a[1].total).map(([k, x]) =>
          h("details", { class: "grupo-gasto" },
            h("summary", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, k), h("div", { class: "s" }, x.items.reduce((n, i) => n + i.veces, 0) + " registros")), h("div", { class: "v" }, pesos(x.total))),
            x.items.length > 1 || x.items[0].categoria !== k ? x.items.map((i) => h("div", { class: "row plain sub" }, h("div", { class: "txt s" }, i.categoria), h("div", { class: "v s" }, pesos(i.total)))) : ""))
          : h("div", { class: "row plain" }, h("div", { class: "txt s" }, "No hay gastos registrados en este mes.")),
        h("div", { class: "result" }, "Gastos registrados", h("span", { class: "n num" }, pesos(res.gastos)))),
      h("div", { class: "group", style: "margin-top:14px" },
        v.por_pagar ? h("div", { class: "row plain" }, h("div", { class: "txt t" }, "Por pagar"), h("div", { class: "v" }, pesos(v.por_pagar))) : "",
        res.otros_ingresos ? h("div", { class: "row plain" }, h("div", { class: "txt" }, h("div", { class: "t" }, "Otros ingresos"), h("div", { class: "s" }, "Pasados desde un bolsillo")), h("div", { class: "v pos" }, "+" + pesos(res.otros_ingresos))) : "",
        h("div", { class: "row plain" }, h("div", { class: "txt t" }, "Ventas"), h("div", { class: "v" }, pesos(res.ventas))),
        h("div", { class: "row plain" }, h("div", { class: "txt t" }, "Total gastos"), h("div", { class: "v" }, "−" + pesos(totalGastos))),
        h("div", { class: "result" }, "Utilidad", h("span", { class: "n num " + (utilidad < 0 ? "neg" : "pos") }, pesos(utilidad)))));
  } else if (paso === 2) {
    cuerpo = h("div", {}, cascada(v, true, () => vistaCierre(root)),
      v.error ? h("p", { class: "foot neg", role: "alert" }, v.error === "los porcentajes de las socias deben sumar 100 %" ? "Falta configurar el porcentaje de cada socia en Ajustes (deben sumar 100 %)." : v.error) : "",
      h("p", { class: "foot" }, `Primero se restan el abono a la deuda y el ahorro de la empleada; el diezmo es el ${(v.diezmo_pct_bp / 100).toLocaleString("es-CO")} % de lo que queda. La reinversión sale después.`));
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
        await cargarCatalogo();
        vistaCierre(root);
      } catch (err: any) { toast(err.message, true); btn.disabled = false; }
    } }, icon("lock"), `Cerrar ${nombreMes(mesCierre).toLowerCase()}`);
    cuerpo = h("div", { class: "stack-gap" },
      h("div", { class: "lock" }, icon("info"), "Al cerrar, cada valor del reparto pasa a su bolsillo, lo que falta de los fijos queda en Por pagar y el mes se bloquea."),
      cascada(v, false),
      h("div", { class: "group" }, h("div", { class: "field stack" }, h("label", { for: "c-nota" }, "Nota del cierre"), nota)),
      btn,
      imagenReparto(v, true));
  }

  const footer = h("div", { class: "pie-pasos" },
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
  const lin = (k: string, n: number, o: { total?: boolean; menos?: boolean; sub?: string } = {}) =>
    h("div", { class: "lin" + (o.total ? " total" : "") }, h("span", {}, k, o.sub ? h("small", {}, o.sub) : ""), h("b", { class: "num" }, (o.menos && n ? "−" : "") + pesos(n ?? 0)));
  const editar = (k: "reinversion" | "ahorro_empleada" | "abono_deuda", label: string, hint: string) => {
    const inp = inputPesos({ "aria-label": label, placeholder: "Escribir" }, manuales[k] || undefined);
    inp.addEventListener("input", () => {
      manuales[k] = leerPesos(inp.value);
      clearTimeout(t);
      t = window.setTimeout(() => { foco = label; onChange?.(); }, 600);
    });
    return h("label", { class: "lin edit" }, h("span", {}, label, h("small", {}, hint)), inp);
  };
  const reps: any[] = c.repartos ?? [];
  return h("div", { class: "tarj reporte cascade" },
    h("div", { class: "cab" }, h("img", { class: "logo", src: "/logo.svg", alt: "Anaia Spa" }), h("span", {}, `Reporte de ${nombreMes(v.mes).split(" ")[0].toLowerCase()}`)),
    lin("Utilidad del mes", c.utilidad ?? v.resultado.utilidad),
    editable ? editar("abono_deuda", "Abono a deuda", "Lo decides tú, antes del diezmo") : lin("Abono a deuda", c.abono_deuda, { menos: true }),
    lin(`Diezmo ${(v.diezmo_pct_bp / 100 || 10).toLocaleString("es-CO")} %`, c.diezmo, { menos: true, sub: "Después de deuda y ahorro" }),
    editable ? editar("reinversion", "Reinversión", "Lo decides tú") : lin("Reinversión", c.reinversion, { menos: true }),
    editable ? editar("ahorro_empleada", "Ahorro empleada", "Seguridad social y liquidación") : lin("Ahorro empleada", c.ahorro_empleada, { menos: true }),
    lin("Saldo a repartir", c.saldo_a_repartir, { total: true }),
    h("div", { class: "socias" }, reps.map((r: any) => h("div", { class: "socia" },
      h("span", {}, `${r.socia.nombre}${r.socia.pct_bp ? " · " + pct(r.socia.pct_bp) : ""}`), h("b", { class: "num" }, pesos(r.monto))))));
}

// ---------- Imagen del reparto ----------
//
// La que antes se armaba en el Excel y se mandaba como pantallazo al grupo de
// Utilidades. Se dibuja en un canvas con la identidad de Anaia y se comparte
// directo a WhatsApp desde el celular (o se descarga en el computador).

function imagenReparto(v: any, previa = false) {
  const lienzo = h("canvas", { class: "img-reparto", width: 1080, height: 1080, role: "img", "aria-label": `Reparto de ${nombreMes(v.mes)}` });
  const toggle = h("input", { type: "checkbox", class: "toggle", id: "img-disp", role: "switch", checked: conDisponible });
  const pintar = () => dibujar(lienzo, v, conDisponible).catch(() => {});
  toggle.addEventListener("change", () => { conDisponible = toggle.checked; pintar(); });
  const archivo = () => new Promise<File>((ok, ko) => lienzo.toBlob((b) => b ? ok(new File([b], `reparto-${v.mes}.png`, { type: "image/png" })) : ko(new Error("no se pudo crear la imagen")), "image/png"));
  const compartir = h("button", { class: "pill primary", type: "button", onclick: async () => {
    try {
      const f = await archivo();
      if (navigator.canShare?.({ files: [f] })) await navigator.share({ files: [f], title: `Reparto ${nombreMes(v.mes)}` });
      else descargar(f);
    } catch (e: any) { if (e?.name !== "AbortError") toast("No se pudo compartir: descárgala y envíala.", true); }
  } }, icon("share"), "Enviar por WhatsApp");
  const bajar = h("button", { class: "pill", type: "button", onclick: async () => descargar(await archivo()) }, icon("download"), "Descargar");
  pintar();
  return h("section", { class: "reparto-img" },
    h("h2", { class: "sec" }, previa ? "Así queda la imagen para Julieth" : "Imagen para el grupo de Utilidades", previa ? h("small", {}, "Vista previa") : ""),
    h("div", { class: "marco" }, lienzo),
    h("div", { class: "group", style: "margin-top:12px" }, h("div", { class: "field" }, h("label", { for: "img-disp" }, "Mostrar lo disponible"), toggle)),
    previa ? h("p", { class: "foot" }, "Al cerrar, la imagen queda con los valores finales.") : h("div", { class: "acciones-img" }, compartir, bajar));
}

function descargar(f: File) {
  const a = h("a", { href: URL.createObjectURL(f), download: f.name });
  document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(a.href), 4000);
}

let logo: Promise<HTMLImageElement | null> | null = null;
const cargarLogo = () => (logo ??= new Promise((ok) => { const i = new Image(); i.onload = () => ok(i); i.onerror = () => ok(null); i.src = "/logo.svg"; }));

async function dibujar(cv: HTMLCanvasElement, v: any, disponible: boolean) {
  await Promise.all([
    document.fonts.load('700 84px Inter'), document.fonts.load('500 30px Inter'),
  ]).catch(() => {});
  const img = await cargarLogo();
  // Se dibuja en un lienzo alto y al final se recorta a la altura del contenido.
  const borrador = document.createElement("canvas");
  borrador.width = 1080; borrador.height = 1600;
  const x = borrador.getContext("2d")!;
  const W = borrador.width, M = 84;
  const c = v.cascada ?? { repartos: [] };
  const r = v.resultado;
  const gastos = r.gastos + (v.cerrado ? 0 : v.por_pagar ?? 0);
  const ink = "#1C1917", ink2 = "#57534E", gold = "#B07A2C", line = "rgba(176,122,44,.35)";

  x.fillStyle = "#F6F5F2"; x.fillRect(0, 0, W, borrador.height);

  let y = 120;
  if (img) { const h0 = 86, w0 = img.width * (h0 / img.height); x.drawImage(img, (W - w0) / 2, y - 40, w0, h0); y += 86; }
  x.textAlign = "center"; x.fillStyle = gold; x.font = '600 28px Inter';
  x.fillText("Control de utilidades", W / 2, y + 10);
  x.fillStyle = ink; x.font = '700 84px Inter';
  const mes = nombreMes(v.mes);
  x.fillText(mes.charAt(0).toUpperCase() + mes.slice(1), W / 2, y + 100);
  y += 160;

  const fila = (k: string, val: string, opts: { fuerte?: boolean; sub?: string; color?: string } = {}) => {
    x.textAlign = "left"; x.fillStyle = opts.fuerte ? ink : ink2; x.font = `${opts.fuerte ? 700 : 500} 31px Inter`;
    x.fillText(k, M, y);
    if (opts.sub) { x.fillStyle = "#7A736D"; x.font = "500 23px Inter"; x.fillText(opts.sub, M, y + 32); }
    x.textAlign = "right"; x.fillStyle = opts.color ?? ink; x.font = `${opts.fuerte ? 700 : 500} ${opts.fuerte ? 40 : 34}px Inter`;
    x.fillText(val, W - M, y + 2);
    y += opts.sub ? 74 : 58;
  };
  const raya = () => { x.strokeStyle = line; x.lineWidth = 1.5; x.beginPath(); x.moveTo(M, y - 30); x.lineTo(W - M, y - 30); x.stroke(); y += 14; };

  fila("Ventas", pesos(r.ventas));
  if (r.otros_ingresos) fila("Otros ingresos", pesos(r.otros_ingresos));
  fila("Gastos", "−" + pesos(gastos));
  fila("Utilidad del mes", pesos(c.utilidad ?? r.ventas - gastos), { fuerte: true });
  raya();
  if (c.abono_deuda) fila("Abono a deuda", "−" + pesos(c.abono_deuda));
  fila("Diezmo", "−" + pesos(c.diezmo ?? 0), { sub: `${(v.diezmo_pct_bp / 100 || 10).toLocaleString("es-CO")} % después de deuda y ahorro` });
  if (c.reinversion) fila("Reinversión", "−" + pesos(c.reinversion));
  if (c.ahorro_empleada) fila("Ahorro empleada", "−" + pesos(c.ahorro_empleada));
  fila("Saldo a distribuir", pesos(c.saldo_a_repartir ?? 0), { fuerte: true });
  y += 18;

  // Tarjetas de cada socia
  const reps: any[] = c.repartos ?? [];
  const gap = 28, cw = (W - 2 * M - gap) / Math.max(1, reps.length), ch = disponible ? 250 : 200;
  reps.forEach((rp, i) => {
    const cx = M + i * (cw + gap);
    x.fillStyle = "#1C1917"; redondo(x, cx, y, cw, ch, 28); x.fill();
    x.textAlign = "left"; x.fillStyle = "#E2BB7A"; x.font = "700 30px Inter"; x.fillText(rp.socia.nombre, cx + 30, y + 56);
    x.fillStyle = "#A8A29E"; x.font = "500 24px Inter"; x.fillText(rp.socia.pct_bp ? pct(rp.socia.pct_bp) : "", cx + 30, y + 92);
    x.fillStyle = "#F4F2EE"; x.font = "700 50px Inter"; x.fillText(pesos(rp.monto), cx + 30, y + 160);
    if (disponible) {
      const b = state.cat!.bolsillos.find((bb) => bb.socio_id === rp.socia.id);
      if (b) { x.fillStyle = "#A8A29E"; x.font = "500 23px Inter"; x.fillText(`Disponible hoy: ${pesos(b.saldo)}`, cx + 30, y + 210); }
    }
  });
  y += ch + 24;

  const H = Math.max(1080, y + 110);
  cv.width = W; cv.height = H;
  const z = cv.getContext("2d")!;
  z.drawImage(borrador, 0, 0, W, H, 0, 0, W, H);
  z.strokeStyle = line; z.lineWidth = 2; z.strokeRect(36, 36, W - 72, H - 72); // marco fino dorado
  z.textAlign = "center"; z.fillStyle = "#7A736D"; z.font = "500 22px Inter";
  const hoy = new Date().toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" });
  z.fillText(v.cerrado ? `Anaia Spa, cierre del ${new Date(v.cerrado_en).toLocaleDateString("es-CO", { day: "numeric", month: "long" })}` : `Anaia Spa, vista previa del ${hoy}`, W / 2, H - 66);
}

function redondo(x: CanvasRenderingContext2D, a: number, b: number, w: number, hh: number, r: number) {
  x.beginPath(); x.moveTo(a + r, b); x.arcTo(a + w, b, a + w, b + hh, r); x.arcTo(a + w, b + hh, a, b + hh, r);
  x.arcTo(a, b + hh, a, b, r); x.arcTo(a, b, a + w, b, r); x.closePath();
}
