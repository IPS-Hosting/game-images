package configfile

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

func apply(t *testing.T, format string, values map[string]string, existing string) string {
	t.Helper()
	out, err := Apply(cartridge.PlanConfigFile{Format: format, Values: values}, []byte(existing))
	if err != nil {
		t.Fatal(err)
	}
	// Every format must be idempotent.
	again, err := Apply(cartridge.PlanConfigFile{Format: format, Values: values}, out)
	if err != nil || !bytes.Equal(again, out) {
		t.Fatalf("%s is not idempotent:\n%s\n---\n%s", format, out, again)
	}
	return string(out)
}

func TestApplyProperties(t *testing.T) {
	got := apply(t, cartridge.FormatProperties, map[string]string{"motd": "new", "max-players": "10"}, "# comment\nmotd=old\nlevel-seed=42\nmotd=duplicate\n")
	if want := "# comment\nmotd=new\nlevel-seed=42\nmax-players=10\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestApplyKVDelimiter(t *testing.T) {
	out, _ := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatKV, Delimiter: " ", Values: map[string]string{"hostname": "x"}}, []byte("hostname old\nsv_lan 0\n"))
	if string(out) != "hostname x\nsv_lan 0\n" {
		t.Fatalf("got %q", out)
	}
}

func TestApplyINI(t *testing.T) {
	got := apply(t, cartridge.FormatINI, map[string]string{"/Script/Engine.GameSession.MaxPlayers": "16", "New.Section.Key": "v", "global": "2"},
		"global=1\n\n[/Script/Engine.GameSession]\nMaxPlayers=4\nOther=keep\nMaxPlayers=8\n\n[Other]\nx=1\n")
	if want := "global=2\n\n[/Script/Engine.GameSession]\nMaxPlayers=16\nOther=keep\n\n[Other]\nx=1\n[New.Section]\nKey=v\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestApplyJSONKeepsTypes(t *testing.T) {
	got := apply(t, cartridge.FormatJSON, map[string]string{"name": "new", "port": "2", "version": "2", "nested.on": "true"}, `{"name":"old","port":1,"version":"1.0","nested":{"on":false}}`)
	if want := `{"name":"new","port":2,"version":"2","nested":{"on":true}}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestApplyYAML(t *testing.T) {
	got := apply(t, cartridge.FormatYAML, map[string]string{"server.name": "new", "server.port": "2", "extra.flag": "true"}, "# server config\nserver:\n  name: old # keep comment\n  port: 1\n")
	for _, want := range []string{"# server config", "name: new # keep comment", "port: 2", "extra:\n  flag: \"true\""} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	got = apply(t, cartridge.FormatYAML, map[string]string{"port": "2", "version": "2", "server.name": "c"}, "port: 1\nversion: \"\"\nserver:\n  name: a\nport: 3\nserver:\n  name: b\n")
	if want := "port: 2\nversion: \"2\"\nserver:\n  name: c\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestApplyLines(t *testing.T) {
	existing := "# settings\nset maxplayers 4\nset maxplayers 8\nset motd old\nother line\n"
	got := apply(t, cartridge.FormatLines, map[string]string{
		"set maxplayers ": "set maxplayers 16",
		"set motd":        "set motd Hello",
		"set pvp ":        "set pvp 1",
	}, existing)
	if want := "# settings\nset maxplayers 16\nset maxplayers 16\nset motd Hello\nother line\nset pvp 1\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	// The longest matching prefix wins.
	got = apply(t, cartridge.FormatLines, map[string]string{"a": "a=1", "ab": "ab=2"}, "ab=0\na=0\n")
	if got != "ab=2\na=1\n" {
		t.Fatalf("got %q", got)
	}
}

func TestApplyXML(t *testing.T) {
	existing := `<?xml version="1.0" encoding="utf-8"?>
<!-- server settings -->
<Config>
  <Server name="old">
    <Port>1</Port>
    <Empty/>
  </Server>
  <!-- keep me -->
</Config>
`
	got := apply(t, cartridge.FormatXML, map[string]string{
		"Config.Server.Port":     "2",
		"Config.Server@name":     `A "quoted" & <name>`,
		"Config.Server.Motd":     "Hi & welcome",
		"Config.Network.Limit":   "10",
		"Config.Network@enabled": "true",
	}, existing)
	for _, want := range []string{
		`<?xml version="1.0" encoding="utf-8"?>`,
		"<!-- server settings -->",
		"<!-- keep me -->",
		`<Server name="A &quot;quoted&quot; &amp; &lt;name&gt;">`,
		"    <Port>2</Port>\n    <Empty/>\n    <Motd>Hi &amp; welcome</Motd>\n  </Server>",
		`<Network enabled="true"><Limit>10</Limit></Network>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	// A missing file is created with the root element.
	if got := apply(t, cartridge.FormatXML, map[string]string{"Root.A@x": "1", "Root.A.B": "v"}, ""); got != "<Root><A x=\"1\"><B>v</B></A></Root>\n" {
		t.Fatalf("got %q", got)
	}
	for values, fragment := range map[string]string{"Other.A": "root element", "Config.Server": "child elements"} {
		if _, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatXML, Values: map[string]string{values: "x"}}, []byte(existing)); err == nil || !strings.Contains(err.Error(), fragment) {
			t.Fatalf("%s: expected %q, got %v", values, fragment, err)
		}
	}
}

