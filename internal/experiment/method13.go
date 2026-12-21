package experiment

func init() { registerBuilder(13, method13) }
func method13(c Config) []Spec {
	p := server(c)
	p.Flags = "R"
	q := server(c)
	q.Flags = "S"
	return []Spec{p, q}
}
