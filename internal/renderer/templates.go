package renderer

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"strconv"
	"strings"
)

type Renderer struct {
	source fs.FS
	funcs  template.FuncMap
}

// New ne parse rien : les templates sont (re)construits à chaque Render pour
// isoler les `{{define "content"}}` propres à chaque page, sans utiliser Clone()
// qui se combine mal avec l'analyse d'échappement de html/template.
func New(source fs.FS) (*Renderer, error) {
	funcs := template.FuncMap{
		"frenchDate": func(iso string) string {
			if len(iso) < 10 {
				return iso
			}
			return fmt.Sprintf("%s/%s/%s", iso[8:10], iso[5:7], iso[0:4])
		},
		"add": func(a, b int) int { return a + b },
		"isDossard": func(s string) bool {
			n, err := strconv.Atoi(s)
			return err == nil && n > 0
		},
		"refNav": func(active string) template.HTML {
			tabs := []struct{ Key, Label, Href string }{
				{"breeds", "Races catégorisées", "/referentiels/breeds"},
				{"biting", "Chiens mordeurs", "/referentiels/biting-dogs"},
				{"consignation", "Consignation", "/referentiels/consignation"},
				{"licensees", "Licenciés", "/referentiels/licensees"},
				{"youth", "Catégories jeunes", "/referentiels/youth-categories"},
			}
			var b strings.Builder
			b.WriteString(`<nav class="tabs">`)
			for _, t := range tabs {
				cls := "tab"
				if t.Key == active {
					cls = "tab tab-active"
				}
				fmt.Fprintf(&b, `<a class="%s" href="%s">%s</a>`, cls, t.Href, t.Label)
			}
			b.WriteString(`</nav>`)
			return template.HTML(b.String())
		},
	}
	return &Renderer{source: source, funcs: funcs}, nil
}

// Render construit le set de templates pour la page demandée (layout.html +
// page.html) et exécute le template nommé d'après la page.
func (r *Renderer) Render(w io.Writer, name string, data any) error {
	pageName := strings.TrimSuffix(name, ".html")

	tmpl := template.New(name).Funcs(r.funcs)
	tmpl, err := tmpl.ParseFS(r.source, "templates/layout.html", "templates/"+name)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return tmpl.ExecuteTemplate(w, pageName, data)
}
