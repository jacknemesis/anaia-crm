// Agenda: el mes a la vista y, debajo, el día elegido. Junta las citas que se
// escriben aquí con las del calendario de Google, que solo se lee.
import { h, api, tile, toast, sheet, seg, selectorMes, moverMes, fechaLarga, plural, conCuentaGoogle } from "./lib";
import { icon } from "./icons";
import { state, esSocia, refrescar } from "./state";

interface Cita { id: number; inicio: string; minutos: number; clienta: string; servicio: string; telefono: string; nota: string; estado: string; creo: string }
interface Evento { inicio: string; fin: string; todo_el_dia: boolean; titulo: string }
export interface Google { conectado: boolean; error: string; leido?: string }

let dia = "", mes = "", giro = 0;
const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const sumar = (f: string, n: number) => { const d = new Date(f + "T12:00:00"); d.setDate(d.getDate() + n); return iso(d); };
export const horaDe = (f: string) => new Date(f).toLocaleTimeString("es-CO", { hour: "numeric", minute: "2-digit" }).replace(/\s/g, "\u00a0");
const estados: Record<string, string> = { agendada: "Agendada", atendida: "Atendida", no_vino: "No vino", cancelada: "Cancelada" };

export async function vistaAgenda(root: HTMLElement) {
  const hoy = state.cat!.hoy;
  const pedido = location.hash.split("/")[2] ?? "";
  if (/^\d{4}-\d\d-\d\d$/.test(pedido)) { dia = pedido; mes = dia.slice(0, 7); history.replaceState(null, "", "#/agenda"); }
  if (!dia) { dia = hoy; mes = hoy.slice(0, 7); }
  const primero = `${mes}-01`;
  const desde = sumar(primero, -((new Date(primero + "T12:00:00").getDay() + 6) % 7));
  const r = await api<{ citas: Cita[]; eventos: Evento[]; google: Google }>("GET", `/api/agenda?desde=${desde}&hasta=${sumar(desde, 42)}`);

  const irMes = (m: string) => {
    giro = m > mes ? 1 : -1;
    mes = m;
    dia = m === hoy.slice(0, 7) ? hoy : `${m}-01`;
    refrescar();
  };
  const delDia = (f: string) => r.eventos.filter((e) => e.todo_el_dia ? e.inicio.slice(0, 10) <= f && f < e.fin.slice(0, 10) : e.inicio.slice(0, 10) === f);

  const lista = h("section", { class: "dia-agenda", "aria-live": "polite" });
  const pintarDia = (animar: boolean) => {
    const citas = r.citas.filter((c) => c.inicio.startsWith(dia)), eventos = delDia(dia);
    const todo = [...eventos.map((e) => ({ o: e.todo_el_dia ? "" : e.inicio, n: filaEvento(e) })), ...citas.map((c) => ({ o: c.inicio, n: filaCita(c) }))].sort((a, b) => a.o.localeCompare(b.o));
    const vivas = citas.filter((c) => c.estado !== "cancelada").length + eventos.length;
    lista.replaceChildren(
      h("h2", { class: "sec" }, h("span", {}, dia === hoy ? "Hoy" : fechaLarga(dia), h("small", { class: "cuantas" }, vivas ? plural(vivas, "cita", "citas") : "")),
        h("button", { class: "pill primary sm", onclick: () => abrirCita() }, icon("plus"), "Nueva cita")),
      h("div", { class: "eventos" + (animar ? " entra" : "") }, todo.length ? todo.map((x) => x.n) : h("p", { class: "libre" }, "Sin citas este día.")));
  };

  const dias = Array.from({ length: 42 }, (_, i) => sumar(desde, i));
  // La última fila sobra cuando es toda del mes siguiente.
  const semanas = dias[35].slice(0, 7) === mes ? 42 : dias[28].slice(0, 7) === mes ? 35 : 28;
  const botones = dias.slice(0, semanas).map((f) => {
    const n = r.citas.filter((c) => c.inicio.startsWith(f) && c.estado !== "cancelada").length, g = delDia(f).length;
    const puntos = [...Array(Math.min(n, 3)).fill("rose"), ...Array(Math.min(g, 3)).fill("sky")].slice(0, 4);
    const b = h("button", { class: [f.slice(0, 7) === mes ? "" : "fuera", f === hoy ? "hoy" : ""].join(" "), "aria-label": `${fechaLarga(f)}, ${n + g ? plural(n + g, "cita", "citas") : "sin citas"}`, "aria-pressed": String(f === dia), onclick: () => {
      if (f.slice(0, 7) !== mes) { irMes(f.slice(0, 7)); dia = f; return; }
      dia = f;
      botones.forEach((x) => x.setAttribute("aria-pressed", String(x === b)));
      pintarDia(true);
    } }, String(Number(f.slice(8))), h("span", {}, puntos.map((c) => h("i", { class: c }))));
    return b;
  });
  const rejilla = h("div", { class: "rejilla" + (giro ? " gira" : ""), style: `--dir:${giro}` }, botones);
  giro = 0;
  let x0 = 0;
  rejilla.addEventListener("touchstart", (e) => { x0 = e.touches[0].clientX; }, { passive: true });
  rejilla.addEventListener("touchend", (e) => { const d = e.changedTouches[0].clientX - x0; if (Math.abs(d) > 60) irMes(moverMes(mes, d < 0 ? 1 : -1)); });

  pintarDia(false);
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Agenda")), selectorMes(mes, irMes)),
    h("div", { class: "agenda" },
      h("div", {}, h("section", { class: "calendario", "aria-label": "Mes" }, h("div", { class: "semana", "aria-hidden": "true" }, ["L", "M", "X", "J", "V", "S", "D"].map((d) => h("span", {}, d))), rejilla),
        filaGoogle(r.google)),
      lista));
}

