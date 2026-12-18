// Package locales embeds the desktop's English and Simplified Chinese messages.
package locales

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"golang.org/x/text/language"
)

//go:generate go run ../tools/gencatalog
//go:embed en.json zh-Hans.json
var files embed.FS

type catalog map[string]map[string]string

var Catalog = load()

func load() catalog {
	out := catalog{}
	for _, lang := range out.Languages() {
		data, err := files.ReadFile(lang + ".json")
		if err != nil {
			panic(err)
		}
		var messages map[string]any
		if err = json.Unmarshal(data, &messages); err != nil {
			panic(err)
		}
		out[lang] = map[string]string{}
		for key, value := range messages {
			if text, ok := value.(string); ok && !strings.HasPrefix(key, "@") {
				out[lang][key] = text
			}
		}
	}
	return out
}
func (c catalog) Languages() []string { return []string{"en", "zh-Hans"} }

var chinese atomic.Bool

func SetLocale(tag string) { chinese.Store(isChinese(tag)) }
func Locale() string {
	if chinese.Load() {
		return "zh-Hans"
	}
	return "en"
}
func isChinese(tag string) bool {
	if tag == "zh-Hans" {
		return true
	}
	if !strings.HasPrefix(strings.ToLower(tag), "zh") {
		return false
	}
	t, err := language.Parse(tag)
	base, _ := t.Base()
	return err == nil && base.String() == "zh"
}
func (c catalog) Message(tag, key string) (string, string, bool) {
	if isChinese(tag) {
		if s, ok := c["zh-Hans"][key]; ok {
			return s, "zh-Hans", true
		}
	}
	s, ok := c["en"][key]
	return s, "en", ok
}

// Only cardinal one/other forms occur in these catalogs. Substitute arguments
// in one pass so shell paths containing braces cannot become placeholders.
var plural = regexp.MustCompile(`^\{(\w+), plural, (?:one \{([^{}]*)\} )?other \{([^{}]*)\}\}$`)
var placeholder = regexp.MustCompile(`\{\w+\}`)

func (c catalog) Format(tag, key string, args map[string]any) string {
	text, _, ok := c.Message(tag, key)
	if !ok {
		return key
	}
	if len(args) == 0 {
		return text
	}
	if m := plural.FindStringSubmatch(text); m != nil {
		n := fmt.Sprint(args[m[1]])
		text = m[3]
		if n == "1" && m[2] != "" {
			text = m[2]
		}
		return strings.ReplaceAll(text, "#", n)
	}
	return placeholder.ReplaceAllStringFunc(text, func(token string) string {
		if value, ok := args[token[1:len(token)-1]]; ok {
			return fmt.Sprint(value)
		}
		return token
	})
}

type Messages struct{ locale string }

func In(tag string) Messages { return Messages{tag} }