func TestApplyXMLFixture(t *testing.T) {
	existing, err := os.ReadFile("testdata/serverconfig.xml")
	if err != nil {
		t.Fatal(err)
	}
	got := apply(t, cartridge.FormatXML, map[string]string{"ServerSettings.property@value": "x"}, string(existing))
	if !strings.Contains(got, `<property name="ServerName" value="x" />`) || !strings.Contains(got, `<property name="ServerPort" value="26900"/>`) {
		t.Fatalf("unexpected result:\n%s", got)
	}
}

func TestApplyXMLPredicate(t *testing.T) {
	existing, err := os.ReadFile("testdata/serverconfig.xml")
	if err != nil {
		t.Fatal(err)
	}
	// apply also checks idempotence: the created element matches its predicate next time.
	got := apply(t, cartridge.FormatXML, map[string]string{
		"ServerSettings.property[name=ServerPort]@value":       "27000",
		"ServerSettings.property[name=Server.Region@EU]@value": "eu",
		"ServerSettings.group[id=a].item[key=x]":               "text",
	}, string(existing))
	want := "<?xml version=\"1.0\"?>\n<ServerSettings>\n\t<!-- Server representation -->\n" +
		"\t<property name=\"ServerName\" value=\"My Game Host\" />\n" +
		"\t<property name=\"ServerPort\" value=\"27000\"/>\n" +
		"\t<group id=\"a\"><item key=\"x\">text</item></group>\n" +
		"\t<property name=\"Server.Region@EU\" value=\"eu\"/>\n</ServerSettings>\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	// A predicate never matches an element with a different attribute value (or without it).
	got = apply(t, cartridge.FormatXML, map[string]string{"R.p[name=b]@v": "2"}, `<R><p name="a" v="1"/><p v="0"/></R>`)
	if want := `<R><p name="a" v="1"/><p v="0"/><p name="b" v="2"/></R>` + "\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// The predicate also applies to the root element.
	if _, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatXML, Values: map[string]string{"ServerSettings[v=2].x": "1"}}, existing); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("root predicate: got %v", err)
	}

}

