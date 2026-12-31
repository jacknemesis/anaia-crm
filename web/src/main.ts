// Arranque: inicio de sesión con PIN, estructura (barra lateral / pestañas) y rutas.
import { h, api, sheet, tile, toast, pinNuevo } from "./lib";
import { icon } from "./icons";
import { state, cargarCatalogo, Usuario } from "./state";
import { abrirRegistro } from "./registrar";
import { vistaInicio } from "./inicio";
import { vistaMovimientos } from "./movimientos";
import { vistaDia } from "./dia";
import { vistaRevisar } from "./revisar";
import { vistaCierre } from "./cierre";
import { vistaBolsillos, vistaAjustes } from "./ajustes";

// Tres espacios, como los tres grupos de WhatsApp que reemplazan:
// Día (Administrativo), Contabilidad (la matriz) y Utilidades (solo socias).
type Espacio = "Día" | "Contabilidad" | "Utilidades";
type Ruta = { id: string; nombre: string; ico: string; color: string; vista: (el: HTMLElement) => Promise<void>; roles: string[]; espacio: Espacio };
const rutas: Ruta[] = [
  { id: "dia", nombre: "Cierre del día", ico: "cash", color: "mint", vista: vistaDia, roles: ["socia", "staff", "turno"], espacio: "Día" },
  { id: "inicio", nombre: "Inicio", ico: "home", color: "peach", vista: vistaInicio, roles: ["socia"], espacio: "Contabilidad" },
  { id: "movimientos", nombre: "Movimientos", ico: "list", color: "sky", vista: vistaMovimientos, roles: ["socia"], espacio: "Contabilidad" },
  { id: "revisar", nombre: "Por revisar", ico: "bank", color: "sky", vista: vistaRevisar, roles: ["socia"], espacio: "Contabilidad" },
  { id: "bolsillos", nombre: "Bolsillos", ico: "pocket", color: "lav", vista: vistaBolsillos, roles: ["socia"], espacio: "Utilidades" },
  { id: "cierre", nombre: "Cierre del mes", ico: "lock", color: "butter", vista: vistaCierre, roles: ["socia"], espacio: "Utilidades" },
  { id: "ajustes", nombre: "Ajustes", ico: "gear", color: "rose", vista: vistaAjustes, roles: ["socia"], espacio: "Utilidades" },
];

const root = document.getElementById("root")!;
let main: HTMLElement;

const visibles = () => rutas.filter((r) => r.roles.includes(state.user!.rol));
const rutaActual = () => {
  const id = location.hash.replace("#/", "") || (state.user!.rol === "socia" ? "inicio" : "dia");
  return visibles().find((r) => r.id === id) ?? visibles()[0];
};

async function salir() {
  await api("POST", "/api/logout").catch(() => {});
  state.user = null;
  state.cat = null;
  login();
}

// ---------- inicio de sesión ----------

