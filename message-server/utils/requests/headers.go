package requests

func DefaultHeaders() map[string][]string {
	return map[string][]string{
		"Accept":          {"application/json", "text/plain,", "*/*"},
		"Accept-Encoding": {"gzip", "compress", "deflate", "br"},
		"Connection":      {"keep-alive"},
	}
}