function filaGoogle(g: Google) {
  if (!esSocia()) return "";
  if (g.conectado && !g.error) return h("p", { class: "foot leyenda" }, h("i", { class: "rose" }), "Citas de aquí", h("i", { class: "sky" }), "Google Calendar");
  return h("div", { class: "group", style: "margin-top:12px" }, h("button", { class: "row", onclick: () => (location.hash = "#/ajustes/calendario") }, tile("google", g.error ? "peach" : "sky"),
    h("div", { class: "txt" }, h("div", { class: "t" }, g.error ? "Google Calendar no se actualiza" : "Conectar Google Calendar"), h("div", { class: "s" }, g.error || "Para ver sus citas aquí mismo")), icon("right")));
}

const duracion = (m: number) => [m >= 60 ? `${Math.floor(m / 60)} h` : "", m % 60 ? `${m % 60} min` : ""].filter(Boolean).join(" ");

function filaCita(c: Cita) {
  return h("button", { class: `evento rose ${c.estado}`, onclick: () => abrirCita(c) },
    h("span", { class: "h" }, horaDe(c.inicio)), h("span", { class: "txt" }, h("b", {}, c.clienta), h("small", {}, [c.servicio, duracion(c.minutos)].filter(Boolean).join(", "))),
    c.estado !== "agendada" ? h("span", { class: "chip" + (c.estado === "atendida" ? " mint" : "") }, estados[c.estado]) : "");
}
function filaEvento(e: Evento) {
  return h("div", { class: "evento sky" }, h("span", { class: "h" }, e.todo_el_dia ? "Todo el día" : horaDe(e.inicio)),
    h("span", { class: "txt" }, h("b", {}, e.titulo || "Sin título"), h("small", {}, e.todo_el_dia ? "Google Calendar" : ["Google Calendar", duracion(Math.round((+new Date(e.fin) - +new Date(e.inicio)) / 60000))].filter(Boolean).join(", "))));
}

function abrirCita(c?: Cita) {
  const ahora = new Date();
  const sugerida = `${String(Math.min(ahora.getHours() + 1, 23)).padStart(2, "0")}:00`;
  let minutos = String(c?.minutos ?? 60), estado = c?.estado ?? "agendada";
  const clienta = h("input", { id: "ci-c", maxlength: 120, autocomplete: "off", placeholder: "Nombre", value: c?.clienta ?? "" });
  const servicio = h("input", { id: "ci-s", maxlength: 160, placeholder: "Opcional", value: c?.servicio ?? "" });
  const fecha = h("input", { id: "ci-f", type: "date", value: c?.inicio.slice(0, 10) ?? dia });
  const hora = h("input", { id: "ci-h", type: "time", step: 300, value: c?.inicio.slice(11) ?? (dia === state.cat!.hoy ? sugerida : "09:00") });
  const tel = h("input", { id: "ci-t", inputmode: "tel", maxlength: 30, autocomplete: "off", placeholder: "Opcional", value: c?.telefono ?? "" });
  const nota = h("textarea", { id: "ci-n", maxlength: 500, placeholder: "Opcional" });
  nota.value = c?.nota ?? "";
  const guardar = h("button", { class: "pill primary big", type: "submit" }, c ? "Guardar cambios" : "Agendar cita");
  const duraciones: [string, string][] = [["30", "30 min"], ["60", "1 h"], ["90", "1 h 30"], ["120", "2 h"], ["180", "3 h"]];
  if (!duraciones.some(([m]) => m === minutos)) duraciones.push([minutos, `${minutos} min`]);
  const campo = (id: string, t: string, i: Node) => h("div", { class: "field" }, h("label", { for: id }, t), i);
  const close = sheet(c ? "Cita" : "Nueva cita", h("form", { class: "stack-gap", novalidate: true, onsubmit: async (e: Event) => {
    e.preventDefault();
    if (!clienta.value.trim()) { toast("Escribe el nombre de la clienta.", true); return clienta.focus(); }
    if (!fecha.value || !hora.value) return toast("Elige el día y la hora.", true);
    guardar.disabled = true;
    try {
      await api(c ? "PUT" : "POST", `/api/agenda/citas${c ? `/${c.id}` : ""}`, { inicio: `${fecha.value}T${hora.value}`, minutos: Number(minutos), clienta: clienta.value, servicio: servicio.value, telefono: tel.value, nota: nota.value, estado });
      toast(c ? "Cita guardada" : "Cita agendada");
      dia = fecha.value; mes = dia.slice(0, 7);
      close();
      refrescar();
    } catch (err: any) { toast(err.message, true); guardar.disabled = false; }
  } },
    c ? seg(Object.entries(estados), estado, (v) => { estado = v; }, "Estado de la cita") : "",
    h("div", { class: "group" }, campo("ci-c", "Clienta", clienta), campo("ci-s", "Servicio", servicio)),
    h("div", { class: "group" }, campo("ci-f", "Día", fecha), campo("ci-h", "Hora", hora)),
    seg(duraciones, minutos, (v) => { minutos = v; }, "Cuánto dura"),
    h("div", { class: "group" }, campo("ci-t", "Celular", tel), h("div", { class: "field stack" }, h("label", { for: "ci-n" }, "Nota"), nota)),
    guardar,
    c ? h("p", { class: "foot" }, `La agendó ${c.creo}.`) : ""));
}

