package packaging

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png" // the icon is a PNG
	"os"
	"strings"
	"testing"
)

func TestExtensionIcon(t *testing.T) {
	// X-PLUG-11: the manifest names a 512x512 PNG icon with a transparent
	// corner, kept beside its SVG source and packed into the extension.
	b, err := os.ReadFile(repo("plugin", "mcpb", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Icon string `json:"icon"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.Icon != "icon.png" {
		t.Fatalf("X-PLUG-11 manifest icon = %q; want icon.png", m.Icon)
	}
	f, err := os.Open(repo("plugin", "mcpb", m.Icon))
	if err != nil {
		t.Fatalf("X-PLUG-11 %v", err)
	}
	defer f.Close() //nolint:errcheck // read-only file
	img, format, err := image.Decode(f)
	if err != nil || format != "png" {
		t.Fatalf("X-PLUG-11 the icon is not a PNG: %s, %v", format, err)
	}
	if s := img.Bounds().Size(); s.X != 512 || s.Y != 512 {
		t.Errorf("X-PLUG-11 the icon is %dx%d; want 512x512", s.X, s.Y)
	}
	if _, _, _, a := img.At(1, 1).RGBA(); a != 0 {
		t.Error("X-PLUG-11 the icon's corner is not transparent")
	}
	if _, _, _, a := img.At(256, 256).RGBA(); a != 0xffff {
		t.Error("X-PLUG-11 the icon's centre is not opaque")
	}
	if svg, err := os.ReadFile(repo("plugin", "mcpb", "icon.svg")); err != nil || !strings.Contains(string(svg), "<svg") {
		t.Errorf("X-PLUG-11 the icon's SVG source is missing: %v", err)
	}
	mk, err := os.ReadFile(repo("Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mk), "cp plugin/mcpb/icon.png $(DIST)/mcpb/icon.png") {
		t.Error("X-PLUG-11 the Makefile doesn't pack the icon")
	}
}

func TestPluginIcon(t *testing.T) {
	// X-PLUG-12: the skills plugin carries the extension's icon, byte for
	// byte, at .claude-plugin/icon.png, and its manifest names that file.
	ext, err := os.ReadFile(repo("plugin", "mcpb", "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(repo("plugin", "cowork", ".claude-plugin", "icon.png"))
	if err != nil {
		t.Fatalf("X-PLUG-12 %v", err)
	}
	if !bytes.Equal(got, ext) {
		t.Error("X-PLUG-12 the plugin's icon differs from the extension's; copy plugin/mcpb/icon.png over it")
	}
	b, err := os.ReadFile(repo("plugin", "cowork", ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Icon string `json:"icon"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.Icon != "./.claude-plugin/icon.png" {
		t.Errorf("X-PLUG-12 plugin.json icon = %q; want ./.claude-plugin/icon.png", m.Icon)
	}
}
