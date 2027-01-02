// Grupo de WhatsApp y correo no-reply. Lo que llega del grupo es una propuesta:
// se ve como llegó, con lo que se leyó, y una socia decide si se registra.
import { h, api, pesos, tile, toast, sheet, empty } from "./lib";
import { icon } from "./icons";
import { state, refrescar } from "./state";
import { abrirRegistro } from "./registrar";
import { cerrarDesdeMensaje } from "./dia";

interface Lectura { monto: number; fecha: string; origen: string; destinatario: string; concepto: string; confianza: number; clase: string; cierre?: Cierre }
interface Cierre { efectivo: number; bancolombia: number; bold: number; canjes: number; caja: number; citas: number }
interface Mensaje { id: number; grupo: string; autor: string; enviado: string; tipo: string; texto: string; archivo: string; mime: string; estado: string; lectura: Lectura | null; parecidos?: { id: number; fecha: string; descripcion: string; cuenta: string }[] }

const cuando = (iso: string) => new Date(iso).toLocaleString("es-CO", { timeZone: "America/Bogota", day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
const dia = (iso: string) => new Date(iso).toLocaleDateString("en-CA", { timeZone: "America/Bogota" });
const diaCorto = (f: string) => new Date(f + "T12:00:00").toLocaleDateString("es-CO", { day: "numeric", month: "short" });
const esFoto = (m: Mensaje) => m.archivo && m.mime !== "application/pdf" && m.mime !== "image/heic";
const url = (m: Mensaje) => `/api/comprobantes/${encodeURIComponent(m.archivo)}`;

const esCierre = (m: Mensaje) => m.lectura?.clase === "cierre_dia" && !!m.lectura.cierre;
const nombreClase: Record<string, string> = { cierre_dia: "Cierre del turno", ingreso: "Entró plata", traslado: "Traslado" };

function titulo(m: Mensaje) {
  const l = m.lectura;
  if (esCierre(m)) return `Cierre del turno, ${diaCorto(l!.fecha || dia(m.enviado))}`;
  if (l?.concepto || l?.destinatario) return [l.concepto, l.destinatario].filter(Boolean).join(", ");
  return m.texto || ({ foto: "Foto", documento: "Documento", audio: "Nota de voz", video: "Video" } as Record<string, string>)[m.tipo] || "Mensaje";
}

const fila = (m: Mensaje, valor: Node | string) => h("button", { class: "row", onclick: () => abrirMensaje(m) },
  esFoto(m) ? h("img", { class: "mini", src: url(m), alt: "", loading: "lazy" }) : tile(m.tipo === "texto" ? "list" : "receipt", "sky"),
  h("div", { class: "txt" }, h("div", { class: "t" }, titulo(m)),
    h("div", { class: "s" }, m.parecidos?.length ? "Puede que ya esté registrado" : `${m.autor}, ${cuando(m.enviado)}`)),
  valor);

/** Parte de Conciliar con los gastos que llegaron por el grupo. */
export async function seccionGrupo(): Promise<{ nodo: HTMLElement | string; pendientes: number }> {
  const r = await api<{ instalado: boolean; pendientes: Mensaje[]; revisados: Mensaje[] }>("GET", "/api/whatsapp/mensajes");
  if (!r.instalado && !r.pendientes.length && !r.revisados.length) return { nodo: "", pendientes: 0 };
  const estados: Record<string, string> = { contexto: "Sin plata", descartado: "Descartado", registrado: "Registrado" };
  const nodo = h("div", {},
    h("h2", { class: "sec" }, "Grupos de WhatsApp", h("small", {}, r.pendientes.length ? `${r.pendientes.length} por revisar` : "")),
    h("div", { class: "group" }, r.pendientes.length
      ? r.pendientes.map((m) => fila(m, h("div", { class: "v" }, m.lectura?.monto ? pesos(m.lectura.monto) : h("small", {}, nombreClase[m.lectura?.clase ?? ""] && !m.lectura?.monto ? "Por abrir" : "Sin valor"))))
      : empty("check", "mint", "Nada por revisar", "Los gastos y los cierres que reporten en los grupos aparecen aquí.")),
    h("p", { class: "foot" }, "Ninguno entra a las cuentas hasta que lo registres."),
    r.revisados.length ? h("button", { class: "pill sm", style: "margin:8px 4px 0", onclick: () => {
      sheet("Mensajes ya vistos", h("div", { class: "stack-gap" },
        h("p", { class: "foot" }, "Los que no hablaban de plata, los descartados y los registrados. Si alguno sí era un gasto, ábrelo y devuélvelo a la lista."),
        h("div", { class: "group" }, r.revisados.map((m) => fila(m, h("div", { class: "v" }, h("small", {}, estados[m.estado] ?? "")))))));
    } }, "Ver mensajes ya vistos") : "");
  return { nodo, pendientes: r.pendientes.length };
}

function abrirMensaje(m: Mensaje) {
  const l = m.lectura;
  let close = () => {};
  const resolver = async (body: any, msg: string) => {
    try { await api("POST", `/api/whatsapp/mensajes/${m.id}`, body); toast(msg); close(); document.querySelectorAll(".scrim").forEach((s) => s.remove()); refrescar(); }
    catch (e: any) { toast(e.message, true); }
  };
  const pendiente = m.estado === "pendiente";
  const leido: [string, string][] = l ? ([["Valor", l.monto ? pesos(l.monto) : ""], ["Fecha del pago", l.fecha ? diaCorto(l.fecha) : ""],
    ["Salió de", ({ bancolombia: "Bancolombia", bold: "Bold", nequi: "Nequi", efectivo: "Efectivo" } as Record<string, string>)[l.origen] ?? ""], ["A quién", l.destinatario], ["Qué fue", l.concepto], ["Tipo", nombreClase[l.clase] ?? ""],
    ...(esCierre(m) ? ([["Efectivo", "efectivo"], ["Bancolombia", "bancolombia"], ["Datáfono Bold", "bold"], ["Canjes", "canjes"], ["Queda en caja", "caja"]] as [string, keyof Cierre][])
      .map(([k, c]) => [k, l.cierre![c] < 0 ? "No lo dice" : pesos(l.cierre![c])]) : [])] as [string, string][]).filter(([, v]) => v) : [];
  close = sheet(l?.monto ? pesos(l.monto) : titulo(m), h("div", { class: "stack-gap" },
    h("figure", { class: "globo" },
      esFoto(m) ? h("a", { href: url(m), target: "_blank", rel: "noopener" }, h("img", { src: url(m), alt: "Foto enviada al grupo" }))
        : m.archivo ? h("a", { href: url(m), target: "_blank", rel: "noopener" }, "Abrir documento") : "",
      m.texto ? h("p", {}, m.texto) : "",
      !m.archivo && m.tipo !== "texto" ? h("p", {}, m.tipo === "audio" ? "Es una nota de voz: escúchala en el celular." : "No se pudo bajar el archivo: míralo en el celular.") : "",
      h("figcaption", {}, `${m.autor}, ${cuando(m.enviado)}, ${m.grupo}`)),
    leido.length ? h("div", {}, h("h2", { class: "sec" }, "Lo que se leyó"),
      h("div", { class: "group" }, leido.map(([k, v]) => h("div", { class: "field" }, h("span", { class: "l" }, k), h("span", { class: "dato" }, v))))) : "",
    pendiente && !l && m.tipo !== "audio" && state.cat!.lectura ? h("p", { class: "foot" }, "Todavía no se ha leído. Puedes registrarlo a mano.") : "",
    m.estado === "registrando" ? h("p", { class: "foot neg" }, "El registro quedó a medias. Mira en Movimientos si alcanzó a entrar antes de devolverlo a la lista.") : "",
    (pendiente || m.estado === "registrando") && m.parecidos?.length ? h("div", {}, h("h2", { class: "sec" }, "¿Es uno de estos?"),
      h("div", { class: "group" }, m.parecidos.map((p) => h("button", { class: "row", onclick: () => resolver({ accion: "ya_registrado", movimiento_id: p.id }, "Marcado como ya registrado") },
        tile("check", "mint"), h("div", { class: "txt" }, h("div", { class: "t" }, p.descripcion || "Movimiento"), h("div", { class: "s" }, `${p.cuenta}, ${diaCorto(p.fecha)}`)), h("span", { class: "si" }, "Es este")))),
      h("p", { class: "foot" }, "Tienen el mismo valor y una fecha cercana. Marcarlo no cambia el movimiento.")) : "",
    pendiente && esCierre(m) ? h("button", { class: "pill primary big", onclick: () => { close(); cerrarDesdeMensaje({ whatsapp: m.id, fecha: l!.fecha || dia(m.enviado), ...l!.cierre! }); } }, "Revisar y cerrar ese día") : "",
    pendiente && l && (l.clase === "ingreso" || l.clase === "traslado") ? h("p", { class: "foot" }, l.clase === "ingreso"
      ? "Es plata que entró, no un gasto. Si es una venta, ya va dentro del cierre de ese día: descarta el mensaje."
      : "Es plata que pasó de una cuenta a otra, no un gasto. Regístralo como traslado y descarta el mensaje.") : "",
    pendiente && !esCierre(m) ? h("button", { class: l && nombreClase[l.clase] ? "pill big" : "pill primary big", onclick: () => { close(); abrirRegistro({
      whatsapp: m.id, monto: l?.monto ?? 0, origen: l?.origen ?? "", descripcion: [l?.destinatario, l?.concepto].filter(Boolean).join(", ") || m.texto,
      fecha: l?.fecha || dia(m.enviado), foto: m.archivo ? url(m) : "", imagen: !!esFoto(m), deQuien: m.autor,
    }); } }, l && nombreClase[l.clase] ? "Sí es un gasto: registrarlo" : "Registrar este gasto") : "",
    pendiente ? h("button", { class: "pill big", onclick: () => resolver({ accion: "descartar" }, "Mensaje descartado") }, "Descartar")
      : m.estado === "registrado" ? h("p", { class: "foot" }, "Si anulaste el movimiento y quieres registrarlo de nuevo, devuélvelo a la lista.") : "",
    !pendiente ? h("button", { class: "pill big", onclick: () => resolver({ accion: "reabrir" }, "Devuelto a la lista") }, "Devolver a la lista") : ""));
}

// ---------- Ajustes: conexión ----------

interface Estado { estado: string; numero: string | null; error: string | null; qr: string | null; grupos: { jid: string; nombre: string; activo: boolean }[] }

export function seccionWhatsApp() {
  const caja = h("div", {}, h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, "Consultando…"))));
  const pintar = (e: Estado) => {
    const activos = e.grupos.filter((g) => g.activo);
    const listo = e.estado === "conectado";
    const filas: Node[] = [h("button", { class: "row", onclick: () => (listo ? opciones(e, pintar) : vincular(pintar)) },
      tile(listo ? "check" : "camera", listo ? "mint" : "sky"),
      h("div", { class: "txt" }, h("div", { class: "t" }, listo ? "Celular conectado" : e.numero || activos.length ? "Volver a conectar" : "Conectar un celular"),
        h("div", { class: "s" }, listo ? (e.numero ? `+${e.numero}` : "") : e.error || "Se escanea un código, como WhatsApp Web")), icon("right"))];
    if (listo) filas.push(h("button", { class: "row", onclick: () => elegirGrupos(e, pintar) }, tile("list", activos.length ? "mint" : "butter"),
      h("div", { class: "txt" }, h("div", { class: "t" }, activos.length ? activos.map((g) => g.nombre).join(", ") : "Elige el grupo"),
        h("div", { class: "s" }, activos.length ? "Lo que se lee" : "Hasta que lo elijas no se lee nada")), icon("right")));
    caja.replaceChildren(h("div", { class: "group" }, filas),
      h("p", { class: "foot" }, "Solo lee los grupos que elijas. No responde, no envía y no marca mensajes como leídos."));
  };
  api<Estado>("GET", "/api/whatsapp/estado").then(pintar).catch((e: any) => caja.replaceChildren(h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, e.message)))));
  return caja;
}