async function login() {
  let personas: { id: number; nombre: string }[] = [];
  let requierePIN = true;
  try {
    const r = await api<{ requiere_pin: boolean; usuarios: { id: number; nombre: string }[] }>("GET", "/api/usuarios/login");
    personas = r.usuarios;
    requierePIN = r.requiere_pin;
  } catch (e: any) { toast(e.message, true); }
  const colores = ["rose", "lav", "sky", "mint", "butter", "peach"];
  const card = h("div", { class: "card" });

  const entrar = async (p: { id: number }, pin = "") => {
    state.user = await api<Usuario>("POST", "/api/login", { usuario_id: p.id, pin });
    arrancar();
  };

  const elegir = () => card.replaceChildren(
    h("img", { class: "mark", src: "/logo.svg", alt: "Anaia Spa", width: 150, height: 90 }),
    h("div", { class: "rule", "aria-hidden": "true" }),
    h("h1", {}, personas.length ? "¿Quién registra hoy?" : "Todavía no hay usuarios"),
    h("p", {}, personas.length ? "Toca tu nombre para entrar" : "Define ANAIA_PIN_INICIAL al arrancar el servidor."),
    h("div", { class: "people" }, personas.map((p, i) => h("button", { class: "person", onclick: async () => {
      if (requierePIN) return pin(p);
      try { await entrar(p); } catch (e: any) { toast(e.message, true); }
    } }, h("span", { class: `avatar ${colores[i % colores.length]}` }, p.nombre[0]), p.nombre))));

  // Teclado de PIN: de 6 a 8 dígitos. No envía solo; se entra con el botón o Enter.
  const pin = (p: { id: number; nombre: string }) => {
    let valor = "", visible = false;
    const ver = h("button", { type: "button", class: "ghost ver-pin", onclick: () => { visible = !visible; pintar(); } }, "Ver");
    const dots = h("div", { class: "dots", "aria-label": "PIN", "aria-live": "polite" });
    const ok = h("button", { type: "button", class: "pill primary", style: "margin:0 auto 18px;display:flex;min-width:160px", disabled: true, onclick: () => enviar() }, "Entrar");
    const pintar = () => {
      dots.replaceChildren(...Array.from({ length: Math.max(6, valor.length) }, (_, i) => h("i", { class: i < valor.length ? (visible ? "num" : "on") : "" }, visible ? valor[i] ?? "" : "")));
      ver.textContent = visible ? "Ocultar" : "Ver números";
      ok.disabled = valor.length < 6;
    };
    const salir = () => { document.removeEventListener("keydown", teclado); elegir(); };
    const enviar = async () => {
      if (valor.length < 6) return;
      ok.disabled = true;
      try {
        await entrar(p, valor);
        document.removeEventListener("keydown", teclado);
      } catch (e: any) {
        valor = "";
        pintar();
        dots.classList.remove("shake");
        void dots.offsetWidth;
        dots.classList.add("shake");
        toast(e.message, true);
      }
    };
    const tecla = (d: string) => { if (valor.length < 8) { valor += d; pintar(); } };
    const borrar = () => { valor = valor.slice(0, -1); pintar(); };
    const teclado = (e: KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") e.preventDefault(); // que no repita el último número tocado
      if (/^\d$/.test(e.key)) tecla(e.key);
      else if (e.key === "Backspace") borrar();
      else if (e.key === "Enter") enviar();
      else if (e.key === "Escape") salir();
    };
    document.addEventListener("keydown", teclado);
    const b = (d: string) => h("button", { type: "button", onclick: () => tecla(d), "aria-label": d }, d);
    card.replaceChildren(
      h("span", { class: `avatar ${colores[personas.indexOf(p) % colores.length]}`, style: "margin:0 auto 12px;width:64px;height:64px;font-size:26px" }, p.nombre[0]),
      h("h1", {}, p.nombre),
      h("p", { style: "margin-bottom:0" }, "Escribe tu PIN, de 6 a 8 números"),
      dots,
      ver,
      ok,
      h("div", { class: "pad" }, ["1", "2", "3", "4", "5", "6", "7", "8", "9"].map(b),
        h("button", { type: "button", class: "ghost", onclick: salir }, "Volver"),
        b("0"),
        h("button", { type: "button", class: "ghost", onclick: borrar, "aria-label": "Borrar" }, "Borrar")));
    pintar();
  };
  elegir();
  root.replaceChildren(h("main", { class: "login" }, card));
}

/** Enlace de un solo uso para poner el PIN: #/nuevo-pin/<código>. */
async function ponerPIN(codigo: string) {
  const card = h("div", { class: "card" });
  root.replaceChildren(h("main", { class: "login" }, card));
  const volver = () => { history.replaceState(null, "", "/"); login(); };
  let nombre = "";
  try { nombre = (await api("POST", "/api/enlace-pin", { codigo })).nombre; }
  catch (e: any) { toast(e.message, true); return volver(); }
  const pin = pinNuevo();
  const ok = h("button", { class: "pill primary big", type: "submit" }, "Guardar PIN");
  card.replaceChildren(h("h1", {}, `Nuevo PIN de ${nombre}`), h("form", { class: "stack-gap", onsubmit: async (e: Event) => {
    e.preventDefault();
    try { const p = pin.leer(); ok.disabled = true; await api("POST", "/api/enlace-pin", { codigo, pin: p }); toast("PIN guardado. Entra con él."); volver(); }
    catch (err: any) { ok.disabled = false; toast(err.message, true); }
  } }, h("div", { class: "group" }, pin.campos), ok));
}

// ---------- estructura ----------

