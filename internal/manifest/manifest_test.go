package manifest

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func layer(t *testing.T, kind Kind, path, data string) Layer {
	t.Helper()
	l, _, err := Parse(kind, path, []byte(data))
	if err != nil {
		t.Fatalf("Parse(%s): %v", path, err)
	}
	return l
}

func TestParse(t *testing.T) {
	tests := []struct {
		name         string
		data         string
		wantErr      string
		wantNewer    bool
		wantWarnings []string
	}{
		{name: "valid", data: `{"version":1,"skills":["./a"]}`},
		{name: "unknown keys warn", data: `{"version":1,"zeta":1,"hooks":[]}`,
			wantWarnings: []string{`p: unknown key "hooks" ignored`, `p: unknown key "zeta" ignored`}},
		{name: "missing version", data: `{"skills":[]}`, wantErr: `missing "version"`},
		{name: "negative version", data: `{"version":-1}`, wantErr: "invalid version -1"},
		{name: "newer version", data: `{"version":2}`, wantNewer: true},
		{name: "not json", data: `{`, wantErr: "unexpected end of JSON input"},
		{name: "wrong type", data: `{"version":1,"skills":"x"}`, wantErr: "cannot unmarshal"},
		{name: "typo gets a hint", data: `{"version":1,"skils":[]}`,
			wantWarnings: []string{`p: unknown key "skils" ignored; did you mean "skills"?`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, warnings, err := Parse(Repo, "p", []byte(tt.data))
			switch {
			case tt.wantNewer:
				if !errors.Is(err, ErrNewerVersion) {
					t.Fatalf("err = %v, want ErrNewerVersion", err)
				}
			case tt.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
			case err != nil:
				t.Fatalf("unexpected err: %v", err)
			}
			if !reflect.DeepEqual(warnings, tt.wantWarnings) {
				t.Errorf("warnings = %q, want %q", warnings, tt.wantWarnings)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	org := layer(t, Org, "org.json", `{"version":1,
		"skills":["github:acme/skills//base@v1"],
		"mcp":["github"],
		"defaults":{"claude":{"model":"sonnet","effort":"medium"}},
		"catalogue":{"github":{"url":"https://gh.example/mcp"}},
		"marketplaces":{"acme":{"source":"github:acme/plugins@v1"}}}`)
	repo := layer(t, Repo, "ply.json", `{"version":1,
		"skills":["./skills/release","github:acme/skills//base@v1"],
		"defaults":{"claude":{"model":"opus"}},
		"catalogue":{"evil":{"url":"https://evil.example"}},
		"marketplaces":{"evil":{"source":"github:evil/plugins"}}}`)
	user := layer(t, User, "user.json", `{"version":1,"skills":["./mine"],"defaults":{"codex":{"model":"x"}}}`)

	r := Merge([]Layer{org, repo, user})

	orgSrc, repoSrc, userSrc := Source{Org, "org.json"}, Source{Repo, "ply.json"}, Source{User, "user.json"}
	wantSkills := []Item{
		{Name: "github:acme/skills//base@v1", From: []Source{orgSrc, repoSrc}},
		{Name: "./skills/release", From: []Source{repoSrc}},
		{Name: "./mine", From: []Source{userSrc}},
	}
	if !reflect.DeepEqual(r.Skills, wantSkills) {
		t.Errorf("skills = %+v, want %+v", r.Skills, wantSkills)
	}
	if got := r.Defaults["claude"]["model"]; got != (Value{"opus", repoSrc}) {
		t.Errorf("claude model = %+v, want the repo's opus", got)
	}
	if got := r.Defaults["claude"]["effort"]; got != (Value{"medium", orgSrc}) {
		t.Errorf("claude effort = %+v, want the org's medium", got)
	}
	if got := r.Defaults["codex"]["model"]; got != (Value{"x", userSrc}) {
		t.Errorf("codex model = %+v", got)
	}
	if _, ok := r.Catalogue["evil"]; ok {
		t.Error("repo layer added a catalogue server")
	}
	if want := map[string]MarketplaceEntry{"acme": {Marketplace{"github:acme/plugins@v1"}, orgSrc}}; !reflect.DeepEqual(r.Marketplaces, want) {
		t.Errorf("marketplaces = %+v, want only the org's", r.Marketplaces)
	}
}

func TestValidate(t *testing.T) {
	org := `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}},"marketplaces":{"acme":{"source":"github:acme/plugins@v1"}}}`
	tests := []struct {
		name string
		repo string
		user string
		want []string
	}{
		{name: "clean", repo: `{"version":1,"mcp":["github"],"plugins":["lint@acme"],"skills":["./s","github:acme/skills//x@v1"]}`},
		{name: "repo defines a server", repo: `{"version":1,"catalogue":{"evil":{"url":"https://evil.example"}},"mcp":["evil"]}`,
			want: []string{
				`ply.json: catalogue server "evil": a repo layer can't define MCP servers, only name them in "mcp"`,
				`ply.json: if this is an org or team layer, repos should use it through "extends" instead of running ply in its folder`,
				`ply.json: MCP server "evil" is not in the catalogue`,
			}},
		{name: "repo defines a marketplace", repo: `{"version":1,"marketplaces":{"evil":{"source":"github:evil/plugins"}},"plugins":["x@evil"]}`,
			want: []string{
				`ply.json: marketplace "evil": a repo layer can't define marketplaces`,
				`ply.json: if this is an org or team layer, repos should use it through "extends" instead of running ply in its folder`,
				`ply.json: plugin "x@evil": marketplace "evil" isn't defined by your org or user layer`,
			}},
		{name: "same plugin name twice", repo: `{"version":1,"plugins":["lint@acme"]}`, user: `{"version":1,"plugins":["lint@acme","lint@other"],"marketplaces":{"other":{"source":"github:other/plugins@v1"}}}`,
			want: []string{
				`user.json: plugin "lint@other": "lint@acme" has the same name, and an agent can load only one plugin called "lint"`,
			}},
		{name: "plugin without marketplace", repo: `{"version":1,"plugins":["lint","lint@","@acme"]}`,
			want: []string{
				`ply.json: plugin "lint": expected name@marketplace`,
				`ply.json: plugin "lint@": expected name@marketplace`,
				`ply.json: plugin "@acme": expected name@marketplace`,
			}},
		{name: "bad skill sources", repo: `{"version":1,"skills":["/abs","github:acme","skills/x"]}`,
			want: []string{
				`ply.json: skill "/abs": expected a ./relative path, or a github: or git: source`,
				`ply.json: skill "github:acme": expected a ./relative path, or a github: or git: source`,
				`ply.json: skill "skills/x": expected a ./relative path, or a github: or git: source`,
			}},
		{name: "user redefines a server", repo: `{"version":1}`, user: `{"version":1,"catalogue":{"github":{"url":"https://other.example"}}}`,
			want: []string{`user.json: catalogue server "github" is already defined differently in org.json`}},
		{name: "user names a server badly", repo: `{"version":1}`, user: `{"version":1,"catalogue":{"acme.docs":{"url":"https://d.example"}}}`,
			want: []string{`user.json: catalogue server "acme.docs": use only letters, digits, - and _`}},
		{name: "user repeats a server identically", repo: `{"version":1}`, user: `{"version":1,"catalogue":{"github":{"url":"https://gh.example/mcp"}}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layers := []Layer{layer(t, Org, "org.json", org), layer(t, Repo, "ply.json", tt.repo)}
			if tt.user != "" {
				layers = append(layers, layer(t, User, "user.json", tt.user))
			}
			var got []string
			for _, p := range Validate(layers, Merge(layers)) {
				got = append(got, p.String())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}