function vincular(alTerminar: (e: Estado) => void) {
  const qr = h("div", { class: "qr", "aria-live": "polite" }, "Preparando el código…");
  let vivo = true;
  const close = sheet("Conectar un celular", h("div", { class: "stack-gap" },
    qr,
    h("ol", { class: "pasos-qr" }, h("li", {}, "En el celular abre WhatsApp."), h("li", {}, "Entra a Ajustes, Dispositivos vinculados."), h("li", {}, "Toca Vincular un dispositivo y apunta a este código.")),
    h("p", { class: "foot" }, "Esta conexión no es la oficial de WhatsApp. Solo va a leer, pero WhatsApp podría cerrarla o suspender el número.")), () => { vivo = false; });
  const pintar = (e: Estado) => {
    if (e.estado === "conectado") { vivo = false; close(); toast("Celular conectado"); alTerminar(e); elegirGrupos(e, alTerminar); return; }
    if (e.qr) qr.replaceChildren(h("img", { src: e.qr, alt: "Código para vincular el celular", width: 260, height: 260 }));
    else if (e.error && e.estado !== "conectando") qr.replaceChildren(h("p", {}, e.error), h("button", { class: "pill sm", onclick: iniciar }, "Pedir otro código"));
    else qr.replaceChildren("Preparando el código…");
  };
  const iniciar = async () => { try { pintar(await api<Estado>("POST", "/api/whatsapp/conectar")); } catch (e: any) { qr.replaceChildren(e.message); } };
  void (async () => {
    await iniciar();
    while (vivo) {
      await new Promise((r) => setTimeout(r, 2000));
      if (!vivo) return;
      try { const e = await api<Estado>("GET", "/api/whatsapp/estado"); if (vivo) pintar(e); } catch { /* se intenta otra vez */ }
    }
  })();
}

