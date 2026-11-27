-- Registros anulados: copia completa de lo que se quitó, quién y por qué.
CREATE TABLE movimiento_anulado (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  movimiento_id BIGINT       NOT NULL,
  datos         JSON         NOT NULL,
  motivo        VARCHAR(300) NOT NULL,
  anulado_por   BIGINT       NOT NULL,
  anulado_en    TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (anulado_por) REFERENCES usuario(id)
);
