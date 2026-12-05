package documents

import (
	"encoding/json"
	"strings"
	"testing"
)

// A routine with nothing extra to say — no holidays, no instructions, no
// amendment reason — still has to render. The template asks every list for
// its length, and Typst cannot do that to a JSON null, so each list in the
// document data must be a list even when it is empty.
func TestRoutineDataHasNoNullLists(t *testing.T) {
	doc := RoutineDoc{
		Kind: "class", Language: "en", Term: "Half-yearly examination", Session: "2026",
		Version: 1, Status: "published", PublishedAt: "2026-12-05T10:00:00Z",
		Pages: []RoutinePage{{
			Title: Name{EN: "Class 9", BN: "Class 9"},
			Rows: []RoutineRow{{
				Date: "2026-12-15", Sitting: Name{EN: "Morning", BN: "সকাল"}, Start: 600, End: 780,
				Papers: []RoutinePaper{{Class: "Class 9", Subject: Name{EN: "Bangla", BN: "বাংলা"}, Code: "101", Kind: "theory", PaperNo: 1, Duration: 180,
					Rooms: []RoutineRoomUse{{Section: "A", Room: Name{EN: "Room 10A", BN: "কক্ষ 10A"}}}}},
			}},
		}},
	}
	for _, l := range []lang{"en", "bn"} {
		raw, err := json.Marshal(l.routineData(doc, schoolData{Name: "Shapla Ideal High School"}))
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if nulls := nullPaths(tree, "doc"); len(nulls) > 0 {
			t.Errorf("%s: the renderer is given nothing where a value belongs: %s", l, strings.Join(nulls, ", "))
		}
	}
}

// nullPaths names every place in the document data that is JSON null.
func nullPaths(v any, at string) []string {
	switch t := v.(type) {
	case nil:
		return []string{at}
	case map[string]any:
		out := []string{}
		for k, child := range t {
			out = append(out, nullPaths(child, at+"."+k)...)
		}
		return out
	case []any:
		out := []string{}
		for i, child := range t {
			out = append(out, nullPaths(child, at+"."+itoa(i))...)
		}
		return out
	}
	return nil
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	out := ""
	for ; i > 0; i /= 10 {
		out = string(rune('0'+i%10)) + out
	}
	return out
}
