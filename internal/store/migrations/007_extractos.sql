-- Conciliador con extractos: una línea que ya llegó por alerta del banco no se
-- vuelve a cargar cuando aparece en el extracto; se marca con la huella de la
-- fila del extracto para que subir el mismo archivo otra vez no la duplique.
ALTER TABLE extracto_linea
  ADD COLUMN huella_extracto CHAR(32) NULL,
  ADD UNIQUE INDEX ux_extracto_huella_ext (huella_extracto);

-- Los descuentos diarios del reporte de Bold se sugieren como "Descuentos Bold".
INSERT INTO regla_auto (patron_texto, categoria_id) SELECT 'DESCUENTOS BOLD', id FROM categoria_gasto WHERE nombre = 'Descuentos Bold';
