package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/timo-reymann/nereide/templating/util"
)

const DefaultAddr = "localhost:8080"

const defaultTemplateRoot = "../../templating/templates/"
const defaultI18nRoot = "../../templating/i18n/"

// themeAttributes maps a color mode to the attribute rendered on the html tag.
// An empty attribute leaves the theme detection to the user agent.
var themeAttributes = map[string]string{
	"auto":  "",
	"light": ` data-theme="light"`,
	"dark":  ` data-theme="dark"`,
}

type Playground struct {
	tpl       *template.Template
	indexTpl  *template.Template
	i18n      map[string]map[string]interface{}
	languages []string
}

func NewPlayground(templateFileRoot string, i18nRoot string) (*Playground, error) {
	tpl, err := template.ParseFiles(filepath.Join(templateFileRoot, "index.html"))
	if err != nil {
		return nil, err
	}

	indexTpl, err := template.New("playground").Parse(indexPage)
	if err != nil {
		return nil, err
	}

	i18nMappings, err := util.ReadJSONFilesInFolder(i18nRoot)
	if err != nil {
		return nil, err
	}

	languages := make([]string, 0, len(i18nMappings))
	for fileName := range i18nMappings {
		languages = append(languages, strings.TrimSuffix(fileName, ".json"))
	}
	sort.Strings(languages)

	return &Playground{tpl: tpl, indexTpl: indexTpl, i18n: i18nMappings, languages: languages}, nil
}

// indexPage is the playground control page to pick the preview language and color mode.
const indexPage = `<!DOCTYPE html>
<html lang="en">
<head>
    <title>Nereide playground</title>
    <meta charset="UTF-8"/>
    <meta name="viewport" content="width=device-width, initial-scale=1.0"/>
    <style>
        :root {
            color-scheme: light dark;
        }

        html, body {
            height: 100%;
            margin: 0;
        }

        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
            display: flex;
            flex-direction: column;
        }

        .toolbar {
            display: flex;
            align-items: center;
            flex-wrap: wrap;
            gap: 0.75rem 1rem;
            padding: 0.75rem 1rem;
            border-bottom: 1px solid #8886;
        }

        h1 {
            font-size: 1rem;
            margin: 0 auto 0 0;
        }

        label, select {
            font-size: 1rem;
        }

        iframe {
            border: 0;
            flex: 1;
            min-height: 0;
            width: 100%;
        }
    </style>
</head>

<body>
<header class="toolbar">
    <h1>Nereide playground</h1>
    <label for="lang">Language</label>
    <select id="lang" name="lang">
        {{ range .Languages }}<option value="{{ . }}">{{ . }}</option>{{ end }}
    </select>

    <label for="theme">Color mode</label>
    <select id="theme" name="theme">
        <option value="auto">Auto (user agent)</option>
        <option value="light">Light</option>
        <option value="dark">Dark</option>
    </select>
</header>
<iframe id="preview" title="Landing page preview"></iframe>
<script>
    const language = document.getElementById("lang");
    const theme = document.getElementById("theme");
    const preview = document.getElementById("preview");

    function reloadPreview() {
        preview.src = "/preview/" + encodeURIComponent(language.value) + "?theme=" + encodeURIComponent(theme.value);
    }

    language.addEventListener("change", reloadPreview);
    theme.addEventListener("change", reloadPreview);
    reloadPreview();
</script>
</body>

</html>
`

func (p *Playground) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", p.handleIndex)
	mux.HandleFunc("GET /preview/{lang}", p.handlePreview)
	return mux
}

// resolveTheme maps the color mode query parameter to the html tag attribute.
// An empty mode defaults to auto. Unknown modes return ok=false.
func resolveTheme(mode string) (string, bool) {
	if mode == "" {
		mode = "auto"
	}

	attr, ok := themeAttributes[mode]
	return attr, ok
}

func (p *Playground) resolveLanguage(r *http.Request) (string, bool) {
	lang := r.PathValue("lang")

	for _, candidate := range p.languages {
		if candidate == lang {
			return lang, true
		}
	}

	return "", false
}

func (p *Playground) handleIndex(w http.ResponseWriter, r *http.Request) {
	err := p.indexTpl.Execute(w, struct {
		Languages []string
	}{p.languages})
	check(err)
}

func (p *Playground) handlePreview(w http.ResponseWriter, r *http.Request) {
	lang, ok := p.resolveLanguage(r)
	if !ok {
		http.NotFound(w, r)
		return
	}

	theme, ok := resolveTheme(r.URL.Query().Get("theme"))
	if !ok {
		http.Error(w, "unknown theme, use one of: auto, light, dark", http.StatusBadRequest)
		return
	}

	source, ok := p.i18n[lang+".json"]["html"].(map[string]interface{})
	if !ok {
		http.NotFound(w, r)
		return
	}

	// Copy the mappings so the theme attribute never leaks into shared state
	data := make(map[string]interface{}, len(source)+1)
	for key, value := range source {
		data[key] = value
	}
	data["theme_attr"] = template.HTMLAttr(theme)

	err := p.tpl.Execute(w, data)
	check(err)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	addr := flag.String("addr", DefaultAddr, "address the playground listens on")
	templateFileRoot := flag.String("templates", defaultTemplateRoot, "folder with the landing page templates")
	i18nRoot := flag.String("i18n", defaultI18nRoot, "folder with the i18n JSON files")
	flag.Parse()

	playground, err := NewPlayground(*templateFileRoot, *i18nRoot)
	check(err)

	log.Printf("Playground listening on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, playground.Routes()))
}
