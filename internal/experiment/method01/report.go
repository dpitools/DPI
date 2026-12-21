package method01

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
)

func Export(w io.Writer, format string, value any) error {
	switch format {
	case "json":
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		return e.Encode(value)
	case "html":
		b, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			return e
		}
		t := template.Must(template.New("report").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>MedoDPI Method 01</title><style>body{font:16px system-ui;max-width:1100px;margin:40px auto;padding:20px}pre{white-space:pre-wrap;overflow-wrap:anywhere;background:#f3f5f7;padding:20px}</style><h1>MedoDPI Method 01 evidence</h1><p>Client observation, endpoint acceptance, application delivery and DPI interpretation are separate measurements. Missing packets or successful connections alone do not establish DPI causation.</p><pre>{{.}}</pre></html>`))
		return t.Execute(w, string(b))
	case "csv":
		// Lossless field/value CSV also supports evolving live-report fields.
		b, e := json.Marshal(value)
		if e != nil {
			return e
		}
		var obj map[string]json.RawMessage
		if e = json.Unmarshal(b, &obj); e != nil {
			return e
		}
		out := csv.NewWriter(w)
		if e = out.Write([]string{"Field", "JSON value"}); e != nil {
			return e
		}
		for k, v := range obj {
			if e = out.Write([]string{k, string(v)}); e != nil {
				return e
			}
		}
		out.Flush()
		return out.Error()
	default:
		return fmt.Errorf("export format must be json, csv or html")
	}
}
