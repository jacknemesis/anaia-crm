-- Caja mayor: el efectivo que recogen las socias de la caja del spa.
-- Un "recojo" es un traslado de Caja efectivo (spa) a Caja mayor; así el
-- cierre del turno sigue contando solo la caja del spa.
UPDATE cuenta SET nombre = 'Caja del spa' WHERE clave = 'caja';
INSERT INTO cuenta (clave, nombre, tipo, orden) VALUES ('caja_mayor', 'Caja mayor', 'caja', 5);
UPDATE cuenta SET orden = 6 WHERE clave = 'caja_social';
