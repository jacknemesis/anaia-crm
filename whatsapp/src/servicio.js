import fs from 'node:fs'
import path from 'node:path'
import { Almacen } from './almacen.js'
import { crearApi } from './api.js'
import { Lector } from './lector.js'
import { WhatsApp } from './whatsapp.js'

const DIR = process.env.WA_DATOS || 'datos'
fs.mkdirSync(DIR, { recursive: true, mode: 0o700 })
const a = new Almacen(path.join(DIR, 'cola.db'))
const wa = new WhatsApp(a, path.join(DIR, 'sesion.db'))
wa.lector = new Lector(a, wa.bajar)
const api = crearApi(a, wa).listen(Number(process.env.WA_PUERTO || 8790), process.env.WA_HOST || '0.0.0.0', () => console.log('WhatsApp de Anaia listo'))
if (wa.vinculado()) wa.conectar() // sin vincular no se conecta: espera a que pidan el código
for (const s of ['SIGTERM', 'SIGINT']) process.on(s, () => { wa.cerrar(); api.close(() => process.exit(0)); setTimeout(() => process.exit(0), 3000) })