async function elegirGrupos(e: Estado, alTerminar: (e: Estado) => void) {
  try { e = await api<Estado>("POST", "/api/whatsapp/grupos/actualizar"); } catch { /* se usa la lista que ya había */ }
  const marcas = e.grupos.map((g) => ({ g, sw: h("input", { type: "checkbox", class: "toggle", id: `g-${g.jid}`, role: "switch", checked: g.activo }) }));
  const close = sheet("Grupos que se leen", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, "Elige los grupos donde reportan gastos y cierres. Los demás chats no se guardan. Se lee desde este momento en adelante."),
    h("div", { class: "group" }, marcas.length ? marcas.map(({ g, sw }) => h("div", { class: "field" }, h("label", { for: `g-${g.jid}` }, g.nombre), sw))
      : empty("list", "sky", "Todavía no hay grupos", "Espera un minuto y vuelve a abrir esta lista.")),
    h("button", { class: "pill primary big", onclick: async () => {
      try { alTerminar(await api<Estado>("PUT", "/api/whatsapp/grupos", { jids: marcas.filter((m) => m.sw.checked).map((m) => m.g.jid) })); toast("Grupos guardados"); close(); }
      catch (err: any) { toast(err.message, true); }
    } }, "Guardar grupos")));
}

function opciones(_e: Estado, alTerminar: (e: Estado) => void) {
  const close = sheet("Celular conectado", h("div", { class: "stack-gap" },
    h("p", { class: "foot" }, "Al desconectarlo se deja de leer el grupo. Lo que ya llegó a Conciliar se conserva."),
    h("button", { class: "pill big", onclick: async () => {
      try { alTerminar(await api<Estado>("POST", "/api/whatsapp/desvincular")); toast("Celular desconectado"); close(); }
      catch (err: any) { toast(err.message, true); }
    } }, "Desconectar el celular")));
}

