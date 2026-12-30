package agent

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// aeolus-enroll finds the uplink of an AP with several ports in its bridge
// by the one that has a link (0474). Its functions are run against a
// stand-in for /sys/class/net.
func TestEnrollFindsTheUplink(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	src, err := os.ReadFile("files/usr/libexec/aeolus-enroll")
	if err != nil {
		t.Fatal(err)
	}
	part := func(name string) string {
		s := strings.ReplaceAll(string(src), "\r\n", "\n")
		i := strings.Index(s, "\n"+name+"() {")
		if i < 0 {
			t.Fatalf("no %s", name)
		}
		return s[i : i+strings.Index(s[i:], "\n}\n")+3]
	}
	for _, c := range []struct{ name, route, up, want string }{
		{"one of two has a link", "br-lan", "lan2", "lan2"},
		{"both have", "br-lan", "lan1 lan2", ""},
		{"neither has", "br-lan", "", ""},
		{"a VLAN of the bridge", "br-lan.20", "lan2", "lan2"},
		{"a switch's port, routed", "wan", "", "wan"},
	} {
		dir := t.TempDir()
		net := strings.ReplaceAll(dir, `\`, "/") + "/net"
		for _, p := range []string{"lan1", "lan2"} {
			// A bridge has its ports as lower_* too, as the kernel gives them.
			for _, d := range []string{net + "/" + p + "/device", net + "/br-lan/brif/" + p, net + "/br-lan/lower_" + p} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			state := "down\n"
			if strings.Contains(c.up, p) {
				state = "up\n"
			}
			if err := os.WriteFile(net+"/"+p+"/operstate", []byte(state), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for dev, d := range map[string]struct{ kind, lower string }{
			"br-lan": {"bridge", "lan1"}, "br-lan.20": {"vlan", "br-lan"}, "wan": {"dsa", "eth0"},
		} {
			if err := os.MkdirAll(net+"/"+dev+"/lower_"+d.lower, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(net+"/"+dev+"/uevent", []byte("DEVTYPE="+d.kind+"\nINTERFACE="+dev+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		script := "set -eu\nip() { echo 'default via 10.0.0.1 dev " + c.route + " '; }\n" +
			strings.ReplaceAll(part("uplink")+part("linked")+part("ports"), "/sys/class/net", net) + "\nuplink || true\n"
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(script)
		out, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, out, err, c.want)
		}
	}
}
