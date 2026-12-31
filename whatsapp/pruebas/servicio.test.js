import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import { proto } from 'baileys'
import { Almacen } from '../src/almacen.js'
import { crearApi } from '../src/api.js'
import { Lector } from '../src/lector.js'

const G = '111@g.us'
const msg = (id, message, x = {}) => ({ key: { remoteJid: G, id, participant: '5@lid', ...x.key }, pushName: 'Ficticia', messageTimestamp: x.ts ?? 2000, message })
const preparar = (bajar = async () => Buffer.from('foto')) => {
  const a = new Almacen(':memory:')
  a.nombrar(G, 'Grupo ficticio'); a.nombrar('222@g.us', 'Familia')
  a.elegir([G], 1000)
  return { a, l: new Lector(a, bajar, 1) }
}

test('solo entra lo de los grupos elegidos, desde que se eligieron', async () => {
  const { a, l } = preparar()
  await l.recibir([
    msg('si', { conversation: 'Bolsas 12.000' }),
    msg('otro', { conversation: 'privado' }, { key: { remoteJid: '222@g.us' } }),
    msg('clienta', { conversation: 'quiero cita' }, { key: { remoteJid: '57300@s.whatsapp.net' } }),
    msg('viejo', { conversation: 'antes' }, { ts: 999 }),
    msg('reac', { reactionMessage: { text: 'x' } }),
  ])
  const r = a.siguientes(0)
  assert.deepEqual(r.map(x => x.id), ['si'])
  assert.equal(r[0].grupo_nombre, 'Grupo ficticio')
  assert.equal(a.db.prepare('SELECT count(*) c FROM cola').get().c, 1)
})

test('la foto se baja con su pie de foto y se borra al confirmar', async () => {
  const { a, l } = preparar()
  await l.recibir([msg('f', { imageMessage: { mimetype: 'image/jpeg', caption: 'Turno', fileLength: 4 } })])
  const [f] = a.siguientes(0)
  assert.deepEqual([f.tipo, f.texto, f.con_archivo], ['foto', 'Turno', true])
  assert.equal(Buffer.from(a.archivo(f.n).archivo).toString(), 'foto')
  a.siguientes(f.n)
  assert.equal(a.archivo(f.n), undefined)
})

test('no se adelanta a una foto en camino, reintenta y al final avisa sin archivo', async () => {
  let intentos = 0, soltar
  const espera = new Promise(r => (soltar = r))
  const { a, l } = preparar(async () => { intentos++; await espera; throw new Error('red') })
  const p = l.recibir([msg('t1', { conversation: 'a' }), msg('f', { imageMessage: { mimetype: 'image/png' } }), msg('t2', { conversation: 'b' })])
  assert.deepEqual(a.siguientes(0).map(x => x.id), ['t1'])
  soltar(); await p
  assert.equal(intentos, 3)
  assert.deepEqual(a.siguientes(0).map(x => [x.id, x.con_archivo]), [['t1', false], ['f', false], ['t2', false]])
})

test('una foto a medias se termina de bajar después de reiniciar', async () => {
  const { a } = preparar()
  a.encolar({ accion: 'nuevo', id: 'f', grupo: G, ts: 2000, tipo: 'foto', mime: 'image/jpeg', crudo: proto.WebMessageInfo.encode(msg('f', { imageMessage: { mimetype: 'image/jpeg' } })).finish() })
  await new Lector(a, async m => Buffer.from(m.key.id), 1).bajarPendientes()
  assert.equal(a.siguientes(0)[0].con_archivo, true)
})

test('borrados y ediciones llegan al CRM', async () => {
  const { a, l } = preparar()
  const T = proto.Message.ProtocolMessage.Type
  await l.recibir([msg('p1', { protocolMessage: { type: T.REVOKE, key: { id: 'x' } } }), msg('p2', { protocolMessage: { type: T.MESSAGE_EDIT, key: { id: 'y' }, editedMessage: { conversation: 'nuevo' } } })])
  assert.deepEqual(a.siguientes(0).map(x => [x.accion, x.id, x.texto]), [['borrado', 'x', null], ['editado', 'y', 'nuevo']])
})

test('la API entrega, elige grupos y desvincula', async t => {
  const { a, l } = preparar()
  const wa = { estado: 'esperando_qr', qr: 'abc', numero: null, error: null, conectar() {}, actualizarGrupos() {}, desvincular() { a.vaciar(); this.qr = null } }
  const s = crearApi(a, wa).listen(0, '127.0.0.1')
  await new Promise(r => s.once('listening', r)); t.after(() => s.close())
  const u = `http://127.0.0.1:${s.address().port}`
  const e = await (await fetch(u + '/estado')).json()
  assert.match(e.qr, /^data:image\/png/)
  await l.recibir([msg('f', { imageMessage: { mimetype: 'image/jpeg' } })])
  const { mensajes } = await (await fetch(u + '/mensajes?despues=0')).json()
  assert.equal(await (await fetch(`${u}/archivo/${mensajes[0].n}`)).text(), 'foto')
  const g = await (await fetch(u + '/grupos', { method: 'PUT', body: '{"jids":[]}' })).json()
  assert.ok(g.grupos.every(x => !x.activo))
  assert.deepEqual((await (await fetch(u + '/desvincular', { method: 'POST' })).json()).grupos, [])
  assert.equal((await fetch(u + '/enviar', { method: 'POST' })).status, 404)
})

test('el servicio no contiene ninguna función de envío', () => {
  for (const f of fs.readdirSync(new URL('../src/', import.meta.url)))
    assert.doesNotMatch(fs.readFileSync(new URL('../src/' + f, import.meta.url), 'utf8'), /sendMessage|relayMessage|readMessages|groupParticipantsUpdate/)
})