export function seccionCorreo() {
  const caja = h("div", {});
  const pintar = (c: any) => {
    const clave = h("input", { id: "co-c", type: "password", autocomplete: "off", placeholder: "Contraseña del buzón" });
    const para = h("input", { id: "co-p", inputmode: "email", autocapitalize: "none", placeholder: "correo@ejemplo.com", value: c.destinatarios });
    const sw = h("input", { type: "checkbox", class: "toggle", id: "co-a", role: "switch", checked: c.aviso });
    const con = async (b: HTMLButtonElement, f: () => Promise<void>) => { b.disabled = true; try { await f(); } catch (e: any) { toast(e.message, true); } finally { b.disabled = false; } };
    if (!c.conectado) {
      const b = h("button", { class: "pill sm", style: "margin:8px 4px 0", onclick: () => con(b, async () => { const n = await api("PUT", "/api/correo", { clave: clave.value }); toast("Correo conectado"); pintar(n); }) }, "Conectar correo");
      caja.replaceChildren(h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, "Buzón"), h("span", { class: "dato" }, c.buzon)),
        h("div", { class: "field" }, h("label", { for: "co-c" }, "Contraseña"), clave)), b,
        h("p", { class: "foot" }, "Es la contraseña de ese buzón en Hostinger. Se guarda cifrada y no se vuelve a mostrar."));
      return;
    }
    const g = h("button", { class: "pill sm", onclick: () => con(g, async () => { pintar(await api("PUT", "/api/correo/aviso", { aviso: sw.checked, destinatarios: para.value })); toast("Aviso guardado"); }) }, "Guardar aviso");
    const p = h("button", { class: "pill sm", onclick: () => con(p, async () => { await api("POST", "/api/correo/prueba", { para: para.value }); toast("Correo de prueba enviado"); }) }, "Enviar prueba");
    const d = h("button", { class: "pill sm", onclick: () => con(d, async () => { pintar(await api("DELETE", "/api/correo")); toast("Correo desconectado"); }) }, "Desconectar");
    caja.replaceChildren(h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, "Conectado"), h("span", { class: "dato" }, c.buzon)),
      h("div", { class: "field" }, h("label", { for: "co-a" }, "Aviso diario a las 7 p. m."), sw),
      h("div", { class: "field" }, h("label", { for: "co-p" }, "Llega a"), para)),
      h("div", { class: "botonera" }, g, p, d),
      h("p", { class: "foot" }, "Avisa solo si quedan gastos del grupo por revisar. No lleva valores ni nombres. Para varios correos, sepáralos con coma."));
  };
  api("GET", "/api/correo").then(pintar).catch((e: any) => toast(e.message, true));
  return caja;
}
