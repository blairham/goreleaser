// Package templatefiles renders the files listed in template_files into the
// dist directory and registers each one as a release artifact.
package templatefiles

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/internal/tmpl"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

const defaultMode os.FileMode = 0o644

// Pipe renders template files.
type Pipe struct{}

func (Pipe) String() string { return "template files" }

// Skip reports whether there is nothing to render.
func (Pipe) Skip(ctx *context.Context) bool { return len(ctx.Config.TemplateFiles) == 0 }

// Default sets the defaults for each entry.
func (Pipe) Default(ctx *context.Context) error {
	for i := range ctx.Config.TemplateFiles {
		tf := &ctx.Config.TemplateFiles[i]
		if tf.ID == "" {
			tf.ID = "default"
		}
		if tf.Mode == 0 {
			tf.Mode = defaultMode
		}
	}
	return nil
}

// Run renders every entry.
func (Pipe) Run(ctx *context.Context) error {
	for _, tf := range ctx.Config.TemplateFiles {
		if err := render(ctx, tf); err != nil {
			return err
		}
	}
	return nil
}

func render(ctx *context.Context, tf config.TemplateFile) error {
	t := tmpl.New(ctx)
	src, err := t.Apply(tf.Src)
	if err != nil {
		return fmt.Errorf("template file %q: src: %w", tf.ID, err)
	}
	dst, err := t.Apply(tf.Dst)
	if err != nil {
		return fmt.Errorf("template file %q: dst: %w", tf.ID, err)
	}
	if src == "" || dst == "" {
		log.WithField("id", tf.ID).Warn("template file has an empty src or dst, ignoring it")
		return nil
	}
	if !filepath.IsLocal(dst) {
		return fmt.Errorf("template file %q: dst %q must be a relative path inside the dist directory", tf.ID, dst)
	}

	content, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("template file %q: %w", tf.ID, err)
	}
	out, err := t.Apply(string(content))
	if err != nil {
		return fmt.Errorf("template file %q: rendering %s: %w", tf.ID, src, err)
	}

	mode := tf.Mode
	if mode == 0 {
		mode = defaultMode
	}
	path := filepath.Join(ctx.Config.Dist, dst)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("template file %q: %w", tf.ID, err)
	}
	if err := os.WriteFile(path, []byte(out), mode); err != nil {
		return fmt.Errorf("template file %q: %w", tf.ID, err)
	}
	// WriteFile only applies the mode when it creates the file, and the
	// umask may have narrowed it, so set it explicitly.
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("template file %q: %w", tf.ID, err)
	}

	log.WithField("src", src).WithField("dst", path).Info("rendered template file")
	ctx.Artifacts.Add(&artifact.Artifact{
		Type: artifact.TemplatedFile,
		Name: filepath.Base(dst),
		Path: path,
		Extra: map[string]any{
			artifact.ExtraID: tf.ID,
		},
	})
	return nil
}
