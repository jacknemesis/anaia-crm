package store

import "testing"

func TestCompararFresha(t *testing.T) {
	k := func(f, c string) diaCuenta { return diaCuenta{"2026-11-" + f, c} }
	estado := func(ds []DiaFresha, f, c string) string {
		for _, d := range ds {
			if d.Fecha == "2026-11-"+f && d.Cuenta == c {
				return d.Estado
			}
		}
		return ""
	}
	hasta := func(f string) func(string) bool { return func(x string) bool { return x <= "2026-11-"+f } }

	// Ventas registradas en una sola suma el día 27: ningún día se propone.
	ds := compararFresha(map[diaCuenta]int64{k("05", "bancolombia"): 100, k("06", "caja"): 50, k("27", "bancolombia"): 30},
		map[diaCuenta]int64{k("27", "bancolombia"): 130, k("27", "caja"): 50}, hasta("30"), "2026-12-01")
	if estado(ds, "05", "bancolombia") != "revisar" || estado(ds, "06", "caja") != "revisar" || estado(ds, "27", "bancolombia") != "sobra" {
		t.Error("propuso lo que ya estaba en otra fecha:", ds)
	}
	// Lo mismo si la suma quedó en un día que el informe no cubre.
	ds = compararFresha(map[diaCuenta]int64{k("05", "caja"): 100}, map[diaCuenta]int64{k("27", "caja"): 100}, hasta("20"), "2026-12-01")
	if estado(ds, "05", "caja") != "revisar" {
		t.Error("no vio la suma de afuera:", ds)
	}
	// Un día sin registrar se propone, aunque otro tenga unos pesos de más.
	ds = compararFresha(map[diaCuenta]int64{k("05", "caja"): 1000, k("06", "caja"): 500, k("07", "caja"): 90},
		map[diaCuenta]int64{k("06", "caja"): 513}, hasta("30"), "2026-11-07")
	if estado(ds, "05", "caja") != "falta" || estado(ds, "06", "caja") != "sobra" || estado(ds, "07", "caja") != "hoy" {
		t.Error(ds)
	}
	// «Otros» que ya se registró ese día en Bancolombia.
	ds = compararFresha(map[diaCuenta]int64{k("09", "otros"): 400, k("09", "bancolombia"): 300, k("10", "otros"): 40},
		map[diaCuenta]int64{k("09", "bancolombia"): 700}, hasta("30"), "2026-12-01")
	if estado(ds, "09", "otros") != "cuadra" || estado(ds, "09", "bancolombia") != "cuadra" || estado(ds, "10", "otros") != "falta" {
		t.Error(ds)
	}
}
