-- Registro rápido y pagos fijos.
--
-- 1. Las seis categorías del Excel de Jessica (Nómina, Administrativo,
--    Servicios, Publicitario, Arriendo, Insumos) quedan como grupos. Las
--    categorías detalladas que ya existían se agrupan debajo para el cierre.
-- 2. monto_fijo: gasto que se paga todos los meses (el arriendo). En el
--    cierre, lo que falte pagar queda causado en el bolsillo "Por pagar" y se
--    descuenta cuando llega el comprobante.
INSERT IGNORE INTO categoria_gasto(nombre,regla_mes,tipo_mov,orden) VALUES
  ('Administrativo','mismo','gasto',28),
  ('Servicios','mismo','gasto',29),
  ('Publicitario','mismo','gasto',30),
  ('Insumos','mismo','gasto',31);

ALTER TABLE categoria_gasto
  ADD COLUMN grupo VARCHAR(40) NOT NULL DEFAULT '',
  ADD COLUMN monto_fijo BIGINT NULL;

UPDATE categoria_gasto SET grupo='Arriendo' WHERE nombre IN ('Arriendo');
UPDATE categoria_gasto SET grupo='Nómina' WHERE nombre IN ('Nómina','Nómina Julieth','Turnos','Turnos fin de semana','Seguridad social');
UPDATE categoria_gasto SET grupo='Administrativo' WHERE nombre IN ('Administrativo','Fresha','Otros');
UPDATE categoria_gasto SET grupo='Servicios' WHERE nombre IN ('Servicios','Luz','TV e internet');
UPDATE categoria_gasto SET grupo='Publicitario' WHERE nombre IN ('Publicitario','Publicidad TikTok','Publicidad Meta','Honorarios community');
UPDATE categoria_gasto SET grupo='Insumos' WHERE nombre IN ('Insumos','Insumos y productos','Cafetería y cortesías');
UPDATE categoria_gasto SET grupo='Descuentos bancarios' WHERE tipo_mov IN ('comision_bold','cargo_bancario');
UPDATE categoria_gasto SET grupo='Sueldos socias' WHERE regla_mes='cupo';

INSERT INTO bolsillo(clave,nombre,socio_id,orden)
  SELECT 'por_pagar','Por pagar',NULL,8 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM bolsillo WHERE clave='por_pagar');
