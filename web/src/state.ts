// Estado compartido de la sesión y tipos que vienen de la API.
import { api } from "./lib";

export type Rol = "socia" | "staff" | "turno";
export interface Usuario { id: number; nombre: string; rol: Rol; activo: boolean }
export interface Cuenta { id: number; clave: string; nombre: string; tipo: string; saldo_inicial: number; saldo: number; saldo_real: number | null; fecha_real?: string }
export interface Bolsillo { id: number; clave: string; nombre: string; socio_id: number | null; saldo_inicial: number; saldo: number }
export interface Categoria { id: number; nombre: string; es_fijo_mensual: boolean; regla_mes: "mismo" | "anterior"; tope_mensual: number | null; tipo_mov: string; activa: boolean }
export interface Catalogo { cuentas: Cuenta[]; categorias: Categoria[]; bolsillos: Bolsillo[]; hoy: string }

export const state = {
  user: null as Usuario | null,
  cat: null as Catalogo | null,
  mes: "",
};

export async function cargarCatalogo() {
  state.cat = await api<Catalogo>("GET", "/api/catalogo");
  if (!state.mes) state.mes = state.cat.hoy.slice(0, 7);
  return state.cat;
}

export const esSocia = () => state.user?.rol === "socia";

/** Avisa a la pantalla visible que hay datos nuevos (después de registrar algo). */
export const refrescar = () => window.dispatchEvent(new Event("anaia:refresh"));
