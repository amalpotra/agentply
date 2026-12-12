package manifest

// Source names the layer an item or value came from.
type Source struct {
	Kind Kind   `json:"layer"`
	Path string `json:"path"`
}

// Item is one list entry and every layer that lists it, in merge order.
type Item struct {
	Name string   `json:"name"`
	From []Source `json:"from"`
}

// Value is a single setting and the layer whose value won.
type Value struct {
	Value string `json:"value"`
	From  Source `json:"from"`
}

// Entry is a catalogue server and the layer that defined it first.
type Entry struct {
	Server Server `json:"server"`
	From   Source `json:"from"`
}

// Result is the merged view of all layers.
type Result struct {
	Skills       []Item                      `json:"skills"`
	MCP          []Item                      `json:"mcp"`
	Plugins      []Item                      `json:"plugins"`
	Agents       []Item                      `json:"agents"`
	Marketplaces []Item                      `json:"marketplaces"`
	Defaults     map[string]map[string]Value `json:"defaults"`
	Catalogue    map[string]Entry            `json:"catalogue"`
}

// Merge combines layers in order: lists only grow, single values take the last layer's value, and the first definition of a catalogue server wins; repo and local layers never add to the catalogue or the allowed marketplaces.
func Merge(layers []Layer) Result {
	r := Result{Defaults: map[string]map[string]Value{}, Catalogue: map[string]Entry{}}
	for _, l := range layers {
		src := Source{Kind: l.Kind, Path: l.Path}
		m := l.Manifest
		r.Skills = addItems(r.Skills, m.Skills, src)
		r.MCP = addItems(r.MCP, m.MCP, src)
		r.Plugins = addItems(r.Plugins, m.Plugins, src)
		r.Agents = addItems(r.Agents, m.Agents, src)
		for agent, settings := range m.Defaults {
			if r.Defaults[agent] == nil {
				r.Defaults[agent] = map[string]Value{}
			}
			for key, v := range settings {
				r.Defaults[agent][key] = Value{Value: v, From: src}
			}
		}
		if repoSide(l.Kind) {
			continue
		}
		r.Marketplaces = addItems(r.Marketplaces, m.Allow.Marketplaces, src)
		for name, s := range m.Catalogue {
			if _, ok := r.Catalogue[name]; !ok {
				r.Catalogue[name] = Entry{Server: s, From: src}
			}
		}
	}
	return r
}

func addItems(items []Item, names []string, src Source) []Item {
	for _, name := range names {
		i := indexOf(items, name)
		if i < 0 {
			items = append(items, Item{Name: name, From: []Source{src}})
			continue
		}
		if !hasSource(items[i].From, src) {
			items[i].From = append(items[i].From, src)
		}
	}
	return items
}

func indexOf(items []Item, name string) int {
	for i, it := range items {
		if it.Name == name {
			return i
		}
	}
	return -1
}

func hasSource(from []Source, src Source) bool {
	for _, s := range from {
		if s == src {
			return true
		}
	}
	return false
}
