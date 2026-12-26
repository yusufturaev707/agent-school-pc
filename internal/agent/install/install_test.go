package install

import (
	"reflect"
	"testing"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

func TestInitialState(t *testing.T) {
	have := func(vs ...string) func(string) bool {
		return func(v string) bool {
			for _, x := range vs {
				if x == v {
					return true
				}
			}
			return false
		}
	}
	cases := []struct {
		name   string
		old    update.State
		inst   string
		exists func(string) bool
		want   update.State
	}{
		{"yangi o'rnatish", update.State{}, "1.2.4", have("1.2.4"),
			update.State{Current: "1.2.4"}},
		{"eski agent ustidan yangisi", update.State{Current: "1.2.3", Previous: "1.2.2"}, "1.2.4", have("1.2.2", "1.2.3", "1.2.4"),
			update.State{Current: "1.2.4", Previous: "1.2.3"}},
		{"o'sha versiya qayta", update.State{Current: "1.2.4", Previous: "1.2.3"}, "1.2.4", have("1.2.3", "1.2.4"),
			update.State{Current: "1.2.4"}},
		{"avtomatik yangilangan versiya pasaytirilmaydi", update.State{Current: "1.3.0", Previous: "1.2.9", BadVersions: []string{"1.2.8"}}, "1.2.4", have("1.2.4", "1.2.9", "1.3.0"),
			update.State{Current: "1.3.0", Previous: "1.2.9", BadVersions: []string{"1.2.8"}}},
		{"yangiroq versiya fayli yo'q — installerdagisi", update.State{Current: "1.3.0"}, "1.2.4", have("1.2.4"),
			update.State{Current: "1.2.4"}},
		{"bad_versions saqlanadi", update.State{Current: "1.2.0", BadVersions: []string{"1.2.1"}}, "1.2.4", have("1.2.0", "1.2.4"),
			update.State{Current: "1.2.4", Previous: "1.2.0", BadVersions: []string{"1.2.1"}}},
	}
	for _, c := range cases {
		if got := initialState(c.old, c.inst, c.exists); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, kutilgan %+v", c.name, got, c.want)
		}
	}
}
