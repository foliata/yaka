package i18n

import (
	"fmt"
	"strings"
)

// fill writes the arguments into a message that has nothing but their names in it.
func (m *Message) fill(args map[string]any) string {
	out := m.source
	for name, v := range args {
		out = strings.ReplaceAll(out, "{"+name+"}", fmt.Sprint(v))
	}
	return out
}
