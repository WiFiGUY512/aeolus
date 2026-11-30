package rendercheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every ucode program of the agent compiles, and every module of it, on the
// ucode OpenWrt 25.12 ships where CI runs this. The agent's programs are not
// run in CI: they need ubus, UCI and a radio. Compiling them catches what a
// typo, a name a module does not export, or syntax 25.12's ucode does not
// take would otherwise do to an AP at its next start.
//
// CI's ucode is built with few native modules (0040). Each one the agent
// imports is stood in for by a module that exports the names imported from
// it and does nothing: compiling needs the names, not what they do.
func TestAgentProgramsCompile(t *testing.T) {
	ucode, err := exec.LookPath("ucode")
	if err != nil {
		t.Skip("ucode is not installed; CI builds it (0040)")
	}
	files := agentUcode(t)
	imp := regexp.MustCompile(`^import (?:\* as \w+|\{([^}]*)\}) from '([^']+)';`)
	native := map[string]map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(agentDir, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			m := imp.FindStringSubmatch(line)
			if m == nil || strings.HasPrefix(m[2], "aeolus.") {
				continue
			}
			if native[m[2]] == nil {
				native[m[2]] = map[string]bool{}
			}
			for _, name := range strings.Split(m[1], ",") {
				if name = strings.TrimSpace(strings.Split(name, " as ")[0]); name != "" {
					native[m[2]][name] = true
				}
			}
		}
	}
	if len(native) < 5 {
		t.Fatalf("only %d native modules found imported: %v", len(native), native)
	}
	stubs := t.TempDir()
	for module, names := range native {
		list := []string{"stands_in"}
		for name := range names {
			list = append(list, name)
		}
		sort.Strings(list)
		text := "let " + strings.Join(list, " = null, ") + " = null;\nexport { " + strings.Join(list, ", ") + " };\n"
		if err := os.WriteFile(filepath.Join(stubs, module+".uc"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Absolute, as ucode resolves a relative search path from the file that
	// imports.
	modules, err := filepath.Abs(filepath.Join(agentDir, "files", "usr", "share", "ucode", "*.uc"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "compiled")
	compile := func(what, path string) {
		cmd := exec.Command(ucode, "-S", "-c", "-o", out, "-L", filepath.Join(stubs, "*.uc"), "-L", modules, path)
		if said, err := cmd.CombinedOutput(); err != nil || len(said) > 0 {
			t.Errorf("%s does not compile: %v\n%s", what, err, said)
		}
	}
	programs := 0
	for _, f := range files {
		if !strings.HasSuffix(f, ".uc") {
			programs++
			compile(f, filepath.Join(agentDir, f))
			continue
		}
		// A module is compiled by a program that does nothing but import it.
		name := "aeolus." + strings.TrimSuffix(filepath.Base(f), ".uc")
		one := filepath.Join(t.TempDir(), "one")
		if err := os.WriteFile(one, []byte("import * as m from '"+name+"';\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		compile(f, one)
	}
	if programs < 10 {
		t.Fatalf("only %d agent programs found", programs)
	}
}
