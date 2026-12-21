package experiment

func init()                    { registerBuilder(19, method19) }
func method19(c Config) []Spec { p := server(c); p.Flags = ""; return []Spec{p, server(c)} }
