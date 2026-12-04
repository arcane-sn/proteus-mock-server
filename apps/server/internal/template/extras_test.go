package template

import "testing"

func TestParseExtraPlaceholders(t *testing.T) {
	ok := map[string]Kind{
		"{{seq}}": KindSeq, "{{state.cart.id}}": KindState, "{{random.int}}": KindRandomInt,
		"{{random.int.1.10}}": KindRandomInt, "{{random.int.-5.5}}": KindRandomInt,
		"{{random.bool}}": KindRandomBool, "{{random.pick.a|b|c}}": KindRandomPick, "{{faker.email}}": KindFaker,
	}
	for in, kind := range ok {
		segs, err := Parse(in)
		if err != nil || len(segs) != 1 || segs[0].Kind != kind {
			t.Errorf("Parse(%q) = %+v, %v; want kind %s", in, segs, err, kind)
		}
	}
	for _, in := range []string{"{{random.int.5}}", "{{random.int.9.1}}", "{{random.int.a.b}}", "{{random.pick.}}",
		"{{faker.pet}}", "{{state.}}"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
}

func TestRenderExtraPlaceholders(t *testing.T) {
	e := &Engine{Intn: func(n int) int { return n - 1 }} // always the last choice
	data := RequestData{Seq: 3, State: map[string]string{"k": "v"}}
	got, err := e.Render("{{seq}} {{state.k}}[{{state.nope}}] {{random.int.10.20}} {{random.bool}} {{random.pick.a|b|c}} {{faker.name}}", data)
	if err != nil {
		t.Fatal(err)
	}
	want := "3 v[] 20 true c Hiro Tanaka"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, kind := range []string{"name", "email", "phone", "company"} {
		out, err := NewEngine().Render("{{faker."+kind+"}}", RequestData{})
		if err != nil || out == "" {
			t.Errorf("faker.%s = %q, %v", kind, out, err)
		}
	}
}