// ---------- Ajustes: conexión ----------

/** Fresha escribe sus citas en el mismo Google Calendar que lee la Agenda. */
function traerFresha() {
  return h("div", {},
    h("h2", { class: "sec" }, "Las citas de Fresha"),
    h("p", { class: "foot" }, "En Fresha abre tu perfil, Espacios de trabajo, Gestionar, Calendarios vinculados y vincula la cuenta de Google del spa. Elige solo exportar: con la opción de dos vías, lo que haya en Google bloquearía horas en Fresha."),
    h("p", { class: "foot" }, "Fresha puede tardar unos 15 minutos en pasar una cita a Google. Usa el mismo calendario de Google en los dos lados."));
}

export function seccionCalendario(g: Google | null) {
  const caja = h("div", {});
  const formulario = () => {
    const enlace = h("input", { id: "gc-e", type: "password", autocomplete: "off", placeholder: "https://calendar.google.com/…" });
    const ok = h("button", { class: "pill primary guardar", onclick: async () => {
      ok.disabled = true; ok.textContent = "Leyendo el calendario…";
      try { await api("PUT", "/api/agenda/google", { enlace: enlace.value }); toast("Google Calendar conectado"); refrescar(); }
      catch (e: any) { toast(e.message, true); ok.disabled = false; ok.textContent = "Conectar calendario"; }
    } }, "Conectar calendario");
    caja.replaceChildren(
      h("h2", { class: "sec" }, "1. Copia el enlace en Google"),
      h("p", { class: "foot" }, "Hazlo en un computador. Elige la cuenta del spa, toca el calendario en la lista de la izquierda y baja hasta «Dirección secreta en formato iCal». Cópiala: termina en basic.ics."),
      h("div", { class: "botonera" }, h("a", { class: "pill sm", href: conCuentaGoogle("https://calendar.google.com/calendar/r/settings"), target: "_blank", rel: "noopener" }, "Abrir Google Calendar")),
      h("h2", { class: "sec" }, "2. Pégalo aquí"),
      h("div", { class: "group" }, h("div", { class: "field" }, h("label", { for: "gc-e" }, "Enlace secreto"), enlace)), ok,
      traerFresha(),
      h("p", { class: "foot" }, "Las citas de Google aparecen en la Agenda. Lo que agendes aquí no se escribe en Google. Quien tenga ese enlace puede ver el calendario: se guarda cifrado y no se vuelve a mostrar."));
  };
  if (!g?.conectado) { formulario(); return caja; }
  const quitar = h("button", { class: "pill sm riesgo", onclick: async () => {
    quitar.disabled = true;
    try { await api("DELETE", "/api/agenda/google"); toast("Google Calendar desconectado"); refrescar(); }
    catch (e: any) { toast(e.message, true); quitar.disabled = false; }
  } }, "Desconectar");
  caja.replaceChildren(
    g.error ? h("div", { class: "lock", style: "margin-bottom:14px" }, icon("alert"), g.error) : "",
    h("div", { class: "group" }, h("div", { class: "field" }, h("span", { class: "l" }, "Última lectura"), h("span", { class: "dato" }, g.leido ? new Date(g.leido).toLocaleString("es-CO", { timeZone: "America/Bogota", day: "numeric", month: "short", hour: "numeric", minute: "2-digit" }) : "Todavía no"))),
    h("div", { class: "botonera" }, h("button", { class: "pill sm", onclick: formulario }, "Cambiar enlace"), quitar),
    traerFresha(),
    h("p", { class: "foot" }, "Se lee cada diez minutos. Lo que agendes aquí no se escribe en Google."));
  return caja;
}
