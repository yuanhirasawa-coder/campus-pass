package controller

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/QuantumNous/new-api/common"
)

func makeCindyTemplate(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range []string{"ghost.json", "config.json", "main.js", "assets/icon.png"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const testCindyManifest = `{"schemaVersion":3,"id":"school-newapi","name":"學校 New API","version":"0.5.0","icon":"assets/icon.png","panel":{"title":"學校 New API"},"harnesses":[{"id":"school","name":"x","entry":"node/acp.cjs"}]}`

func readZipEntries(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = b
	}
	return out
}

func TestBuildCindyPluginRewritesIdentityAndConfig(t *testing.T) {
	tpl := makeCindyTemplate(t, map[string]string{
		"ghost.json":      testCindyManifest,
		"config.json":     `{"siteName":"","siteUrl":"http://old","siteLocked":false,"tokenDays":30}`,
		"main.js":         "console.log(1)",
		"assets/icon.png": "PNG",
	})
	s := cindyPluginSettings{Slug: "demo-school", Name: "Demo School AI", SiteUrl: "https://school.example.com", TokenDays: 30}
	name, version, data, err := buildCindyPlugin(tpl, s)
	if err != nil {
		t.Fatal(err)
	}
	if name != "newapi-demo-school-0.5.0.cindy" || version != "0.5.0" {
		t.Fatalf("unexpected filename %q version %q", name, version)
	}
	entries := readZipEntries(t, data)
	if string(entries["main.js"]) != "console.log(1)" || string(entries["assets/icon.png"]) != "PNG" {
		t.Fatal("untouched files must be copied verbatim")
	}
	var manifest map[string]any
	if err := common.Unmarshal(entries["ghost.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["id"] != "newapi-demo-school" || manifest["name"] != s.Name || manifest["command"] != "demo-school-ai" || manifest["icon"] != "assets/icon.png" {
		t.Fatalf("manifest not rewritten: %v", manifest)
	}
	h := manifest["harnesses"].([]any)[0].(map[string]any)
	if h["id"] != "school" || h["name"] != s.Name {
		t.Fatalf("harness not rewritten: %v", h)
	}
	var cfg map[string]any
	if err := common.Unmarshal(entries["config.json"], &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["siteUrl"] != s.SiteUrl || cfg["siteLocked"] != true || cfg["siteName"] != s.Name {
		t.Fatalf("config not rewritten: %v", cfg)
	}
}

func TestBuildCindyPluginAddsMissingConfig(t *testing.T) {
	tpl := makeCindyTemplate(t, map[string]string{"ghost.json": testCindyManifest})
	_, _, data, err := buildCindyPlugin(tpl, cindyPluginSettings{Slug: "a", Name: "A", SiteUrl: "http://a", TokenDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readZipEntries(t, data)["config.json"]; !ok {
		t.Fatal("config.json must be added")
	}
}

func TestBuildCindyPluginRejectsOtherPackages(t *testing.T) {
	s := cindyPluginSettings{Slug: "a", Name: "A", SiteUrl: "http://a", TokenDays: 30}
	if _, _, _, err := buildCindyPlugin([]byte("not a zip"), s); err == nil {
		t.Fatal("expected error for non-zip")
	}
	other := makeCindyTemplate(t, map[string]string{"ghost.json": `{"id":"x","version":"1.0.0","harnesses":[{"id":"other"}]}`})
	if _, _, _, err := buildCindyPlugin(other, s); err == nil {
		t.Fatal("expected error for a template without the school harness")
	}
	badVersion := makeCindyTemplate(t, map[string]string{"ghost.json": `{"id":"x","version":"1\"; rm","harnesses":[{"id":"school"}]}`})
	if _, _, _, err := buildCindyPlugin(badVersion, s); err == nil {
		t.Fatal("expected error for an unsafe version")
	}
}

func TestCindyPluginSiteUrl(t *testing.T) {
	ok := map[string]string{
		"https://ai.example.com/":     "https://ai.example.com",
		"http://192.0.2.10:3100":      "http://192.0.2.10:3100",
		"https://example.com/school/": "https://example.com/school",
	}
	for in, want := range ok {
		got, err := cindyPluginSiteUrl(in)
		if err != nil || got != want {
			t.Fatalf("%q -> %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"ftp://a", "https://u:p@a", "https://a/?x=1", "https://a/#x", "a.example.com"} {
		if _, err := cindyPluginSiteUrl(bad); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
	if !cindyPluginSlugPattern.MatchString("demo-school") || cindyPluginSlugPattern.MatchString("Demo-school") || cindyPluginSlugPattern.MatchString("1abc") {
		t.Fatal("slug pattern")
	}
}
