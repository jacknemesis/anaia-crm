-- Varios calendarios de Google a la vez (por ejemplo, el de Fresha y el del spa).
-- Solo cambia las tablas de la agenda. No toca cuentas, movimientos, bolsillos, saldos ni cierres.
ALTER TABLE agenda_google ADD COLUMN nombre VARCHAR(120) NOT NULL DEFAULT '' AFTER id;
ALTER TABLE agenda_evento ADD COLUMN calendario TINYINT NOT NULL DEFAULT 1 FIRST,
  DROP PRIMARY KEY, ADD PRIMARY KEY (calendario, clave, inicio);