func TestApplyXMLTextRules(t *testing.T) {
	if _, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatXML, Values: map[string]string{"A": "x\x01"}}, []byte("<A/>")); err == nil {
		t.Errorf("control character accepted")
	}
	if _, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatXML, Values: map[string]string{"A": "\xff"}}, []byte("<A/>")); err == nil {
		t.Errorf("invalid UTF-8 accepted")
	}
	got := apply(t, cartridge.FormatXML, map[string]string{"A.B@v": "2"}, "<A>\r\n  <B v=\"1\" />\r\n  <C/>\r\n</A>\r\n")
	if want := "<A>\r\n  <B v=\"2\" />\r\n  <C/>\r\n</A>\r\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestApplyJSONStripsDuplicates(t *testing.T) {
	got := apply(t, cartridge.FormatJSON, map[string]string{"a": "2", "o.b": "3"}, `{"a":1,"o":{"b":1,"b":2},"a":5,"c":1}`)
	if want := `{"a":2,"o":{"b":3},"c":1}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestApplyYAMLRefusesAnchors(t *testing.T) {
	for _, existing := range []string{"a: &x 1\nb: *x\n", "base: &b { k: 1 }\nother:\n  <<: *b\n"} {
		if _, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatYAML, Values: map[string]string{"a": "2", "other.k": "2"}}, []byte(existing)); err == nil {
			t.Errorf("anchored document accepted:\n%s", existing)
		}
	}
}

func TestEscapedDotsInKeys(t *testing.T) {
	if got := apply(t, cartridge.FormatJSON, map[string]string{`a.b\.c`: "1"}, `{"a":{"b.c":0}}`); got != `{"a":{"b.c":1}}` {
		t.Errorf("json: %s", got)
	}
	if got := apply(t, cartridge.FormatYAML, map[string]string{`a.b\.c`: "1"}, "a:\n  b.c: 0\n"); got != "a:\n  b.c: 1\n" {
		t.Errorf("yaml: %q", got)
	}
}

func TestTypeHints(t *testing.T) {
	types := map[string]string{"s": cartridge.TypeString, "n": cartridge.TypeNumber, "b": cartridge.TypeBool}
	out, err := Apply(cartridge.PlanConfigFile{Format: cartridge.FormatJSON, Values: map[string]string{"s": "1", "n": "2", "b": "true", "x": "3"}, Types: types}, []byte(`{"s":0,"x":0}`))
	if err != nil || string(out) != `{"s":"1","x":3,"b":true,"n":2}` {
		t.Fatalf("json: %s, %v", out, err)
	}
	out, err = Apply(cartridge.PlanConfigFile{Format: cartridge.FormatYAML, Values: map[string]string{"s": "yes", "n": "2", "b": "true"}, Types: types}, []byte("s: 0\n"))
	if err != nil || string(out) != "s: \"yes\"\nb: true\nn: 2\n" {
		t.Fatalf("yaml: %q, %v", out, err)
	}
}

func TestApplyINISectionHeaderComment(t *testing.T) {
	got := apply(t, cartridge.FormatINI, map[string]string{"S.k": "2"}, "[S] ; main\nk=1\n")
	if got != "[S] ; main\nk=2\n" {
		t.Fatalf("got %q", got)
	}
}

func TestXMLKeepsBOMBeforeDeclaration(t *testing.T) {
	got := apply(t, cartridge.FormatXML, map[string]string{"Root.Name": "x"}, "\xEF\xBB\xBF\n<?xml version=\"1.0\"?>\n<Root><Name>old</Name></Root>\n")
	if want := "\xEF\xBB\xBF<?xml version=\"1.0\"?>\n<Root><Name>x</Name></Root>\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestXMLDropsWhitespaceBeforeDeclaration(t *testing.T) {
	got := apply(t, cartridge.FormatXML, map[string]string{"Root.Name": "x"}, "\n<?xml version=\"1.0\"?>\n<Root>\n  <Name>old</Name>\n</Root>")
	if want := "<?xml version=\"1.0\"?>\n<Root>\n  <Name>x</Name>\n</Root>\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPropertiesValuesAreEscaped(t *testing.T) {
	got := apply(t, cartridge.FormatProperties, map[string]string{"motd": `C:\Games\ ok\`, "pad": "  x"}, "motd=old\nnext=1\n")
	if want := "motd=C:\\\\Games\\\\ ok\\\\\nnext=1\npad=\\  x\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
