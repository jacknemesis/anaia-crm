// Arranque: inicio de sesión con PIN, estructura (barra lateral / pestañas) y rutas.
import { h, api, sheet, tile, toast } from "./lib";
import { icon } from "./icons";
import { vistaPlata } from "./plata";
import { state, cargarCatalogo, Usuario } from "./state";
import { abrirRegistro } from "./registrar";
import { vistaInicio } from "./inicio";
import { vistaMovimientos } from "./movimientos";
import { vistaDia } from "./dia";
import { vistaRevisar } from "./revisar";
import { vistaCierre } from "./cierre";
import { vistaAjustes } from "./ajustes";

// Tres espacios, como los tres grupos de WhatsApp que reemplazan:
// Día (Administrativo), Contabilidad (la matriz) y Utilidades (solo socias).
type Espacio = "Día" | "Contabilidad" | "Utilidades";
type Ruta = { id: string; nombre: string; ico: string; color: string; vista: (el: HTMLElement) => Promise<void>; roles: string[]; espacio: Espacio };
const rutas: Ruta[] = [
  { id: "dia", nombre: "Hoy", ico: "cash", color: "mint", vista: vistaDia, roles: ["socia", "staff", "turno"], espacio: "Día" },
  { id: "inicio", nombre: "Mes", ico: "home", color: "peach", vista: vistaInicio, roles: ["socia"], espacio: "Contabilidad" },
  { id: "movimientos", nombre: "Movimientos", ico: "chat", color: "sky", vista: vistaMovimientos, roles: ["socia"], espacio: "Contabilidad" },
  { id: "plata", nombre: "Plata", ico: "coins", color: "butter", vista: vistaPlata, roles: ["socia"], espacio: "Contabilidad" },
  { id: "revisar", nombre: "Por revisar", ico: "bank", color: "sky", vista: vistaRevisar, roles: ["socia"], espacio: "Contabilidad" },
  { id: "cierre", nombre: "Utilidades", ico: "pie", color: "rose", vista: vistaCierre, roles: ["socia"], espacio: "Utilidades" },
  { id: "ajustes", nombre: "Ajustes", ico: "gear", color: "lav", vista: vistaAjustes, roles: ["socia"], espacio: "Utilidades" },
];
// Camino diario: Mes, Plata, Registrar al centro, Utilidades. Lo demás va en Más.
const enDock = ["dia", "inicio", "plata", "cierre"];
const grupoDock = (id: string) => (id === "movimientos" ? "inicio" : id);

const MAS_SUB: Record<string, string> = { dia: "Lo que reporta el turno al cerrar", revisar: "Lo que avisó el banco frente a lo registrado", ajustes: "Reparto, categorías y equipo" };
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

  // Teclado de PIN: de 4 a 8 dígitos. No envía solo; se entra con el botón o Enter.
  const pin = (p: { id: number; nombre: string }) => {
    let valor = "";
    const dots = h("div", { class: "dots", "aria-label": "PIN", "aria-live": "polite" });
    const ok = h("button", { type: "button", class: "pill primary", style: "margin:0 auto 18px;display:flex;min-width:160px", disabled: true, onclick: () => enviar() }, "Entrar");
    const pintar = () => {
      dots.replaceChildren(...Array.from({ length: Math.max(4, valor.length) }, (_, i) => h("i", { class: i < valor.length ? "on" : "" })));
      ok.disabled = valor.length < 4;
    };
    const salir = () => { document.removeEventListener("keydown", teclado); elegir(); };
    const enviar = async () => {
      if (valor.length < 4) return;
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
        toast(e.status === 401 ? "PIN incorrecto" : e.message, true);
      }
    };
    const tecla = (d: string) => { if (valor.length < 8) { valor += d; pintar(); } };
    const borrar = () => { valor = valor.slice(0, -1); pintar(); };
    const teclado = (e: KeyboardEvent) => {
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
      h("p", { style: "margin-bottom:0" }, "Escribe tu PIN"),
      dots,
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

  const tab = (r: Ruta) => h("button", { "aria-current": r.id === grupoDock(actual.id) ? "page" : null, onclick: () => (location.hash = `#/${r.id}`) }, icon(r.ico), r.nombre);
  const vis = visibles();
  const principales = enDock.map((id) => vis.find((r) => r.id === id)).filter(Boolean) as Ruta[];
  // "Hoy" es del turno: las socias lo tienen en Más; el turno lo tiene en la barra.
  const barra = u.rol === "socia" ? principales.filter((r) => r.id !== "dia") : principales;
  const resto = vis.filter((r) => !barra.includes(r) && r.id !== "movimientos");
  const abrirMas = () => {
    const close = sheet("Más", h("div", { class: "group" },
      resto.map((r) => h("button", { class: "row", onclick: () => { close(); location.hash = `#/${r.id}`; } }, tile(r.ico, r.color), h("div", { class: "txt" }, h("div", { class: "t" }, r.nombre === "Hoy" ? "Hoy: cierre del turno" : r.nombre), h("div", { class: "s" }, MAS_SUB[r.id] ?? "")), icon("right"))),
      h("button", { class: "row", onclick: () => { close(); salir(); } }, tile("logout", "rose"), h("div", { class: "txt" }, h("div", { class: "t" }, "Salir"), h("div", { class: "s" }, u.nombre)))));
    document.querySelectorAll(".sheet .row > svg").forEach((s) => s.classList.add("chev"));
  };
  const add = h("button", { class: "add", "aria-label": "Registrar", onclick: () => abrirRegistro() }, icon("plus"), h("span", { class: "sr" }, "Registrar"));
  const mas = h("button", { "aria-current": resto.includes(actual) ? "page" : null, onclick: abrirMas }, icon("more"), "Más");
  const items: Node[] = barra.map(tab);
  items.splice(Math.min(2, items.length), 0, add);
  const tabbar = h("nav", { class: "tabbar", "aria-label": "Secciones" }, items, mas);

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
  try {
    state.user = await api<Usuario>("GET", "/api/me");
    arrancar();
  } catch {
    login();
  }
})();
