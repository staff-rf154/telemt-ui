package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/staff-rf154/telemt-ui/internal/telemtconfig"
)

func main() {
	out := os.Args[1]
	if out == "" {
		out = "docs/TELEMT_CONFIG.md"
	}

	var b strings.Builder
	b.WriteString("# Конфигурация telemt\n\n")
	b.WriteString("Справочник сгенерирован из схемы `internal/telemtconfig/schema.go`.\n")
	b.WriteString("Перегенерировать: `go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md`.\n\n")
	b.WriteString(fmt.Sprintf("Всего параметров: **%d**.\n\n", len(telemtconfig.Params)))

	groups := make([]string, 0)
	byGroup := make(map[string][]telemtconfig.Param)
	for _, p := range telemtconfig.Params {
		group := p.GroupRU
		if group == "" {
			group = "Прочее"
		}
		if _, ok := byGroup[group]; !ok {
			groups = append(groups, group)
		}
		byGroup[group] = append(byGroup[group], p)
	}

	b.WriteString("## Содержание\n\n")
	for _, group := range groups {
		b.WriteString(fmt.Sprintf("- [%s](#%s) — %d\n", group, anchor(group), len(byGroup[group])))
	}
	b.WriteString("\n")

	for _, group := range groups {
		b.WriteString(fmt.Sprintf("## %s\n\n", group))
		b.WriteString("| Ключ | Название | Описание | Тип | По умолчанию | Флаги |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, p := range byGroup[group] {
			flags := make([]string, 0)
			if p.RequiresRestart {
				flags = append(flags, "перезапуск")
			}
			if p.Dangerous {
				flags = append(flags, "опасно")
			}
			if p.Advanced {
				flags = append(flags, "расширенный")
			}
			if !p.Editable {
				flags = append(flags, "только чтение")
			}
			if p.Deprecated {
				flags = append(flags, "устарел")
			}
			b.WriteString(fmt.Sprintf(
				"| `%s` | %s | %s | `%s` | `%s` | %s |\n",
				escape(p.Key), escape(p.LabelRU), escape(p.DescriptionRU), escape(string(p.Type)),
				escape(defaultValue(p)), escape(strings.Join(flags, ", ")),
			))
		}
		b.WriteString("\n")
	}

	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func defaultValue(p telemtconfig.Param) string {
	v := p.DefaultValue()
	if v == nil {
		return "—"
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(raw)
}

func escape(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func anchor(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "ё", "е")
	replacer := strings.NewReplacer(",", "", ".", "", "(", "", ")", "", "/", "", "—", "")
	return replacer.Replace(s)
}
