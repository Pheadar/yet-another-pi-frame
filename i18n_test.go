package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// keys of one language block in web/i18n.js: `name:` or `'dotted.name':` followed by a string or an array
var i18nKey = regexp.MustCompile(`(?m)(?:^|[,{])\s*(?:'([A-Za-z0-9_.]+)'|([A-Za-z_]\w*))\s*:\s*['"\[]`)

func i18nLangs(t *testing.T) map[string]map[string]bool {
	b, err := os.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	out := map[string]map[string]bool{}
	for _, lang := range []string{"en", "pt", "ro"} {
		start := strings.Index(src, "\n  "+lang+": {")
		if start < 0 {
			t.Fatalf("language %s not found", lang)
		}
		end := strings.Index(src[start:], "\n  },")
		keys := map[string]bool{}
		for _, m := range i18nKey.FindAllStringSubmatch(src[start+len(lang)+6:start+end], -1) {
			keys[m[1]+m[2]] = true
		}
		out[lang] = keys
	}
	return out
}

func TestTranslationsComplete(t *testing.T) {
	langs := i18nLangs(t)
	if len(langs["en"]) < 100 {
		t.Fatalf("only %d English keys found: parser out of date?", len(langs["en"]))
	}
	for _, lang := range []string{"pt", "ro"} {
		var missing, extra []string
		for k := range langs["en"] {
			if !langs[lang][k] {
				missing = append(missing, k)
			}
		}
		for k := range langs[lang] {
			if !langs["en"][k] {
				extra = append(extra, k)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		if len(missing)+len(extra) > 0 {
			t.Errorf("%s: missing %v, not in English %v", lang, missing, extra)
		}
	}
}

// every error code the server sends has a text in the pages
func TestErrorCodesTranslated(t *testing.T) {
	en := i18nLangs(t)["en"]
	code := regexp.MustCompile(`(?:http\.Error\(w, |errors\.New\()"([a-z_]+)"`)
	files, _ := os.ReadDir(".")
	internal := map[string]bool{"forbidden": true, "unauthorized": true, "not_found": true, "bad_request": true}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f.Name())
		for _, m := range code.FindAllStringSubmatch(string(b), -1) {
			if !internal[m[1]] && !en["err."+m[1]] {
				t.Errorf("%s: error code %q has no err.%s text", f.Name(), m[1], m[1])
			}
		}
	}
}
