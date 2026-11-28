-- Bolsillo para el sobrante de arqueo sin identificar (arranque nov-2026).
-- Solo lo ve la usuaria indicada en solo_usuario_id; para las demás, ese
-- dinero cuenta como parte de la operación.
ALTER TABLE bolsillo ADD COLUMN solo_usuario_id BIGINT NULL;
INSERT INTO bolsillo(clave,nombre,socio_id,orden,solo_usuario_id)
  SELECT 'sobrante','Sobrante por identificar',NULL,7,
         (SELECT id FROM usuario WHERE nombre='Jessica' ORDER BY id LIMIT 1);
