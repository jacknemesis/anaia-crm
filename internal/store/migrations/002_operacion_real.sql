-- Ajustes a la operación real de Anaia (2026-11-27):
-- dos Bold (datáfono y cuenta), Caja Social congelada, vales por cupo,
-- cierre del día del turno, alertas del banco y PIN configurable.

ALTER TABLE cuenta ADD COLUMN congelada BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE cuenta SET nombre = 'Bold cuenta', orden = 3 WHERE clave = 'bold';
UPDATE cuenta SET orden = 4 WHERE clave = 'caja';
INSERT INTO cuenta (clave, nombre, tipo, orden) VALUES ('bold_datafono', 'Datáfono Bold', 'datafono', 2);
-- Saldo fijo que no se mueve; el valor se carga en Ajustes al arrancar.
INSERT INTO cuenta (clave, nombre, tipo, orden, congelada) VALUES ('caja_social', 'Caja Social', 'banco', 5, TRUE);

-- Vales de sueldo de cada socia: categoría con tope y regla "cupo".
ALTER TABLE categoria_gasto ADD COLUMN socio_id BIGINT NULL;
UPDATE categoria_gasto SET regla_mes = 'cupo', es_fijo_mensual = FALSE,
  socio_id = (SELECT id FROM socio WHERE nombre = 'Julieth')
  WHERE nombre = 'Vales Julieth';
INSERT INTO categoria_gasto (nombre, regla_mes, tope_mensual, tipo_mov, orden, socio_id)
  SELECT 'Vales Jessica', 'cupo', NULL, 'gasto', 13, id FROM socio WHERE nombre = 'Jessica';
-- La nómina de las socias son sus vales: la categoría fija se retira.
UPDATE categoria_gasto SET activa = FALSE, es_fijo_mensual = FALSE WHERE nombre = 'Nómina Julieth';

-- Cierre del día del turno (antes: mensaje al grupo Administrativo).
ALTER TABLE arqueo_caja
  ADD COLUMN ventas_bancolombia BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN ventas_datafono BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN canjes_regalo BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN citas INT NOT NULL DEFAULT 0;

-- Movimientos vistos en el banco (alertas por correo o cargados a mano).
ALTER TABLE extracto_linea
  ADD COLUMN sentido TINYINT NOT NULL DEFAULT 1,
  ADD COLUMN fecha_hora DATETIME NULL,
  ADD COLUMN contraparte VARCHAR(160) NOT NULL DEFAULT '',
  ADD COLUMN tipo VARCHAR(30) NOT NULL DEFAULT '',
  ADD COLUMN referencia VARCHAR(80) NOT NULL DEFAULT '',
  ADD COLUMN origen VARCHAR(12) NOT NULL DEFAULT 'manual',
  ADD COLUMN huella CHAR(32) NULL,
  ADD COLUMN creado_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  ADD UNIQUE INDEX ux_extracto_huella (huella);

INSERT INTO regla_auto (patron_texto, categoria_id) SELECT 'ENEL', id FROM categoria_gasto WHERE nombre = 'Luz';
INSERT INTO regla_auto (patron_texto, categoria_id) SELECT 'ETB', id FROM categoria_gasto WHERE nombre = 'TV e internet';

-- PIN configurable desde Ajustes; se enciende cuando todas tienen PIN propio.
ALTER TABLE usuario ADD COLUMN pin_definido BOOLEAN NOT NULL DEFAULT FALSE;
INSERT INTO config (clave, valor) VALUES ('requiere_pin', 'false');