function shell() {
  const u = state.user!;
  const actual = rutaActual();
  main = h("main", { class: "main", id: "contenido" });
  const side = h("aside", { class: "side" },
    h("div", { class: "brand" }, h("img", { src: "/logo.svg", alt: "Anaia Spa", width: 108, height: 65 })),
    h("button", { class: "pill primary", style: "margin:0 4px 14px", onclick: () => abrirRegistro() }, icon("plus"), "Registrar"),
    (["Día", "Contabilidad", "Utilidades"] as Espacio[]).map((esp) => {
      const rs = visibles().filter((r) => r.espacio === esp);
      if (!rs.length) return "";
      return h("div", { class: "space" },
        u.rol === "socia" ? h("div", { class: "space-h" }, esp, esp === "Utilidades" ? h("span", { class: "chip" }, "Solo socias") : "") : "",
        rs.map((r) => h("button", { class: "nav", "aria-current": r === actual ? "page" : null, onclick: () => (location.hash = `#/${r.id}`) }, tile(r.ico, r.color), r.nombre)));
    }),
    h("div", { class: "spacer" }),
    h("div", { class: "who" }, h("span", { class: "avatar sm rose" }, u.nombre[0]), u.nombre,
      h("button", { class: "pill sm", style: "margin-left:auto", onclick: salir }, "Salir")));

  const tab = (r: Ruta) => h("button", { "aria-current": r === actual ? "page" : null, onclick: () => (location.hash = `#/${r.id}`) }, icon(r.ico), ({ dia: "Día", inicio: "Inicio", revisar: "Revisar" } as Record<string, string>)[r.id] ?? r.nombre.split(" ")[0]);
  const vis = visibles();
  const principales = vis.filter((r) => ["inicio", "revisar", "dia"].includes(r.id));
  const resto = vis.filter((r) => !principales.includes(r));
  const mas = h("button", { "aria-current": resto.includes(actual) ? "page" : null, onclick: () => {
    const close = sheet("Más", h("div", { class: "group" },
      resto.map((r) => h("button", { class: "row", onclick: () => { close(); location.hash = `#/${r.id}`; } }, tile(r.ico, r.color), h("div", { class: "txt t" }, r.nombre))),
      h("button", { class: "row", onclick: () => { close(); salir(); } }, tile("logout", "peach"), h("div", { class: "txt t" }, `Salir (${u.nombre})`))));
  } }, icon("more"), "Más");
  const add = h("button", { class: "add", "aria-label": "Registrar", onclick: () => abrirRegistro() }, icon("plus"));
  const items = principales.map(tab);
  items.splice(Math.min(2, items.length), 0, add);
  const tabbar = h("nav", { class: "tabbar", "aria-label": "Secciones" }, items, mas);

  // En el celular no hay barra lateral: el logo va arriba, como en el portafolio.
  const mtop = h("header", { class: "mtop" }, h("img", { src: "/logo.svg", alt: "Anaia Spa", width: 84, height: 50 }));
  root.replaceChildren(h("div", { class: "app" }, side, h("div", {}, mtop, main)), tabbar);
  pintarVista();
}

let generacion = 0;
async function pintarVista() {
  const r = rutaActual();
  const g = ++generacion;
  document.title = `${r.nombre} · Anaia`;
  const destino = h("div", {});
  try {
    await r.vista(destino);
    if (g === generacion) main.replaceChildren(destino);
  } catch (e: any) {
    if (g === generacion) main.replaceChildren(h("div", { class: "empty" }, tile("alert", "rose", true), h("b", {}, "No se pudo cargar"), e.message));
  }
}

async function arrancar() {
  try {
    await cargarCatalogo();
  } catch (e: any) {
    return login();
  }
  shell();
}

window.addEventListener("hashchange", () => state.user && shell());
window.addEventListener("anaia:refresh", () => state.user && pintarVista());
window.addEventListener("anaia:logout", () => { if (state.user) { state.user = null; toast("Tu sesión terminó. Vuelve a entrar.", true); login(); } });

(async () => {
  const enlace = location.hash.match(/^#\/nuevo-pin\/([0-9a-f]+)$/);
  if (enlace) return ponerPIN(enlace[1]);
  try {
    state.user = await api<Usuario>("GET", "/api/me");
    arrancar();
  } catch {
    login();
  }
})();
