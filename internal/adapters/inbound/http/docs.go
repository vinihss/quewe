package http

import (
	"net/http"
	"os"
	"path/filepath"
)

func openapiPaths() []string {
	if p := os.Getenv("QUEWE_OPENAPI_PATH"); p != "" {
		return []string{p}
	}
	return []string{
		filepath.FromSlash("../../contracts/task/openapi.yaml"),
		filepath.FromSlash("../../../contracts/task/openapi.yaml"),
		filepath.FromSlash("contracts/task/openapi.yaml"),
		filepath.FromSlash("/home/vinicius/opencode-skills-testing/contracts/task/openapi.yaml"),
	}
}

func openapiSpec(w http.ResponseWriter, r *http.Request) {
	for _, p := range openapiPaths() {
		b, err := os.ReadFile(p)
		if err == nil {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
			return
		}
	}
	http.Error(w, "openapi spec not found (set QUEWE_OPENAPI_PATH)", http.StatusNotFound)
}

func docsUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(docsHTML))
}

const docsHTML = `<!doctype html>
<html lang="pt-BR">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>quewe API Docs</title>
    <style>
      body { margin: 0; font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif; }
      .topbar { display:flex; align-items:center; gap:12px; padding:10px 16px; border-bottom:1px solid #e5e7eb; background:#fff; position:sticky; top:0; z-index:10; }
      .topbar strong { font-size:14px; }
      .topbar a { font-size:13px; color:#0369a1; text-decoration:none; }
      .topbar a:hover { text-decoration:underline; }
    </style>
  </head>
  <body>
    <div class="topbar">
      <strong>quewe · Documentação da API</strong>
      <a href="/openapi.yaml" target="_blank" rel="noreferrer">OpenAPI (YAML)</a>
      <a href="/healthz" target="_blank" rel="noreferrer">Health</a>
    </div>
    <div id="swagger-ui"></div>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
    <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
    <script>
      window.onload = function () {
        window.ui = SwaggerUIBundle({
          url: '/openapi.yaml',
          dom_id: '#swagger-ui',
          deepLinking: true,
          presets: [SwaggerUIBundle.presets.apis],
          layout: 'BaseLayout',
          tryItOutEnabled: true
        });
      };
    </script>
  </body>
</html>
`