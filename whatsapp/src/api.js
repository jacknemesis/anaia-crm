// API interna. No se publica ningún puerto: solo la alcanza el CRM por la red de Docker.
import http from 'node:http'
import QRCode from 'qrcode'

export function crearApi(a, wa) {
  const leer = async req => {
    let t = ''
    for await (const c of req) if ((t += c).length > 100_000) throw new Error('muy largo')
    return t ? JSON.parse(t) : {}
  }
  const estado = async () => ({
    estado: wa.estado, numero: wa.numero, error: wa.error, serie: a.serie,
    qr: wa.qr ? await QRCode.toDataURL(wa.qr, { margin: 1, width: 320 }) : null, grupos: a.grupos(),
  })
  return http.createServer(async (req, res) => {
    const u = new URL(req.url, 'http://x')
    const json = (d, c = 200) => res.writeHead(c, { 'content-type': 'application/json' }).end(JSON.stringify(d))
    try {
      const ruta = `${req.method} ${u.pathname}`
      if (ruta === 'GET /salud') return json({ ok: true })
      if (ruta === 'GET /estado') return json(await estado())
      if (ruta === 'POST /conectar') { await wa.conectar(); return json(await estado()) }
      if (ruta === 'POST /desvincular') { await wa.desvincular(); return json(await estado()) }
      if (ruta === 'POST /grupos/actualizar') { await wa.actualizarGrupos(); return json(await estado()) }
      if (ruta === 'PUT /grupos') {
        const { jids } = await leer(req)
        if (!Array.isArray(jids)) return json({ error: 'faltan los grupos' }, 400)
        a.elegir(jids)
        return json(await estado())
      }
      if (ruta === 'GET /mensajes') return json({ serie: a.serie, mensajes: a.siguientes(Number(u.searchParams.get('despues')) || 0) })
      const m = /^GET \/archivo\/(\d+)$/.exec(ruta)
      if (m) {
        const f = a.archivo(Number(m[1]))
        if (f) return res.writeHead(200, { 'content-type': f.mime }).end(f.archivo)
      }
      json({ error: 'no existe' }, 404)
    } catch (e) {
      console.error('api:', e.message)
      if (!res.headersSent) json({ error: 'falló' }, 500)
    }
  })
}
