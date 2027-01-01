package assets

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestOverwriteFlagPrecedenceForImageCommands(t *testing.T) {
	for _, command := range []string{"convert", "resize", "favicon"} {
		t.Run(command, func(t *testing.T) {
			cases := []struct {
				name            string
				configOverwrite bool
				flag            string
				wantError       bool
			}{
				{name: "global true default", configOverwrite: true},
				{name: "explicit false overrides global true", configOverwrite: true, flag: "false", wantError: true},
				{name: "explicit true overrides global false", configOverwrite: false, flag: "true"},
				{name: "global false default", configOverwrite: false, wantError: true},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					err := runOverwriteCommand(t, command, tc.configOverwrite, tc.flag)
					if tc.wantError && err == nil {
						t.Fatal("existing output was overwritten despite overwrite=false")
					}
					if !tc.wantError && err != nil {
						t.Fatalf("expected overwrite to succeed, got %v", err)
					}
				})
			}
		})
	}
}

func runOverwriteCommand(t *testing.T, name string, configOverwrite bool, overwriteFlag string) error {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	configDir := filepath.Join(home, ".cmdr")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := []byte(`{"defaults":{"overwrite":` + map[bool]string{true: "true", false: "false"}[configOverwrite] + `}}`)
	if err := os.WriteFile(filepath.Join(configDir, "assets.json"), config, 0o600); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.png")
	input, err := os.Create(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	img.SetNRGBA(1, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	if err := png.Encode(input, img); err != nil {
		_ = input.Close()
		t.Fatal(err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}

	var cmdArgs []string
	switch name {
	case "convert":
		outputPath := filepath.Join(dir, "converted.png")
		writeExistingOutput(t, outputPath)
		cmdArgs = []string{"--input", inputPath, "--output", outputPath}
	case "resize":
		outputPath := filepath.Join(dir, "resized.png")
		writeExistingOutput(t, outputPath)
		cmdArgs = []string{"--input", inputPath, "--output", outputPath, "--width", "16", "--height", "16"}
	case "favicon":
		outputDir := filepath.Join(dir, "favicons")
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeExistingOutput(t, filepath.Join(outputDir, "favicon-16x16.png"))
		cmdArgs = []string{"--input", inputPath, "--output", outputDir, "--sizes", "16"}
	default:
		t.Fatalf("unknown test command %q", name)
	}
	if overwriteFlag != "" {
		cmdArgs = append(cmdArgs, "--overwrite="+overwriteFlag)
	}

	var cmd interface {
		Execute() error
		SetArgs([]string)
	}
	switch name {
	case "convert":
		cmd = NewConvertCmd()
	case "resize":
		cmd = NewResizeCmd()
	case "favicon":
		cmd = NewFaviconCmd()
	}
	cmd.SetArgs(cmdArgs)
	return cmd.Execute()
}

func writeExistingOutput(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("pre-existing output"), 0o600); err != nil {
		t.Fatal(err)
	}
}
