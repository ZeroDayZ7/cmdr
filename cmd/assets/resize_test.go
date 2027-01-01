package assets

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestResizeCommandNormalizesFitBeforeUse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.png")
	outputPath := filepath.Join(dir, "output.png")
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

	cmd := NewResizeCmd()
	cmd.SetArgs([]string{"--input", inputPath, "--output", outputPath, "--width", "16", "--height", "16", "--fit", " COVER "})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("resize command rejected normalized fit: %v", err)
	}
	if _, err := os.Stat(outputPath); err != nil {
		t.Fatalf("normalized fit did not produce output: %v", err)
	}
}
