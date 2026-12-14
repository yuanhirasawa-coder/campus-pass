package controller

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

// Per-site Cindy plugin download.
//
// The deployment provides one generic plugin package (CINDY_PLUGIN_TEMPLATE).
// This endpoint rewrites only ghost.json (identity, names) and config.json
// (site name and address) so every school serves a plugin bound to its own
// site. The package holds no secrets: teachers still sign in through the
// Cindy authorization flow after installing it.

const (
	cindyPluginMaxTemplateBytes = 8 << 20
	cindyPluginMaxEntries       = 256
	cindyPluginMaxEntryBytes    = 4 << 20
	cindyPluginHarnessId        = "school"
)

var (
	cindyPluginSlugPattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)
	cindyPluginVersionPattern = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,32}$`)
)

type cindyPluginSettings struct {
	TemplatePath string
	Slug         string
	Name         string
	SiteUrl      string
	TokenDays    int
}

type cindyPluginBuild struct {
	key      string
	modTime  time.Time
	filename string
	version  string
	data     []byte
}

var cindyPluginCache struct {
	sync.Mutex
	build *cindyPluginBuild
}

func cindyPluginEnabled() bool {
	return cindyDesktopAuthEnabled() && common.GetEnvOrDefaultString("CINDY_PLUGIN_TEMPLATE", "") != ""
}

// cindyPluginSiteUrl normalizes the configured server address into the
// http(s) origin plus path the plugin calls, without a trailing slash.
func cindyPluginSiteUrl(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("server address must be an http(s) URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("server address must not contain credentials, query or fragment")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/"), nil
}

func currentCindyPluginSettings() (cindyPluginSettings, error) {
	s := cindyPluginSettings{
		TemplatePath: common.GetEnvOrDefaultString("CINDY_PLUGIN_TEMPLATE", ""),
		Slug:         common.GetEnvOrDefaultString("CINDY_PLUGIN_SLUG", ""),
		Name:         strings.TrimSpace(common.SystemName),
		TokenDays:    common.GetEnvOrDefault("CINDY_TOKEN_TTL_DAYS", 30),
	}
	if s.TemplatePath == "" {
		return s, errors.New("CINDY_PLUGIN_TEMPLATE is not set")
	}
	if !cindyPluginSlugPattern.MatchString(s.Slug) {
		return s, errors.New("CINDY_PLUGIN_SLUG must be 1-24 lowercase letters, digits or '-', starting with a letter")
	}
	if s.Name == "" {
		return s, errors.New("system name is empty")
	}
	if utf8.RuneCountInString(s.Name) > 40 {
		s.Name = string([]rune(s.Name)[:40])
	}
	site, err := cindyPluginSiteUrl(system_setting.ServerAddress)
	if err != nil {
		return s, err
	}
	s.SiteUrl = site
	if s.TokenDays <= 0 || s.TokenDays > 365 {
		s.TokenDays = 30
	}
	return s, nil
}

func truncateRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

// buildCindyPlugin rewrites a template package for one site. It never returns
// a partially written package.
func buildCindyPlugin(template []byte, s cindyPluginSettings) (string, string, []byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return "", "", nil, errors.New("template is not a zip package")
	}
	if len(reader.File) == 0 || len(reader.File) > cindyPluginMaxEntries {
		return "", "", nil, errors.New("template has an unexpected number of files")
	}
	readEntry := func(f *zip.File) ([]byte, error) {
		if f.UncompressedSize64 > cindyPluginMaxEntryBytes {
			return nil, fmt.Errorf("template entry %q is too large", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, cindyPluginMaxEntryBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > cindyPluginMaxEntryBytes {
			return nil, fmt.Errorf("template entry %q is too large", f.Name)
		}
		return data, nil
	}

	var manifest map[string]any
	hasConfig := false
	for _, f := range reader.File {
		if f.Name == "config.json" {
			hasConfig = true
		}
		if f.Name != "ghost.json" {
			continue
		}
		data, err := readEntry(f)
		if err != nil {
			return "", "", nil, err
		}
		if err := common.Unmarshal(data, &manifest); err != nil {
			return "", "", nil, errors.New("template ghost.json is not valid JSON")
		}
	}
	if manifest == nil {
		return "", "", nil, errors.New("template has no ghost.json")
	}
	harnesses, _ := manifest["harnesses"].([]any)
	foundHarness := false
	for _, item := range harnesses {
		h, ok := item.(map[string]any)
		if !ok || h["id"] != cindyPluginHarnessId {
			continue
		}
		foundHarness = true
		h["name"] = truncateRunes(s.Name, 64)
		h["description"] = truncateRunes("用登入的 "+s.Name+" 帳戶額度進行文字對話", 200)
	}
	if !foundHarness {
		return "", "", nil, errors.New("template is not the school New API plugin")
	}
	version, _ := manifest["version"].(string)
	if !cindyPluginVersionPattern.MatchString(version) {
		return "", "", nil, errors.New("template version is invalid")
	}
	pluginId := "newapi-" + s.Slug
	manifest["id"] = pluginId
	manifest["name"] = s.Name
	manifest["command"] = s.Slug + "-ai"
	manifest["description"] = "用 " + s.Name + " 的帳號登入 Cindy，查看個人剩餘額度，並在 Cindy 對話中使用學校配發的模型。"
	manifest["whenToUse"] = "使用者詢問 " + s.Name + " 帳戶的剩餘額度、可用模型、登入狀態，或想用 " + s.Name + " 的模型對話時"
	if panel, ok := manifest["panel"].(map[string]any); ok {
		panel["title"] = truncateRunes(s.Name, 40)
	}
	manifestBytes, err := common.Marshal(manifest)
	if err != nil {
		return "", "", nil, err
	}
	configBytes, err := common.Marshal(map[string]any{
		"siteName":   s.Name,
		"siteUrl":    s.SiteUrl,
		"siteLocked": true,
		"tokenDays":  s.TokenDays,
	})
	if err != nil {
		return "", "", nil, err
	}

	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	writeEntry := func(name string, modified time.Time, data []byte) error {
		w, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	for _, f := range reader.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		var data []byte
		switch f.Name {
		case "ghost.json":
			data = manifestBytes
		case "config.json":
			data = configBytes
		default:
			data, err = readEntry(f)
			if err != nil {
				return "", "", nil, err
			}
		}
		if err := writeEntry(f.Name, f.Modified, data); err != nil {
			return "", "", nil, err
		}
	}
	if !hasConfig {
		if err := writeEntry("config.json", time.Now(), configBytes); err != nil {
			return "", "", nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return "", "", nil, err
	}
	return fmt.Sprintf("%s-%s.cindy", pluginId, version), version, out.Bytes(), nil
}

// loadCindyPlugin returns the package for the current settings, rebuilding it
// when the template file or the site settings change.
func loadCindyPlugin() (*cindyPluginBuild, error) {
	s, err := currentCindyPluginSettings()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(s.TemplatePath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("plugin template file is missing")
	}
	if info.Size() > cindyPluginMaxTemplateBytes {
		return nil, errors.New("plugin template file is too large")
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%d", s.TemplatePath, s.Slug, s.Name, s.SiteUrl, s.TokenDays, info.Size())

	cindyPluginCache.Lock()
	defer cindyPluginCache.Unlock()
	if b := cindyPluginCache.build; b != nil && b.key == key && b.modTime.Equal(info.ModTime()) {
		return b, nil
	}
	template, err := os.ReadFile(s.TemplatePath)
	if err != nil {
		return nil, errors.New("plugin template file cannot be read")
	}
	filename, version, data, err := buildCindyPlugin(template, s)
	if err != nil {
		return nil, err
	}
	cindyPluginCache.build = &cindyPluginBuild{key: key, modTime: info.ModTime(), filename: filename, version: version, data: data}
	return cindyPluginCache.build, nil
}

// CindyPluginInfo tells the dashboard whether a plugin download is available.
func CindyPluginInfo(c *gin.Context) {
	if !cindyPluginEnabled() {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"available": false}})
		return
	}
	build, err := loadCindyPlugin()
	if err != nil {
		common.SysError("cindy plugin unavailable: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"available": false}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"available": true,
		"filename":  build.filename,
		"version":   build.version,
		"name":      common.SystemName,
	}})
}

// CindyPluginDownload serves the site-specific plugin package.
func CindyPluginDownload(c *gin.Context) {
	if !cindyPluginEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	build, err := loadCindyPlugin()
	if err != nil {
		common.SysError("cindy plugin unavailable: " + err.Error())
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "Cindy plugin is not configured on this site"})
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, build.filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/octet-stream", build.data)
}
