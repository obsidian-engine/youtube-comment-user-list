package archtest

import (
	"os/exec"
	"strings"
	"testing"
)

const modulePrefix = "github.com/obsidian-engine/youtube-comment-user-list/backend/internal/"

var forbidden = map[string][]string{
	"domain":  {"port", "usecase", "adapter", "config"},
	"port":    {"usecase", "adapter", "config"},
	"usecase": {"adapter", "config"},
}

func TestLayerDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}`, "../...").Output()
	if err != nil {
		t.Fatalf("go list に失敗: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		pkg := strings.TrimPrefix(fields[0], modulePrefix)
		rules := rulesFor(pkg)
		for _, imp := range fields[1:] {
			if !strings.HasPrefix(imp, modulePrefix) {
				continue
			}
			dep := strings.TrimPrefix(imp, modulePrefix)
			for _, ng := range rules {
				if dep == ng || strings.HasPrefix(dep, ng+"/") {
					t.Errorf("%s が %s を import している", pkg, dep)
				}
			}
		}
	}
}

func rulesFor(pkg string) []string {
	for layer, rules := range forbidden {
		if pkg == layer || strings.HasPrefix(pkg, layer+"/") {
			return rules
		}
	}
	return nil
}
