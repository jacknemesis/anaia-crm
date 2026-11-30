package extracto

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
)

// LeerXLSX lee la primera hoja de un libro de Excel (.xlsx) sin dependencias:
// un .xlsx es un zip con XML. Los números se devuelven sin separador de miles
// y con a lo sumo dos decimales, para no confundirlos con "48.000".
func LeerXLSX(b []byte) (Lectura, error) {
	tabla, err := TablaXLSX(b)
	if err != nil {
		return Lectura{}, err
	}
	l, err := LeerTabla(tabla)
	if l.Formato == "" {
		l.Formato = "xlsx"
	}
	return l, err
}

const maxXML = 40 << 20 // tope por archivo interno, contra zips inflados

func TablaXLSX(b []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("el archivo no es un Excel .xlsx válido (si es .xls antiguo, guárdalo como .xlsx o CSV)")
	}
	leer := func(nombre string) ([]byte, error) {
		for _, f := range zr.File {
			if f.Name == nombre {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				data, err := io.ReadAll(io.LimitReader(rc, maxXML+1))
				if len(data) > maxXML {
					return nil, errors.New("el Excel es demasiado grande")
				}
				return data, err
			}
		}
		return nil, nil
	}

	// Textos compartidos.
	var compartidos []string
	if data, err := leer("xl/sharedStrings.xml"); err != nil {
		return nil, err
	} else if data != nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if err := xml.Unmarshal(data, &sst); err != nil {
			return nil, fmt.Errorf("Excel dañado: %w", err)
		}
		for _, si := range sst.SI {
			t := si.T
			for _, r := range si.R {
				t += r.T
			}
			compartidos = append(compartidos, t)
		}
	}

	// Primera hoja según workbook.xml + relaciones; si falla, sheet1.xml.
	hoja := "xl/worksheets/sheet1.xml"
	if wb, _ := leer("xl/workbook.xml"); wb != nil {
		var w struct {
			Sheets []struct {
				RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"sheets>sheet"`
		}
		rels, _ := leer("xl/_rels/workbook.xml.rels")
		if xml.Unmarshal(wb, &w) == nil && len(w.Sheets) > 0 && rels != nil {
			var r struct {
				Rel []struct {
					ID     string `xml:"Id,attr"`
					Target string `xml:"Target,attr"`
				} `xml:"Relationship"`
			}
			if xml.Unmarshal(rels, &r) == nil {
				for _, x := range r.Rel {
					if x.ID == w.Sheets[0].RID {
						t := strings.TrimPrefix(x.Target, "/")
						if !strings.HasPrefix(t, "xl/") {
							t = path.Join("xl", t)
						}
						hoja = t
					}
				}
			}
		}
	}
	data, err := leer(hoja)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("el Excel no tiene hojas")
	}
	var ws struct {
		Rows []struct {
			R int `xml:"r,attr"`
			C []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				IS  struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(data, &ws); err != nil {
		return nil, fmt.Errorf("Excel dañado: %w", err)
	}
	tabla := [][]string{}
	for _, row := range ws.Rows {
		fila := []string{}
		for i, c := range row.C {
			col := i
			if c.Ref != "" {
				col = columna(c.Ref)
			}
			if col > 200 {
				continue
			}
			for len(fila) <= col {
				fila = append(fila, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(compartidos) {
					v = compartidos[n]
				}
			case "inlineStr":
				v = c.IS.T
			case "str", "b", "e":
			default:
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					v = strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64)
				}
			}
			fila[col] = v
		}
		tabla = append(tabla, fila)
	}
	return tabla, nil
}

// columna convierte "AB12" en 27 (base cero).
func columna(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}
