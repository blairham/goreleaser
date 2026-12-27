// Package includes expands the top-level `includes` key of a configuration
// file, layering shared fragments read from local files or URLs underneath
// the file that asks for them.
//
// The package works on YAML nodes rather than on the decoded configuration,
// so it has no dependency on the config package and leaves every scalar
// exactly as it was written.
package includes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Key is the top-level configuration key this package expands.
const Key = "includes"

// Include is one entry of the top-level includes list. Exactly one of its
// fields must be set.
type Include struct {
	FromFile *IncludeFromFile `yaml:"from_file,omitempty" json:"from_file,omitempty"`
	FromURL  *IncludeFromURL  `yaml:"from_url,omitempty" json:"from_url,omitempty"`
}

// IncludeFromFile reads a fragment from the local filesystem.
type IncludeFromFile struct {
	// Path to the fragment. A relative path is resolved against the
	// current working directory.
	Path string `yaml:"path" json:"path"`
}

// IncludeFromURL downloads a fragment over HTTP(S).
type IncludeFromURL struct {
	// URL of the fragment. A value without a scheme is read as a path on
	// raw.githubusercontent.com, e.g. owner/repo/branch/file.yaml.
	URL string `yaml:"url" json:"url"`
	// Headers sent with the request. Values may reference environment
	// variables as $NAME or ${NAME}.
	Headers map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
}

const (
	defaultGitHubRawBase = "https://raw.githubusercontent.com/"
	maxFragmentSize      = 10 << 20
)

// Resolver expands includes. The zero value is ready to use.
type Resolver struct {
	// Client used for URL includes. Defaults to a client with a one
	// minute timeout.
	Client *http.Client
	// GitHubRawBase is prefixed to URLs written without a scheme.
	// Defaults to https://raw.githubusercontent.com/.
	GitHubRawBase string
}

// Resolve is shorthand for a zero Resolver's Resolve.
func Resolve(data []byte) ([]byte, error) {
	return Resolver{}.Resolve(data)
}

// Resolve returns data with every include merged in.
//
// Each include is resolved (recursively) and merged in the order listed, so
// a later include overrides an earlier one, and the including document
// overrides all of its includes. Mappings merge key by key; any other value,
// lists included, is replaced whole by the higher-precedence document.
//
// A document without a top-level includes key is returned unchanged, byte
// for byte.
func (r Resolver) Resolve(data []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	root := documentRoot(&doc)
	if root == nil || root.Kind != yaml.MappingNode || mappingIndex(root, Key) < 0 {
		return data, nil
	}

	merged, err := r.expand(root, nil, true)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(merged); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// expand returns root with its includes layered underneath it. chain holds
// the sources currently being expanded, for cycle detection. The top-level
// document keeps its includes key so it still decodes into the
// configuration; fragments drop theirs once expanded.
func (r Resolver) expand(root *yaml.Node, chain []string, keepKey bool) (*yaml.Node, error) {
	root = expandAliases(root)
	entries, err := decodeIncludes(root)
	if err != nil {
		return nil, err
	}

	base := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i, entry := range entries {
		source, data, err := r.fetch(entry)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", Key, i, err)
		}
		if slices.Contains(chain, source) {
			return nil, fmt.Errorf("%s[%d]: cycle: %s", Key, i, strings.Join(append(chain, source), " -> "))
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("%s[%d]: %s: %w", Key, i, source, err)
		}
		fragment := documentRoot(&doc)
		if fragment == nil {
			continue // empty file
		}
		if fragment.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s[%d]: %s: top level must be a mapping", Key, i, source)
		}
		fragment, err = r.expand(fragment, append(chain, source), false)
		if err != nil {
			return nil, err
		}
		base = merge(base, fragment)
	}

	if !keepKey {
		root = withoutKey(root, Key)
	}
	return merge(base, root), nil
}

func decodeIncludes(root *yaml.Node) ([]Include, error) {
	idx := mappingIndex(root, Key)
	if idx < 0 {
		return nil, nil
	}
	// Round-trip through bytes so unknown fields are rejected, which a
	// plain Node.Decode cannot do.
	raw, err := yaml.Marshal(root.Content[idx+1])
	if err != nil {
		return nil, err
	}
	var entries []Include
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&entries); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", Key, err)
	}
	for i, entry := range entries {
		switch {
		case entry.FromFile != nil && entry.FromURL != nil:
			return nil, fmt.Errorf("%s[%d]: set only one of from_file and from_url", Key, i)
		case entry.FromFile != nil && entry.FromFile.Path == "":
			return nil, fmt.Errorf("%s[%d]: from_file.path is required", Key, i)
		case entry.FromURL != nil && entry.FromURL.URL == "":
			return nil, fmt.Errorf("%s[%d]: from_url.url is required", Key, i)
		case entry.FromFile == nil && entry.FromURL == nil:
			return nil, fmt.Errorf("%s[%d]: one of from_file or from_url is required", Key, i)
		}
	}
	return entries, nil
}

// fetch returns a stable name for the include, used for cycle detection and
// error messages, and its contents.
func (r Resolver) fetch(entry Include) (string, []byte, error) {
	if entry.FromFile != nil {
		path, err := filepath.Abs(entry.FromFile.Path)
		if err != nil {
			return "", nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", nil, err
		}
		return path, data, nil
	}

	url := entry.FromURL.URL
	if !strings.Contains(url, "://") {
		base := r.GitHubRawBase
		if base == "" {
			base = defaultGitHubRawBase
		}
		url = strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(url, "/")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", nil, fmt.Errorf("%s: only http and https URLs are supported", url)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return "", nil, err
	}
	for k, v := range entry.FromURL.Headers {
		req.Header.Set(k, os.ExpandEnv(v))
	}
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", nil, fmt.Errorf("%s: unexpected status %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFragmentSize+1))
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", url, err)
	}
	if len(data) > maxFragmentSize {
		return "", nil, fmt.Errorf("%s: larger than %d bytes", url, maxFragmentSize)
	}
	return url, data, nil
}

// merge returns base overlaid by top. Mappings merge key by key, keeping
// base's key order and appending keys only top has; anything else in top
// replaces what base had.
func merge(base, top *yaml.Node) *yaml.Node {
	if base.Kind != yaml.MappingNode || top.Kind != yaml.MappingNode {
		return top
	}
	out := &yaml.Node{
		Kind:        yaml.MappingNode,
		Tag:         top.Tag,
		Style:       top.Style,
		HeadComment: top.HeadComment,
		LineComment: top.LineComment,
		FootComment: top.FootComment,
	}
	out.Content = append(out.Content, base.Content...)
	for i := 0; i+1 < len(top.Content); i += 2 {
		key, value := top.Content[i], top.Content[i+1]
		if j := mappingIndex(out, key.Value); j >= 0 {
			out.Content[j+1] = merge(out.Content[j+1], value)
			continue
		}
		out.Content = append(out.Content, key, value)
	}
	return out
}

// expandAliases returns a copy of n with every alias replaced by a copy of
// its anchor, so nodes can move between documents without dangling.
func expandAliases(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return expandAliases(n.Alias)
	}
	c := *n
	c.Anchor = ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, child := range n.Content {
		c.Content[i] = expandAliases(child)
	}
	return &c
}

func documentRoot(doc *yaml.Node) *yaml.Node {
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0]
	}
	return nil
}

func mappingIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func withoutKey(m *yaml.Node, key string) *yaml.Node {
	c := *m
	c.Content = nil
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			c.Content = append(c.Content, m.Content[i], m.Content[i+1])
		}
	}
	return &c
}
